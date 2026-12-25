package jsonrpc

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/galigaribaldi/Creative-Ink-Extensions/sdk/protocol"
)

func frame(s string) string { return fmt.Sprintf("Content-Length: %d\r\n\r\n%s", len(s), s) }
func TestFraming(t *testing.T) {
	for _, head := range []string{"\r\n", "Content-Length: -1\r\n\r\n", "Content-Length: x\r\n\r\n", "Content-Length: 8388609\r\n\r\n", "Content-Length: 1\r\nContent-Length: 1\r\n\r\n", strings.Repeat("x", 1024*1024)} {
		t.Run(head, func(t *testing.T) {
			if err := NewConn(strings.NewReader(head), io.Discard, nil).Run(context.Background()); err == nil || err == io.EOF {
				t.Fatalf("expected framing error: %v", err)
			}
		})
	}
}
func TestInvalidMessages(t *testing.T) {
	for _, tc := range []struct {
		body string
		code protocol.ErrorCode
	}{{"{", protocol.ErrorParse}, {"[]", protocol.ErrorInvalidRequest}} {
		var out bytes.Buffer
		c := NewConn(strings.NewReader(frame(tc.body)), &out, nil)
		_ = c.Run(context.Background())
		if !strings.Contains(out.String(), fmt.Sprint(tc.code)) {
			t.Fatalf("response %q", out.String())
		}
	}
}
func TestCancellation(t *testing.T) {
	ar, bw := io.Pipe()
	br, aw := io.Pipe()
	started := make(chan struct{})
	cancelled := make(chan struct{})
	a := NewConn(ar, aw, nil)
	b := NewConn(br, bw, func(ctx context.Context, r *Request) (any, error) {
		close(started)
		<-ctx.Done()
		close(cancelled)
		return nil, ctx.Err()
	})
	go a.Run(context.Background())
	go b.Run(context.Background())
	defer a.Close()
	defer b.Close()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- a.Call(ctx, "wait", json.RawMessage(`{}`), nil) }()
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("handler did not start")
	}
	cancel()
	select {
	case <-cancelled:
	case <-time.After(time.Second):
		t.Fatal("handler was not cancelled")
	}
	if err := <-done; err != context.Canceled {
		t.Fatal(err)
	}
}

func TestNotificationOrder(t *testing.T) {
	var input strings.Builder
	for i := 0; i < 100; i++ {
		fmt.Fprint(&input, frame(fmt.Sprintf(`{"jsonrpc":"2.0","method":"trust","params":%d}`, i)))
	}
	count := 0
	c := NewConn(strings.NewReader(input.String()), io.Discard, func(_ context.Context, r *Request) (any, error) {
		var n int
		if err := json.Unmarshal(r.Params, &n); err != nil || n != count {
			t.Errorf("notification %d: %d (%v)", count, n, err)
		}
		count++
		return nil, nil
	})
	_ = c.Run(context.Background())
	if count != 100 {
		t.Fatalf("got %d notifications", count)
	}
}

func TestRunWaitsForHandler(t *testing.T) {
	reader, writer := io.Pipe()
	started := make(chan struct{})
	stopped := make(chan struct{})
	done := make(chan struct{})
	var output bytes.Buffer
	c := NewConn(reader, &output, func(ctx context.Context, _ *Request) (any, error) {
		close(started)
		<-ctx.Done()
		close(stopped)
		return nil, ctx.Err()
	})
	go func() { _ = c.Run(context.Background()); close(done) }()
	if _, err := io.WriteString(writer, frame(`{"jsonrpc":"2.0","id":1,"method":"wait"}`)); err != nil {
		t.Fatal(err)
	}
	<-started
	_ = writer.Close()
	<-done
	select {
	case <-stopped:
	default:
		t.Fatal("handler survived Run")
	}
	before := output.Len()
	if err := c.Notify(context.Background(), "late", nil); err == nil {
		t.Fatal("write succeeded after close")
	}
	if output.Len() != before {
		t.Fatal("output changed after close")
	}
}

func TestIDKey(t *testing.T) {
	if idKey(json.RawMessage(`1`)) == idKey(json.RawMessage(`"1"`)) {
		t.Fatal("number and string IDs collided")
	}
	if idKey(json.RawMessage(`"\u0031"`)) != idKey(json.RawMessage(`"1"`)) {
		t.Fatal("string IDs were not normalized")
	}
	if idKey(json.RawMessage(`null`)) != "" {
		t.Fatal("null ID accepted")
	}
}

func TestConcurrentRequestsAndDuplicateID(t *testing.T) {
	r, w := io.Pipe()
	outR, outW := io.Pipe()
	entered := make(chan struct{})
	release := make(chan struct{})
	c := NewConn(r, outW, func(_ context.Context, req *Request) (any, error) {
		if req.Method == "slow" {
			close(entered)
			<-release
		}
		return req.Method, nil
	})
	done := make(chan struct{})
	go func() { _ = c.Run(context.Background()); close(done) }()
	read := bufio.NewReader(outR)
	write := func(s string) {
		t.Helper()
		if _, err := io.WriteString(w, frame(s)); err != nil {
			t.Fatal(err)
		}
	}
	write(`{"jsonrpc":"2.0","id":1,"method":"slow"}`)
	<-entered
	write(`{"jsonrpc":"2.0","id":1,"method":"duplicate"}`)
	var duplicate map[string]json.RawMessage
	readFrame(t, read, &duplicate)
	var rpcErr Error
	if json.Unmarshal(duplicate["error"], &rpcErr) != nil || rpcErr.Code != protocol.ErrorInvalidRequest {
		t.Fatalf("duplicate: %s", duplicate["error"])
	}
	write(`{"jsonrpc":"2.0","id":"1","method":"fast"}`)
	var fast map[string]json.RawMessage
	readFrame(t, read, &fast)
	if string(fast["id"]) != `"1"` || string(fast["result"]) != `"fast"` {
		t.Fatalf("fast: %v", fast)
	}
	close(release)
	var slow map[string]json.RawMessage
	readFrame(t, read, &slow)
	if string(slow["id"]) != `1` || string(slow["result"]) != `"slow"` {
		t.Fatalf("slow: %v", slow)
	}
	_ = w.Close()
	<-done
	_ = outR.Close()
	_ = outW.Close()
}

