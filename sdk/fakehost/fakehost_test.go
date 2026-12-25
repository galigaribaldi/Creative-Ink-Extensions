package fakehost

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/galigaribaldi/Creative-Ink-Extensions/sdk/extension"
	"github.com/galigaribaldi/Creative-Ink-Extensions/sdk/jsonrpc"
	"github.com/galigaribaldi/Creative-Ink-Extensions/sdk/protocol"
)

func TestHost(t *testing.T) {
	var host extension.Host
	h := Start(t, extension.Handlers{Initialize: func(_ context.Context, _ *protocol.InitializeParams, h extension.Host) error { host = h; return nil }, Methods: map[string]jsonrpc.Handler{"test": func(ctx context.Context, r *jsonrpc.Request) (any, error) {
		return host.ShowMessage(ctx, protocol.ShowMessageParams{Message: "hola"})
	}}}, protocol.InitializeParams{})
	h.SetResponse(protocol.MethodShowMessage, protocol.ShowMessageResult{})
	var result protocol.ShowMessageResult
	if err := h.Call(context.Background(), "test", nil, &result); err != nil {
		t.Fatal(err)
	}
	requests := h.Requests()
	if len(requests) != 1 || requests[0].Method != protocol.MethodShowMessage {
		t.Fatalf("requests: %+v", requests)
	}
}

func TestNotificationsAndErrorResponse(t *testing.T) {
	var host extension.Host
	h := Start(t, extension.Handlers{Initialize: func(_ context.Context, _ *protocol.InitializeParams, v extension.Host) error { host = v; return nil }, Methods: map[string]jsonrpc.Handler{
		"notify": func(ctx context.Context, _ *jsonrpc.Request) (any, error) {
			if err := host.LogMessage(ctx, protocol.LogMessageParams{Message: "hola"}); err != nil {
				return nil, err
			}
			if err := host.ViewDidChange(ctx, protocol.ViewDidChangeParams{}); err != nil {
				return nil, err
			}
			return nil, host.Progress(ctx, protocol.ProgressParams{})
		},
		"ask": func(ctx context.Context, _ *jsonrpc.Request) (any, error) {
			return nil, host.ShowText(ctx, protocol.ShowTextParams{})
		},
	}}, protocol.InitializeParams{})
	if err := h.Call(context.Background(), "notify", nil, nil); err != nil {
		t.Fatal(err)
	}
	if got := h.Notifications(); len(got) != 3 || got[0].Method != protocol.MethodLogMessage || got[1].Method != protocol.MethodViewDidChange || got[2].Method != protocol.MethodProgress {
		t.Fatalf("notifications: %+v", got)
	}
	h.SetResponse(protocol.MethodShowText, &jsonrpc.Error{Code: protocol.ErrorInvalidParams, Message: "rechazado"})
	err := h.Call(context.Background(), "ask", nil, nil)
	if e, ok := err.(*jsonrpc.Error); !ok || e.Code != protocol.ErrorInvalidParams {
		t.Fatalf("error: %v", err)
	}
}

func TestTrustNotificationOrder(t *testing.T) {
	var trust string
	h := Start(t, extension.Handlers{Methods: map[string]jsonrpc.Handler{
		"workspace/didChangeTrust": func(_ context.Context, r *jsonrpc.Request) (any, error) {
			var p struct {
				Trust string `json:"trust"`
			}
			if err := json.Unmarshal(r.Params, &p); err != nil {
				return nil, err
			}
			trust = p.Trust
			return nil, nil
		},
		"trust": func(context.Context, *jsonrpc.Request) (any, error) { return trust, nil },
	}}, protocol.InitializeParams{})
	for i := 0; i < 100; i++ {
		value := "untrusted"
		if i%2 == 1 {
			value = "trusted"
		}
		if err := h.Notify(context.Background(), "workspace/didChangeTrust", map[string]string{"trust": value}); err != nil {
			t.Fatal(err)
		}
	}
	var got string
	if err := h.Call(context.Background(), "trust", nil, &got); err != nil || got != "trusted" {
		t.Fatalf("trust %q: %v", got, err)
	}
}

func TestNotificationCallsAndBackgroundWork(t *testing.T) {
	var host extension.Host
	runCtx, cancel := context.WithCancel(context.Background())
	defer cancel()
	results := make(chan error, 2)
	h := Start(t, extension.Handlers{
		Initialize: func(_ context.Context, _ *protocol.InitializeParams, h extension.Host) error { host = h; return nil },
		Methods: map[string]jsonrpc.Handler{
			"direct": func(ctx context.Context, _ *jsonrpc.Request) (any, error) {
				if err := host.LogMessage(ctx, protocol.LogMessageParams{Message: "hola"}); err != nil {
					results <- err
					return nil, nil
				}
				_, err := host.ShowMessage(ctx, protocol.ShowMessageParams{})
				results <- err
				return nil, nil
			},
			"background": func(context.Context, *jsonrpc.Request) (any, error) {
				go func() { _, err := host.ShowMessage(runCtx, protocol.ShowMessageParams{}); results <- err }()
				return nil, nil
			},
		},
	}, protocol.InitializeParams{})
	for _, method := range []string{"direct", "background"} {
		if err := h.Notify(context.Background(), method, nil); err != nil {
			t.Fatal(err)
		}
		select {
		case err := <-results:
			if method == "direct" && !errors.Is(err, jsonrpc.ErrCallFromNotification) {
				t.Fatalf("direct: %v", err)
			}
			if method == "background" && err != nil {
				t.Fatalf("background: %v", err)
			}
		case <-time.After(3 * time.Second):
			t.Fatalf("%s blocked", method)
		}
	}
	if got := h.Requests(); len(got) != 1 || got[0].Method != protocol.MethodShowMessage {
		t.Fatalf("requests: %+v", got)
	}
	if got := h.Notifications(); len(got) != 1 || got[0].Method != protocol.MethodLogMessage {
		t.Fatalf("notifications: %+v", got)
	}
}
