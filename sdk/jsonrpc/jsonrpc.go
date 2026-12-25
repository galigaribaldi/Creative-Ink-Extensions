// Package jsonrpc implements the Creative-ink JSON-RPC transport.
package jsonrpc

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/galigaribaldi/Creative-Ink-Extensions/sdk/protocol"
)

// Error is a JSON-RPC error safe to show to the user.
type Error struct {
	Code    protocol.ErrorCode `json:"code"`
	Message string             `json:"message"`
	Data    any                `json:"data,omitempty"`
}

// Error returns the error message.
func (e *Error) Error() string { return e.Message }

// Request is an incoming request or notification.
type Request struct {
	Method string          `json:"method"`
	Params json.RawMessage `json:"params,omitempty"`
	ID     json.RawMessage `json:"id,omitempty"`
}

// IsNotification reports whether the request has no ID.
func (r *Request) IsNotification() bool { return len(r.ID) == 0 }

// Handler handles an incoming message. Notification handlers must return quickly;
// launch slow work or calls to the peer in a goroutine using a context derived
// from the context passed to Run, rather than the notification context.
// Errors other than *Error become -32603 with message "Error interno".
type Handler func(context.Context, *Request) (any, error)

// ErrCallFromNotification indicates that a synchronous call would block the reader.
var ErrCallFromNotification = errors.New("una notificación no puede hacer una llamada síncrona")

type notificationKey struct{}

// IsNotificationContext reports whether ctx comes from a notification handler.
func IsNotificationContext(ctx context.Context) bool { return ctx.Value(notificationKey{}) != nil }

type response struct {
	Result json.RawMessage `json:"result"`
	Error  *Error          `json:"error"`
}

// Conn transports framed JSON-RPC messages.
type Conn struct {
	r       io.Reader
	w       io.Writer
	h       Handler
	write   sync.Mutex
	mu      sync.Mutex
	pending map[string]chan response
	active  map[string]context.CancelFunc
	cancel  context.CancelFunc
	done    chan struct{}
	once    sync.Once
	next    atomic.Uint64
	wg      sync.WaitGroup
	admit   func(context.Context, *Request) Handler
}

// NewConn constructs a connection.
func NewConn(r io.Reader, w io.Writer, h Handler) *Conn {
	return &Conn{r: r, w: w, h: h, pending: make(map[string]chan response), active: make(map[string]context.CancelFunc), done: make(chan struct{})}
}

// SetAdmission sets a synchronous admission hook before Run starts. The returned
// handler executes the admitted request; nil produces a method-not-found error.
func (c *Conn) SetAdmission(f func(context.Context, *Request) Handler) { c.admit = f }
func (c *Conn) send(v any) error {
	b, e := json.Marshal(v)
	if e != nil {
		return e
	}
	if len(b) > protocol.MaxMessageSize {
		return errors.New("mensaje demasiado grande")
	}
	c.write.Lock()
	defer c.write.Unlock()
	select {
	case <-c.done:
		return io.ErrClosedPipe
	default:
	}
	_, e = fmt.Fprintf(c.w, "Content-Length: %d\r\n\r\n", len(b))
	if e == nil {
		var n int
		n, e = c.w.Write(b)
		if e == nil && n != len(b) {
			e = io.ErrShortWrite
		}
	}
	return e
}