func readFrame(t *testing.T, r *bufio.Reader, result any) {
	t.Helper()
	line, err := r.ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	var n int
	if _, err := fmt.Sscanf(line, "Content-Length: %d", &n); err != nil {
		t.Fatalf("invalid header %q: %v", line, err)
	}
	line, err = r.ReadString('\n')
	if err != nil || line != "\r\n" {
		t.Fatalf("invalid separator %q: %v", line, err)
	}
	body := make([]byte, n)
	if _, err := io.ReadFull(r, body); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(body, result); err != nil {
		t.Fatalf("invalid JSON %q: %v", body, err)
	}
}

func TestUnknownResponsesAndCancellationResponse(t *testing.T) {
	r, w := io.Pipe()
	outR, outW := io.Pipe()
	started := make(chan struct{})
	c := NewConn(r, outW, func(ctx context.Context, _ *Request) (any, error) {
		close(started)
		<-ctx.Done()
		return nil, ctx.Err()
	})
	done := make(chan struct{})
	go func() { _ = c.Run(context.Background()); close(done) }()
	write := func(s string) {
		t.Helper()
		if _, err := io.WriteString(w, frame(s)); err != nil {
			t.Fatal(err)
		}
	}
	write(`{"jsonrpc":"2.0","id":null,"result":1}`)
	write(`{"jsonrpc":"2.0","id":999,"result":1}`)
	write(`{"jsonrpc":"2.0","id":7,"method":"wait"}`)
	<-started
	write(`{"jsonrpc":"2.0","method":"$/cancelRequest","params":{"id":7}}`)
	var msg struct {
		ID    json.RawMessage `json:"id"`
		Error *Error          `json:"error"`
	}
	readFrame(t, bufio.NewReader(outR), &msg)
	if string(msg.ID) != "7" || msg.Error == nil || msg.Error.Code != protocol.ErrorRequestCancelled {
		t.Fatalf("response: %+v", msg)
	}
	_ = w.Close()
	<-done
	_ = outR.Close()
	_ = outW.Close()
}

type countingReader struct {
	r io.Reader
	n int
}

func (r *countingReader) Read(p []byte) (int, error) { n, err := r.r.Read(p); r.n += n; return n, err }

func TestHugeHeaderReadIsBounded(t *testing.T) {
	r := &countingReader{r: strings.NewReader(strings.Repeat("x", 1024*1024))}
	if err := NewConn(r, io.Discard, nil).Run(context.Background()); err == nil || err == io.EOF {
		t.Fatalf("expected framing error: %v", err)
	}
	if r.n > 16384 {
		t.Fatalf("read %d bytes of an oversized header", r.n)
	}
}

func TestOutputContainsOnlyFrames(t *testing.T) {
	var out bytes.Buffer
	input := frame("{") + frame("[]")
	_ = NewConn(strings.NewReader(input), &out, nil).Run(context.Background())
	reader := bufio.NewReader(&out)
	for _, code := range []protocol.ErrorCode{protocol.ErrorParse, protocol.ErrorInvalidRequest} {
		var msg struct {
			Error *Error `json:"error"`
		}
		readFrame(t, reader, &msg)
		if msg.Error == nil || msg.Error.Code != code {
			t.Fatalf("response: %+v", msg)
		}
	}
	if _, err := reader.ReadByte(); err != io.EOF {
		t.Fatalf("extra output: %v", err)
	}
}

type blockingWriter struct {
	started chan struct{}
	release chan struct{}
}

func (w *blockingWriter) Write(p []byte) (int, error) {
	select {
	case <-w.started:
	default:
		close(w.started)
	}
	<-w.release
	return len(p), nil
}

func TestCloseDoesNotWaitForWriter(t *testing.T) {
	w := &blockingWriter{started: make(chan struct{}), release: make(chan struct{})}
	c := NewConn(strings.NewReader(""), w, nil)
	writeDone := make(chan error, 1)
	go func() { writeDone <- c.Notify(context.Background(), "test", nil) }()
	<-w.started
	closeDone := make(chan struct{})
	go func() { _ = c.Close(); close(closeDone) }()
	select {
	case <-closeDone:
	case <-time.After(time.Second):
		close(w.release)
		t.Fatal("Close waited for the writer")
	}
	close(w.release)
	<-writeDone
	if err := c.Notify(context.Background(), "late", nil); !errors.Is(err, io.ErrClosedPipe) {
		t.Fatalf("write after Close: %v", err)
	}
}

func TestRunClosedReader(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	c := NewConn(r, io.Discard, nil)
	done := make(chan error, 1)
	go func() { done <- c.Run(context.Background()) }()
	_ = c.Close()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Run after Close: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("Run did not stop")
	}
}
