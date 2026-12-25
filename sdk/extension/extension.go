// Package extension implements the extension lifecycle.
package extension

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"sync"
	"time"

	"github.com/galigaribaldi/Creative-Ink-Extensions/sdk/jsonrpc"
	"github.com/galigaribaldi/Creative-Ink-Extensions/sdk/protocol"
)

// Handlers defines lifecycle callbacks and methods.
type Handlers struct {
	// ServerInfo identifies the extension in the initialize response.
	ServerInfo protocol.Info
	// Initialize must not call Host; Host waits for initialized.
	Initialize func(context.Context, *protocol.InitializeParams, Host) error
	// Shutdown runs after admitted handlers finish, within the shutdown deadline.
	Shutdown func(context.Context) error
	// Methods maps incoming method names to their handlers. Notification handlers
	// must return quickly. Launch slow work or host calls in a goroutine using a
	// context derived from the context passed to Run or RunIO, not the notification
	// context; the extension must manage and stop those goroutines on shutdown.
	Methods map[string]jsonrpc.Handler
}

// Host provides typed editor calls.
type Host struct {
	conn  *jsonrpc.Conn
	ready <-chan struct{}
}

func (h Host) wait(ctx context.Context) error {
	select {
	case <-h.ready:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (h Host) waitCall(ctx context.Context) error {
	if jsonrpc.IsNotificationContext(ctx) {
		return jsonrpc.ErrCallFromNotification
	}
	return h.wait(ctx)
}

// ShowText sends the corresponding host operation.
func (h Host) ShowText(ctx context.Context, p protocol.ShowTextParams) error {
	if e := h.waitCall(ctx); e != nil {
		return e
	}
	return h.conn.Call(ctx, protocol.MethodShowText, p, nil)
}

// ShowDiff sends the corresponding host operation.
func (h Host) ShowDiff(ctx context.Context, p protocol.ShowDiffParams) error {
	if e := h.waitCall(ctx); e != nil {
		return e
	}
	return h.conn.Call(ctx, protocol.MethodShowDiff, p, nil)
}

// ShowMessage sends the corresponding host operation.
func (h Host) ShowMessage(ctx context.Context, p protocol.ShowMessageParams) (protocol.ShowMessageResult, error) {
	var r protocol.ShowMessageResult
	if e := h.waitCall(ctx); e != nil {
		return r, e
	}
	e := h.conn.Call(ctx, protocol.MethodShowMessage, p, &r)
	return r, e
}

// OpenTerminal sends the corresponding host operation.
func (h Host) OpenTerminal(ctx context.Context, p protocol.OpenTerminalParams) (protocol.OpenTerminalResult, error) {
	var r protocol.OpenTerminalResult
	if e := h.waitCall(ctx); e != nil {
		return r, e
	}
	e := h.conn.Call(ctx, protocol.MethodOpenTerminal, p, &r)
	return r, e
}

// LogMessage sends the corresponding host operation.
func (h Host) LogMessage(ctx context.Context, p protocol.LogMessageParams) error {
	if e := h.wait(ctx); e != nil {
		return e
	}
	return h.conn.Notify(ctx, protocol.MethodLogMessage, p)
}

// ViewDidChange sends the corresponding host operation.
func (h Host) ViewDidChange(ctx context.Context, p protocol.ViewDidChangeParams) error {
	if e := h.wait(ctx); e != nil {
		return e
	}
	return h.conn.Notify(ctx, protocol.MethodViewDidChange, p)
}

// Progress sends the corresponding host operation.
func (h Host) Progress(ctx context.Context, p protocol.ProgressParams) error {
	if e := h.wait(ctx); e != nil {
		return e
	}
	return h.conn.Notify(ctx, protocol.MethodProgress, p)
}

// Run serves the extension over standard input and output.
func Run(ctx context.Context, h Handlers) error { return RunIO(ctx, os.Stdin, os.Stdout, h) }

// RunIO serves the extension over the supplied streams.
func RunIO(ctx context.Context, r io.Reader, w io.Writer, h Handlers) error {
	var mu sync.Mutex
	state := 0
	exited := false
	active := map[uint64]context.CancelFunc{}
	var next uint64
	changed := make(chan struct{}, 1)
	ready := make(chan struct{})
	var conn *jsonrpc.Conn
	reject := func(code protocol.ErrorCode, message string) jsonrpc.Handler {
		return func(context.Context, *jsonrpc.Request) (any, error) {
			return nil, &jsonrpc.Error{Code: code, Message: message}
		}
	}
	admit := func(ctx context.Context, req *jsonrpc.Request) jsonrpc.Handler {
		mu.Lock()
		defer mu.Unlock()
		switch req.Method {
		case protocol.MethodExit:
			exited = true
			return func(context.Context, *jsonrpc.Request) (any, error) { conn.Close(); return nil, nil }
		case protocol.MethodInitialize:
			if state != 0 {
				return reject(protocol.ErrorInvalidRequest, "Inicialización inválida")
			}
			state = 1
			return func(ctx context.Context, req *jsonrpc.Request) (any, error) {
				var p protocol.InitializeParams
				var err error
				if json.Unmarshal(req.Params, &p) != nil {
					err = &jsonrpc.Error{Code: protocol.ErrorInvalidParams, Message: "Parámetros inválidos"}
				} else if p.ProtocolVersion != protocol.ProtocolVersion {
					err = &jsonrpc.Error{Code: protocol.ErrorProtocolVersionMismatch, Message: "Versión del protocolo incompatible"}
				} else if h.Initialize != nil {
					err = h.Initialize(ctx, &p, Host{conn, ready})
				}
				mu.Lock()
				if err != nil {
					state = 0
				} else {
					state = 2
				}
				mu.Unlock()
				if err != nil {
					return nil, err
				}
				return protocol.InitializeResult{ProtocolVersion: protocol.ProtocolVersion, ServerInfo: h.ServerInfo}, nil
			}
		case protocol.MethodInitialized:
			if state == 2 {
				state = 3
				close(ready)
			}
			return func(context.Context, *jsonrpc.Request) (any, error) { return nil, nil }
		case protocol.MethodShutdown:
			if state < 2 || state >= 4 {
				return reject(protocol.ErrorInvalidRequest, "Cierre inválido")
			}
			state = 4
			return func(ctx context.Context, _ *jsonrpc.Request) (any, error) {
				deadline, cancel := context.WithTimeout(ctx, 2*time.Second)
				defer cancel()
				for {
					mu.Lock()
					n := len(active)
					mu.Unlock()
					if n == 0 {
						break
					}
					select {
					case <-changed:
					case <-deadline.Done():
						mu.Lock()
						for _, stop := range active {
							stop()
						}
						mu.Unlock()
						return nil, nil
					}
				}
				if h.Shutdown != nil {
					return nil, h.Shutdown(deadline)
				}
				return nil, nil
			}
		default:
			if state < 2 || state >= 4 {
				return reject(protocol.ErrorInvalidRequest, "La extensión no está inicializada")
			}
			fn := h.Methods[req.Method]
			if fn == nil {
				return reject(protocol.ErrorMethodNotFound, "Método desconocido")
			}
			handlerCtx, cancel := context.WithCancel(ctx)
			next++
			id := next
			active[id] = cancel
			return func(_ context.Context, r *jsonrpc.Request) (any, error) {
				defer func() {
					cancel()
					mu.Lock()
					delete(active, id)
					mu.Unlock()
					select {
					case changed <- struct{}{}:
					default:
					}
				}()
				result, err := fn(handlerCtx, r)
				if handlerCtx.Err() != nil {
					return nil, &jsonrpc.Error{Code: protocol.ErrorRequestCancelled, Message: "Petición cancelada"}
				}
				return result, err
			}
		}
	}
	conn = jsonrpc.NewConn(r, w, nil)
	conn.SetAdmission(admit)
	err := conn.Run(ctx)
	mu.Lock()
	shutdown := state == 4
	wasExited := exited
	mu.Unlock()
	if !shutdown {
		return errors.New("la conexión terminó sin shutdown")
	}
	if wasExited {
		return nil
	}
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrClosedPipe) || ctx.Err() != nil {
		return nil
	}
	return err
}