// Call sends a request and waits for its response.
func (c *Conn) Call(ctx context.Context, method string, params, result any) error {
	if IsNotificationContext(ctx) {
		return ErrCallFromNotification
	}
	id := strconv.FormatUint(c.next.Add(1), 10)
	ch := make(chan response, 1)
	c.mu.Lock()
	select {
	case <-c.done:
		c.mu.Unlock()
		return io.ErrClosedPipe
	default:
	}
	c.pending[id] = ch
	c.mu.Unlock()
	defer func() { c.mu.Lock(); delete(c.pending, id); c.mu.Unlock() }()
	if err := c.send(map[string]any{"jsonrpc": "2.0", "id": json.RawMessage(id), "method": method, "params": params}); err != nil {
		return err
	}
	select {
	case r := <-ch:
		if r.Error != nil {
			return r.Error
		}
		if result != nil {
			return json.Unmarshal(r.Result, result)
		}
		return nil
	case <-ctx.Done():
		_ = c.Notify(context.Background(), protocol.MethodCancelRequest, protocol.CancelRequestParams{ID: json.RawMessage(id)})
		return ctx.Err()
	case <-c.done:
		return io.ErrClosedPipe
	}
}

// Notify sends a notification.
func (c *Conn) Notify(ctx context.Context, method string, params any) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return c.send(map[string]any{"jsonrpc": "2.0", "method": method, "params": params})
}

// Close cancels the connection and closes its reader when possible.
func (c *Conn) Close() error {
	c.once.Do(func() {
		close(c.done)
		c.mu.Lock()
		if c.cancel != nil {
			c.cancel()
		}
		for _, cancel := range c.active {
			cancel()
		}
		c.mu.Unlock()
		if r, ok := c.r.(io.Closer); ok {
			_ = r.Close()
		}
	})
	return nil
}

