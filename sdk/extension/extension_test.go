package extension

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/galigaribaldi/Creative-Ink-Extensions/sdk/jsonrpc"
	"github.com/galigaribaldi/Creative-Ink-Extensions/sdk/protocol"
)

func TestRunIOEOF(t *testing.T) {
	var out bytes.Buffer
	if err := RunIO(context.Background(), strings.NewReader(""), &out, Handlers{}); err == nil {
		t.Fatal("expected shutdown error")
	}
	if out.Len() != 0 {
		t.Fatalf("unexpected output: %q", out.String())
	}
}

func TestShutdownWaitsAndKeepsClosingStateOnError(t *testing.T) {
	hr, ew := io.Pipe()
	er, hw := io.Pipe()
	started, release := make(chan struct{}), make(chan struct{})
	shutdownStarted := make(chan struct{})
	client := jsonrpc.NewConn(hr, hw, nil)
	clientDone := make(chan struct{})
	extDone := make(chan error, 1)
	go func() { _ = client.Run(context.Background()); close(clientDone) }()
	go func() {
		extDone <- RunIO(context.Background(), er, ew, Handlers{
			Methods: map[string]jsonrpc.Handler{"work": func(context.Context, *jsonrpc.Request) (any, error) {
				close(started)
				<-release
				return nil, nil
			}},
			Shutdown: func(context.Context) error {
				close(shutdownStarted)
				return errors.New("private detail")
			},
		})
		_ = ew.Close()
	}()
	if err := client.Call(context.Background(), protocol.MethodInitialize, protocol.InitializeParams{}, nil); err != nil {
		t.Fatal(err)
	}
	workDone := make(chan error, 1)
	go func() { workDone <- client.Call(context.Background(), "work", nil, nil) }()
	<-started
	shutdownDone := make(chan error, 1)
	go func() { shutdownDone <- client.Call(context.Background(), protocol.MethodShutdown, nil, nil) }()
	// A later request is admitted only after shutdown has been received.
	for {
		err := client.Call(context.Background(), "missing", nil, nil)
		if e, ok := err.(*jsonrpc.Error); ok && e.Code == protocol.ErrorInvalidRequest {
			break
		}
		if e, ok := err.(*jsonrpc.Error); !ok || e.Code != protocol.ErrorMethodNotFound {
			t.Fatal(err)
		}
	}
	select {
	case <-shutdownStarted:
		t.Fatal("shutdown ran before work finished")
	default:
	}
	close(release)
	if err := <-workDone; err != nil {
		t.Fatal(err)
	}
	err := <-shutdownDone
	if e, ok := err.(*jsonrpc.Error); !ok || e.Code != protocol.ErrorInternal || e.Message != "Error interno" {
		t.Fatalf("shutdown error: %v", err)
	}
	if err := client.Call(context.Background(), "work", nil, nil); err == nil {
		t.Fatal("accepted work after shutdown")
	}
	if err := client.Notify(context.Background(), protocol.MethodExit, nil); err != nil {
		t.Fatal(err)
	}
	if err := <-extDone; err != nil {
		t.Fatal(err)
	}
	_ = hw.Close()
	_ = client.Close()
	<-clientDone
}

func TestLifecycleDeadline(t *testing.T) {
	hr, ew := io.Pipe()
	er, hw := io.Pipe()
	started := make(chan struct{})
	stopped := make(chan struct{})
	client := jsonrpc.NewConn(hr, hw, nil)
	clientDone := make(chan struct{})
	extDone := make(chan error, 1)
	go func() { _ = client.Run(context.Background()); close(clientDone) }()
	go func() {
		extDone <- RunIO(context.Background(), er, ew, Handlers{Methods: map[string]jsonrpc.Handler{
			"wait": func(ctx context.Context, _ *jsonrpc.Request) (any, error) {
				close(started)
				<-ctx.Done()
				close(stopped)
				return nil, ctx.Err()
			},
			"panic": func(context.Context, *jsonrpc.Request) (any, error) { panic("secret") },
		}})
		_ = ew.Close()
	}()
	call := func(method string, p any) error { return client.Call(context.Background(), method, p, nil) }
	check := func(err error, code protocol.ErrorCode) {
		t.Helper()
		e, ok := err.(*jsonrpc.Error)
		if !ok || e.Code != code {
			t.Fatalf("expected %d, got %v", code, err)
		}
	}
	check(call("wait", nil), protocol.ErrorInvalidRequest)
	check(call(protocol.MethodInitialize, protocol.InitializeParams{ProtocolVersion: 1}), protocol.ErrorProtocolVersionMismatch)
	if err := call(protocol.MethodInitialize, protocol.InitializeParams{}); err != nil {
		t.Fatal(err)
	}
	if err := client.Notify(context.Background(), protocol.MethodInitialized, nil); err != nil {
		t.Fatal(err)
	}
	check(call("missing", nil), protocol.ErrorMethodNotFound)
	check(call("panic", nil), protocol.ErrorInternal)
	waitDone := make(chan error, 1)
	go func() { waitDone <- call("wait", nil) }()
	<-started
	before := time.Now()
	if err := call(protocol.MethodShutdown, nil); err != nil {
		t.Fatal(err)
	}
	if elapsed := time.Since(before); elapsed < 1900*time.Millisecond || elapsed > 5*time.Second {
		t.Fatalf("shutdown duration %v", elapsed)
	}
	<-stopped
	check(<-waitDone, protocol.ErrorRequestCancelled)
	check(call("wait", nil), protocol.ErrorInvalidRequest)
	if err := client.Notify(context.Background(), protocol.MethodExit, nil); err != nil {
		t.Fatal(err)
	}
	if err := <-extDone; err != nil {
		t.Fatal(err)
	}
	_ = hw.Close()
	_ = client.Close()
	<-clientDone
}
