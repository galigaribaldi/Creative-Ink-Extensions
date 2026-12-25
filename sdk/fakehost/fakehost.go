// Package fakehost provides an in-memory host for extension tests.
package fakehost

import (
	"context"
	"io"
	"sync"
	"testing"
	"time"

	"github.com/galigaribaldi/Creative-Ink-Extensions/sdk/extension"
	"github.com/galigaribaldi/Creative-Ink-Extensions/sdk/jsonrpc"
	"github.com/galigaribaldi/Creative-Ink-Extensions/sdk/protocol"
)

// Host is an in-memory editor.
type Host struct {
	conn          *jsonrpc.Conn
	mu            sync.Mutex
	requests      []jsonrpc.Request
	notifications []jsonrpc.Request
	responses     map[string]any
}

// SetResponse provides the corresponding host operation.
func (h *Host) SetResponse(method string, result any) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.responses[method] = result
}

// Requests provides the corresponding host operation.
func (h *Host) Requests() []jsonrpc.Request {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]jsonrpc.Request(nil), h.requests...)
}

// Call provides the corresponding host operation.
func (h *Host) Call(ctx context.Context, method string, params, result any) error {
	return h.conn.Call(ctx, method, params, result)
}

// Notify provides the corresponding host operation.
func (h *Host) Notify(ctx context.Context, method string, params any) error {
	return h.conn.Notify(ctx, method, params)
}

// Notifications returns recorded notifications.
func (h *Host) Notifications() []jsonrpc.Request {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]jsonrpc.Request(nil), h.notifications...)
}

// Start starts an extension and registers cleanup.
func Start(t testing.TB, handlers extension.Handlers, init protocol.InitializeParams) *Host {
	t.Helper()
	hostRead, extWrite := io.Pipe()
	extRead, hostWrite := io.Pipe()
	h := &Host{responses: make(map[string]any)}
	h.conn = jsonrpc.NewConn(hostRead, hostWrite, func(ctx context.Context, r *jsonrpc.Request) (any, error) {
		h.mu.Lock()
		defer h.mu.Unlock()
		if r.IsNotification() {
			h.notifications = append(h.notifications, *r)
		} else {
			h.requests = append(h.requests, *r)
		}
		if e, ok := h.responses[r.Method].(*jsonrpc.Error); ok {
			return nil, e
		}
		return h.responses[r.Method], nil
	})
	ctx, cancel := context.WithCancel(context.Background())
	hostDone := make(chan struct{})
	extDone := make(chan struct{})
	go func() { defer close(hostDone); _ = h.conn.Run(ctx) }()
	go func() {
		defer close(extDone)
		_ = extension.RunIO(ctx, extRead, extWrite, handlers)
		_ = extWrite.Close()
	}()
	t.Cleanup(func() {
		shutdownCtx, stop := context.WithTimeout(context.Background(), 3*time.Second)
		defer stop()
		_ = h.Call(shutdownCtx, protocol.MethodShutdown, nil, nil)
		_ = h.Notify(shutdownCtx, protocol.MethodExit, nil)
		_ = hostWrite.Close()
		cancel()
		_ = h.conn.Close()
		select {
		case <-extDone:
		case <-shutdownCtx.Done():
			t.Error("la extensión no terminó")
		}
		select {
		case <-hostDone:
		case <-shutdownCtx.Done():
			t.Error("el host no terminó")
		}
	})
	var result protocol.InitializeResult
	initCtx, stop := context.WithTimeout(ctx, 3*time.Second)
	defer stop()
	if err := h.Call(initCtx, protocol.MethodInitialize, init, &result); err != nil {
		t.Fatalf("initialize: %v", err)
	}
	if err := h.Notify(initCtx, protocol.MethodInitialized, struct{}{}); err != nil {
		t.Fatalf("initialized: %v", err)
	}
	return h
}