// Run reads messages until the connection closes or framing fails. It returns
// nil if Close has been called; otherwise it returns the read or framing error.
func (c *Conn) Run(ctx context.Context) (runErr error) {
	ctx, cancel := context.WithCancel(ctx)
	c.mu.Lock()
	c.cancel = cancel
	c.mu.Unlock()
	defer func() {
		select {
		case <-c.done:
			runErr = nil
		default:
		}
		c.Close()
		cancel()
		c.wg.Wait()
	}()
	go func() {
		select {
		case <-ctx.Done():
			_ = c.Close()
		case <-c.done:
		}
	}()
	br := bufio.NewReaderSize(c.r, 8193)
	for {
		n := -1
		total, lines := 0, 0
		for {
			lineBytes, err := br.ReadSlice('\n')
			total += len(lineBytes)
			lines++
			if err == bufio.ErrBufferFull || total > 8192 || lines > 32 {
				return errors.New("cabecera demasiado larga")
			}
			line := string(lineBytes)
			if err != nil {
				return err
			}
			if len(line) > 8192 {
				return errors.New("cabecera demasiado larga")
			}
			if line == "\r\n" {
				break
			}
			parts := strings.SplitN(strings.TrimSuffix(strings.TrimSuffix(line, "\n"), "\r"), ":", 2)
			if len(parts) != 2 {
				return errors.New("cabecera inválida")
			}
			if strings.EqualFold(parts[0], "Content-Length") {
				if n != -1 {
					return errors.New("longitud duplicada")
				}
				v, e := strconv.Atoi(strings.TrimSpace(parts[1]))
				if e != nil || v < 0 || v > protocol.MaxMessageSize {
					return errors.New("longitud inválida")
				}
				n = v
			}
		}
		if n < 0 {
			return errors.New("falta Content-Length")
		}
		b := make([]byte, n)
		if _, err := io.ReadFull(br, b); err != nil {
			return err
		}
		c.receive(ctx, b)
	}
}
func (c *Conn) fail(id json.RawMessage, code protocol.ErrorCode, message string) {
	if len(id) == 0 {
		id = json.RawMessage("null")
	}
	_ = c.send(map[string]any{"jsonrpc": "2.0", "id": id, "error": &Error{Code: code, Message: message}})
}
func (c *Conn) receive(ctx context.Context, b []byte) {
	if !json.Valid(b) {
		c.fail(nil, protocol.ErrorParse, "JSON inválido")
		return
	}
	var m struct {
		JSONRPC string          `json:"jsonrpc"`
		Method  *string         `json:"method"`
		Params  json.RawMessage `json:"params"`
		ID      json.RawMessage `json:"id"`
		Result  json.RawMessage `json:"result"`
		Error   *Error          `json:"error"`
	}
	if len(b) == 0 || strings.TrimSpace(string(b))[0] != '{' || json.Unmarshal(b, &m) != nil || m.JSONRPC != "2.0" {
		c.fail(nil, protocol.ErrorInvalidRequest, "Petición inválida")
		return
	}
	if m.Method == nil {
		c.mu.Lock()
		ch := c.pending[idKey(m.ID)]
		c.mu.Unlock()
		if ch != nil {
			select {
			case ch <- response{m.Result, m.Error}:
			default:
			}
		}
		return
	}
	if *m.Method == protocol.MethodCancelRequest {
		var p protocol.CancelRequestParams
		if json.Unmarshal(m.Params, &p) == nil {
			c.mu.Lock()
			cancel := c.active[idKey(p.ID)]
			c.mu.Unlock()
			if cancel != nil {
				cancel()
			}
		}
		return
	}
	req := &Request{Method: *m.Method, Params: m.Params, ID: m.ID}
	key := idKey(m.ID)
	if len(m.ID) > 0 {
		var id any
		if json.Unmarshal(m.ID, &id) != nil {
			c.fail(nil, protocol.ErrorInvalidRequest, "Identificador inválido")
			return
		}
		switch id.(type) {
		case string, float64:
		default:
			c.fail(nil, protocol.ErrorInvalidRequest, "Identificador inválido")
			return
		}
	}
	if req.IsNotification() {
		ctx = context.WithValue(ctx, notificationKey{}, true)
	}
	handlerCtx, cancel := context.WithCancel(ctx)
	if !req.IsNotification() {
		c.mu.Lock()
		if _, ok := c.active[key]; ok {
			c.mu.Unlock()
			cancel()
			c.fail(m.ID, protocol.ErrorInvalidRequest, "Identificador repetido")
			return
		}
		c.active[key] = cancel
		c.mu.Unlock()
	}
	handler := c.h
	if c.admit != nil {
		handler = c.admit(handlerCtx, req)
	}
	run := func() {
		defer cancel()
		if !req.IsNotification() {
			defer func() { c.mu.Lock(); delete(c.active, key); c.mu.Unlock() }()
		}
		var result any
		var err error
		func() {
			defer func() {
				if recover() != nil {
					err = &Error{Code: protocol.ErrorInternal, Message: "Error interno"}
				}
			}()
			if handler == nil {
				err = &Error{Code: protocol.ErrorMethodNotFound, Message: "Método desconocido"}
			} else {
				result, err = handler(handlerCtx, req)
			}
		}()
		if req.IsNotification() {
			return
		}
		if handlerCtx.Err() != nil {
			err = &Error{Code: protocol.ErrorRequestCancelled, Message: "Petición cancelada"}
		}
		if err != nil {
			var rpcErr *Error
			if !errors.As(err, &rpcErr) {
				rpcErr = &Error{Code: protocol.ErrorInternal, Message: "Error interno"}
			}
			_ = c.send(map[string]any{"jsonrpc": "2.0", "id": req.ID, "error": rpcErr})
			return
		}
		_ = c.send(map[string]any{"jsonrpc": "2.0", "id": req.ID, "result": result})
	}
	if req.IsNotification() {
		run()
	} else {
		c.wg.Add(1)
		go func() { defer c.wg.Done(); run() }()
	}
}

// idKey canonicalizes JSON string and numeric identifiers while retaining type.
func idKey(id json.RawMessage) string {
	var v any
	d := json.NewDecoder(strings.NewReader(string(id)))
	d.UseNumber()
	if d.Decode(&v) != nil {
		return ""
	}
	switch x := v.(type) {
	case string:
		b, _ := json.Marshal(x)
		return string(b)
	case json.Number:
		return string(x)
	default:
		return ""
	}
}
