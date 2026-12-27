// Package trace correlates everything one user turn does under a single
// trace id. The turn is the root span; each model call, each tool call and
// each remote request is a child span that points at the turn span, so a
// journal line, an audit entry or a call log line can be tied back to the
// turn and to its parent. Durations are wall-clock milliseconds.
package trace

import (
	"context"
	"fmt"
	"sync"
	"time"
)

// Kinds of span.
const (
	KindTurn   = "turn"
	KindModel  = "model"
	KindTool   = "tool"
	KindRemote = "remote"
)

// Span is one node of a turn trace.
type Span struct {
	TraceID    string            `json:"trace_id"`
	SpanID     string            `json:"span_id"`
	ParentID   string            `json:"parent_id,omitempty"`
	Name       string            `json:"name"`
	Kind       string            `json:"kind,omitempty"`
	StartMS    int64             `json:"start_ms"`
	DurationMS int64             `json:"duration_ms,omitempty"`
	Status     string            `json:"status,omitempty"`
	Attrs      map[string]string `json:"attrs,omitempty"`
}

// Handle names a span a caller started, so it can finish it later.
type Handle struct {
	TraceID string
	SpanID  string
	key     string
}

// Trace collects the spans of one turn. It is safe for concurrent use by the
// turn's goroutines.
type Trace struct {
	mu     sync.Mutex
	id     string
	root   string
	now    func() time.Time
	seq    int
	spans  []Span
	keys   map[string]string
	starts map[string]time.Time
}

// NewID names a turn trace from the chat, the turn number and the clock.
func NewID(conv, turn int, at time.Time) string {
	if at.IsZero() {
		at = time.Now()
	}
	return fmt.Sprintf("trace-c%d-t%d-%x", conv, turn, at.UnixNano())
}

// New starts a trace with its root turn span at the given time (zero: now).
// An empty id is generated from the clock.
func New(id string, at time.Time) *Trace {
	if at.IsZero() {
		at = time.Now()
	}
	if id == "" {
		id = fmt.Sprintf("trace-%x", at.UnixNano())
	}
	t := &Trace{id: id, now: time.Now, keys: map[string]string{}, starts: map[string]time.Time{}}
	t.seq = 1
	t.spans = []Span{{
		TraceID: id,
		SpanID:  "s1",
		Name:    "turn",
		Kind:    KindTurn,
		StartMS: at.UnixMilli(),
	}}
	t.root = "s1"
	return t
}

// ID returns the trace id shared by all spans.
func (t *Trace) ID() string {
	if t == nil {
		return ""
	}
	return t.id
}

// RootID returns the span id of the root turn span.
func (t *Trace) RootID() string {
	if t == nil {
		return ""
	}
	return t.root
}

// Root returns the handle of the root turn span.
func (t *Trace) Root() Handle {
	if t == nil {
		return Handle{}
	}
	return Handle{TraceID: t.id, SpanID: t.root}
}

// Start opens a child span under the root turn span. name is the span's
// label and kind its class (model, tool, remote).
func (t *Trace) Start(name, kind string, attrs map[string]string) Handle {
	return t.StartKeyed("", name, kind, attrs)
}

// StartKeyed opens a child span under the root span and remembers it under
// key, so a callback that only has the key (a tool call id) can finish it
// with FinishKeyed.
func (t *Trace) StartKeyed(key, name, kind string, attrs map[string]string) Handle {
	if t == nil {
		return Handle{}
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	t.seq++
	id := fmt.Sprintf("s%d", t.seq)
	start := t.now()
	t.spans = append(t.spans, Span{
		TraceID:  t.id,
		SpanID:   id,
		ParentID: t.root,
		Name:     name,
		Kind:     kind,
		StartMS:  start.UnixMilli(),
		Attrs:    cloneAttrs(attrs),
	})
	t.starts[id] = start
	if key != "" {
		t.keys[key] = id
	}
	return Handle{TraceID: t.id, SpanID: id, key: key}
}

// Finish closes the span a handle names with a status and extra attributes,
// and returns the finished span with its duration.
func (t *Trace) Finish(h Handle, status string, attrs map[string]string) Span {
	if t == nil || h.SpanID == "" {
		return Span{}
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	for i := range t.spans {
		sp := &t.spans[i]
		if sp.SpanID != h.SpanID {
			continue
		}
		start, ok := t.starts[sp.SpanID]
		if !ok {
			start = time.UnixMilli(sp.StartMS)
		}
		d := t.now().Sub(start)
		ms := d.Milliseconds()
		if d > 0 && ms == 0 {
			ms = 1
		}
		if ms < 0 {
			ms = 0
		}
		sp.DurationMS = ms
		delete(t.starts, sp.SpanID)
		sp.Status = status
		if len(attrs) > 0 {
			if sp.Attrs == nil {
				sp.Attrs = map[string]string{}
			}
			for k, v := range attrs {
				sp.Attrs[k] = v
			}
		}
		cp := sp.clone()
		if h.key != "" {
			delete(t.keys, h.key)
		}
		return cp
	}
	return Span{}
}

// FinishKeyed closes the span started under key. The bool reports whether
// such a span was open.
func (t *Trace) FinishKeyed(key, status string, attrs map[string]string) (Span, bool) {
	if t == nil || key == "" {
		return Span{}, false
	}
	t.mu.Lock()
	id, ok := t.keys[key]
	t.mu.Unlock()
	if !ok {
		return Span{}, false
	}
	sp := t.Finish(Handle{TraceID: t.id, SpanID: id, key: key}, status, attrs)
	return sp, sp.SpanID != ""
}

// Spans returns copies of every span in start order.
func (t *Trace) Spans() []Span {
	if t == nil {
		return nil
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	out := make([]Span, len(t.spans))
	for i, sp := range t.spans {
		out[i] = sp.clone()
	}
	return out
}

func (s Span) clone() Span {
	s.Attrs = cloneAttrs(s.Attrs)
	return s
}

func cloneAttrs(in map[string]string) map[string]string {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string]string, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

type ctxKey struct{}

// With attaches a trace to ctx so the model, tool and remote layers can add
// their spans to it.
func With(ctx context.Context, t *Trace) context.Context {
	if t == nil {
		return ctx
	}
	return context.WithValue(ctx, ctxKey{}, t)
}

// From returns the turn trace carried by ctx, nil when there is none.
func From(ctx context.Context) *Trace {
	t, _ := ctx.Value(ctxKey{}).(*Trace)
	return t
}
