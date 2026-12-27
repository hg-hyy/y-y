// Opt-in model trace recording: when the chat's config turns on
// RecordModelTraces, runCore puts the chat's session folder in the context,
// and the transport every model request goes through records each exchange
// (request body with the transcript and tool results, raw response bytes)
// into model-traces.jsonl there. Without the context value the transport is
// a plain pass-through, so with the switch off nothing changes or is written.
package app

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"sync"
	"time"

	ev "yy/internal/eval"
)

// modelTraceKey is the context key carrying the trace target of a run.
type modelTraceKey struct{}

// modelTraceTarget is the chat's session folder and the turn being run, so
// a generated fixture can pick out the exchanges of a down-voted turn.
type modelTraceTarget struct {
	dir  string
	turn int
}

// withModelTrace returns ctx carrying the session folder a model trace is
// written to.
func withModelTrace(ctx context.Context, dir string) context.Context {
	return withModelTraceTurn(ctx, dir, 0)
}

// withModelTraceTurn returns ctx carrying the session folder and turn a
// model trace is written to.
func withModelTraceTurn(ctx context.Context, dir string, turn int) context.Context {
	if dir == "" {
		return ctx
	}
	return context.WithValue(ctx, modelTraceKey{}, modelTraceTarget{dir: dir, turn: turn})
}

// modelTraceFrom returns the trace target carried by ctx.
func modelTraceFrom(ctx context.Context) modelTraceTarget {
	if ctx == nil {
		return modelTraceTarget{}
	}
	t, _ := ctx.Value(modelTraceKey{}).(modelTraceTarget)
	return t
}

// modelTraceTransport records each model exchange whose request context
// carries a trace folder. It sits below the retry transports, so every
// attempt (including a retried one) is recorded as it went over the wire.
type modelTraceTransport struct {
	base http.RoundTripper
}

func (t *modelTraceTransport) baseRT() http.RoundTripper {
	if t != nil && t.base != nil {
		return t.base
	}
	return http.DefaultTransport
}

// RoundTrip forwards the request and, when the context names a trace folder,
// appends the request and the response to the chat's trace file.
func (t *modelTraceTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	target := modelTraceFrom(req.Context())
	if target.dir == "" {
		return t.baseRT().RoundTrip(req)
	}
	dir := target.dir
	body, err := readRequestBody(req)
	if err != nil {
		return t.baseRT().RoundTrip(req)
	}
	req = restoreBody(req, body)
	rec := ev.TraceRecord{
		At:      time.Now().UTC(),
		Turn:    target.turn,
		Method:  req.Method,
		Path:    req.URL.Path,
		Request: string(body),
	}
	resp, rerr := t.baseRT().RoundTrip(req)
	if rerr != nil {
		rec.Error = rerr.Error()
		_ = ev.AppendTrace(dir, rec)
		return nil, rerr
	}
	rec.Status = resp.StatusCode
	rec.ContentType = resp.Header.Get("Content-Type")
	if resp.Body == nil {
		_ = ev.AppendTrace(dir, rec)
		return resp, nil
	}
	resp.Body = &modelTraceBody{rc: resp.Body, dir: dir, rec: rec}
	return resp, nil
}

// modelTraceBody captures a response body as it is read and appends the
// finished record once, on EOF or Close, so a stream is not held back until
// it ends.
type modelTraceBody struct {
	rc   io.ReadCloser
	dir  string
	rec  ev.TraceRecord
	buf  bytes.Buffer
	once sync.Once
}

func (b *modelTraceBody) Read(p []byte) (int, error) {
	n, err := b.rc.Read(p)
	if n > 0 {
		b.buf.Write(p[:n])
	}
	if err == io.EOF {
		b.flush()
	}
	return n, err
}

func (b *modelTraceBody) Close() error {
	err := b.rc.Close()
	b.flush()
	return err
}

func (b *modelTraceBody) flush() {
	b.once.Do(func() {
		b.rec.Response = b.buf.String()
		_ = ev.AppendTrace(b.dir, b.rec)
	})
}
