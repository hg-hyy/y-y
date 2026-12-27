package trace

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	oteltrace "go.opentelemetry.io/otel/trace"
	"go.opentelemetry.io/otel/trace/embedded"
)

func TestTraceSpansShareIDsAndDurations(t *testing.T) {
	at := time.Date(2026, 12, 27, 10, 0, 0, 0, time.UTC)
	tr := New("trace-1", at)
	if tr.ID() != "trace-1" || tr.RootID() == "" {
		t.Fatalf("trace = %q root %q, want trace-1 with a root span", tr.ID(), tr.RootID())
	}
	now := at
	tr.now = func() time.Time { return now }

	tool := tr.Start("read_file", KindTool, map[string]string{"tool": "read_file"})
	if tool.TraceID != "trace-1" || tool.SpanID == "" || tool.SpanID == tr.RootID() {
		t.Fatalf("tool handle = %+v, want a child span of the turn", tool)
	}
	now = now.Add(150 * time.Millisecond)
	sp := tr.Finish(tool, "ok", map[string]string{"call_id": "c1"})
	if sp.DurationMS != 150 {
		t.Fatalf("tool duration = %d ms, want 150", sp.DurationMS)
	}
	if sp.ParentID != tr.RootID() {
		t.Fatalf("tool parent = %q, want the turn span %q", sp.ParentID, tr.RootID())
	}
	if sp.Attrs["tool"] != "read_file" || sp.Attrs["call_id"] != "c1" || sp.Status != "ok" {
		t.Fatalf("tool span = %+v, want merged attrs and status", sp)
	}

	keyed := tr.StartKeyed("call-2", "bash", KindTool, nil)
	if keyed.SpanID == "" {
		t.Fatal("StartKeyed returned no span")
	}
	now = now.Add(40 * time.Millisecond)
	got, ok := tr.FinishKeyed("call-2", "failed", map[string]string{"error": "exit 1"})
	if !ok || got.DurationMS != 40 || got.Status != "failed" || got.Attrs["error"] != "exit 1" {
		t.Fatalf("FinishKeyed = %+v ok=%v, want a 40ms failed span", got, ok)
	}
	if _, ok := tr.FinishKeyed("call-2", "ok", nil); ok {
		t.Fatal("FinishKeyed finished the same key twice")
	}

	spans := tr.Spans()
	if len(spans) != 3 {
		t.Fatalf("spans = %d, want root + tool + keyed tool", len(spans))
	}
	if spans[0].Kind != KindTurn || spans[0].SpanID != tr.RootID() || spans[0].ParentID != "" {
		t.Fatalf("root span = %+v, want the turn root with no parent", spans[0])
	}
	spans[1].Attrs["tool"] = "mutated"
	if tr.Spans()[1].Attrs["tool"] != "read_file" {
		t.Fatal("Spans returned a view into the stored span's attrs")
	}
}

func TestTraceContextAndNilSafety(t *testing.T) {
	tr := New("", time.Time{})
	if tr.ID() == "" || tr.ID()[:6] != "trace-" {
		t.Fatalf("generated id = %q, want a trace- prefix", tr.ID())
	}
	ctx := With(context.Background(), tr)
	if From(ctx) != tr {
		t.Fatal("From(ctx) did not return the attached trace")
	}
	if From(context.Background()) != nil {
		t.Fatal("From on a plain context returned a trace")
	}
	var nilTrace *Trace
	if nilTrace.ID() != "" || nilTrace.RootID() != "" || nilTrace.Spans() != nil {
		t.Fatal("nil trace did not answer empty")
	}
	if h := nilTrace.Start("x", KindModel, nil); h.SpanID != "" {
		t.Fatalf("nil trace started a span: %+v", h)
	}
	if sp := nilTrace.Finish(Handle{SpanID: "s1"}, "ok", nil); sp.SpanID != "" {
		t.Fatalf("nil trace finished a span: %+v", sp)
	}
	if id := NewID(3, 7, time.Unix(0, 0)); id != "trace-c3-t7-0" {
		t.Fatalf("NewID = %q, want trace-c3-t7-0", id)
	}
}

// fakeProvider is a minimal OpenTelemetry TracerProvider that records the
// spans ExportOTel starts, so the export can be checked without an SDK.
type fakeProvider struct {
	embedded.TracerProvider
	mu    sync.Mutex
	seq   int
	spans []*fakeSpan
}

func (p *fakeProvider) Tracer(string, ...oteltrace.TracerOption) oteltrace.Tracer {
	return &fakeTracer{p: p}
}

type fakeTracer struct {
	embedded.Tracer
	p *fakeProvider
}

func (t *fakeTracer) Start(ctx context.Context, name string, opts ...oteltrace.SpanStartOption) (context.Context, oteltrace.Span) {
	cfg := oteltrace.NewSpanStartConfig(opts...)
	started := cfg.Timestamp()
	parent := oteltrace.SpanContextFromContext(ctx)
	t.p.mu.Lock()
	t.p.seq++
	tid := parent.TraceID()
	if !tid.IsValid() {
		tid = oteltrace.TraceID{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16}
	}
	sid := oteltrace.SpanID{0, 0, 0, 0, 0, 0, 0, byte(t.p.seq)}
	sp := &fakeSpan{
		p:     t.p,
		name:  name,
		sc:    oteltrace.NewSpanContext(oteltrace.SpanContextConfig{TraceID: tid, SpanID: sid, TraceFlags: oteltrace.FlagsSampled}),
		start: started,
		attrs: cfg.Attributes(),
	}
	sp.parent = parent.SpanID()
	t.p.spans = append(t.p.spans, sp)
	t.p.mu.Unlock()
	return oteltrace.ContextWithSpan(ctx, sp), sp
}

type fakeSpan struct {
	embedded.Span
	p      *fakeProvider
	name   string
	sc     oteltrace.SpanContext
	parent oteltrace.SpanID
	start  time.Time
	end    time.Time
	attrs  []attribute.KeyValue
}

func (s *fakeSpan) End(opts ...oteltrace.SpanEndOption) {
	cfg := oteltrace.NewSpanEndConfig(opts...)
	s.end = cfg.Timestamp()
}
func (s *fakeSpan) AddEvent(string, ...oteltrace.EventOption) {}
func (s *fakeSpan) AddLink(oteltrace.Link)                    {}
func (s *fakeSpan) IsRecording() bool                         { return true }
func (s *fakeSpan) RecordError(error, ...oteltrace.EventOption) {
}
func (s *fakeSpan) SpanContext() oteltrace.SpanContext       { return s.sc }
func (s *fakeSpan) SetStatus(codes.Code, string)             {}
func (s *fakeSpan) SetName(string)                           {}
func (s *fakeSpan) SetAttributes(kv ...attribute.KeyValue)   { s.attrs = append(s.attrs, kv...) }
func (s *fakeSpan) TracerProvider() oteltrace.TracerProvider { return s.p }

func (s *fakeSpan) attr(key string) string {
	for _, kv := range s.attrs {
		if string(kv.Key) == key {
			return kv.Value.AsString()
		}
	}
	return ""
}

func TestExportOTelKeepsParentChildTree(t *testing.T) {
	at := time.Date(2026, 12, 27, 10, 0, 0, 0, time.UTC)
	tr := New("trace-otel", at)
	now := at
	tr.now = func() time.Time { return now }
	tool := tr.Start("read_file", KindTool, map[string]string{"tool": "read_file"})
	now = now.Add(25 * time.Millisecond)
	tr.Finish(tool, "ok", nil)
	now = now.Add(100 * time.Millisecond)
	tr.Finish(tr.Root(), "ok", nil)

	fp := &fakeProvider{}
	old := otel.GetTracerProvider()
	otel.SetTracerProvider(fp)
	t.Cleanup(func() { otel.SetTracerProvider(old) })

	if err := ExportOTel(context.Background(), tr.Spans()); err != nil {
		t.Fatalf("ExportOTel: %v", err)
	}
	fp.mu.Lock()
	defer fp.mu.Unlock()
	if len(fp.spans) != 2 {
		t.Fatalf("exported %d spans, want 2", len(fp.spans))
	}
	root, child := fp.spans[0], fp.spans[1]
	if root.name != "turn" || root.parent.IsValid() {
		t.Fatalf("root span = %q parent %v, want a root turn span", root.name, root.parent)
	}
	if child.name != "read_file" || child.parent != root.sc.SpanID() {
		t.Fatalf("child span = %q parent %v, want read_file under the turn span %v", child.name, child.parent, root.sc.SpanID())
	}
	if got := child.attr("yy.trace_id"); got != "trace-otel" {
		t.Fatalf("child yy.trace_id = %q, want trace-otel", got)
	}
	if got := child.attr("yy.kind"); got != KindTool {
		t.Fatalf("child yy.kind = %q, want %q", got, KindTool)
	}
	if got := child.attr("yy.tool"); got != "read_file" {
		t.Fatalf("child yy.tool = %q, want read_file", got)
	}
	if !child.start.Equal(at.Add(0)) || !child.end.Equal(at.Add(25*time.Millisecond)) {
		t.Fatalf("child timing = %v..%v, want start %v and end +25ms", child.start, child.end, at)
	}
	if err := ExportOTel(context.Background(), nil); err != nil {
		t.Fatalf("ExportOTel(nil) = %v, want nil", err)
	}
}

type panicProvider struct{ embedded.TracerProvider }

func (panicProvider) Tracer(string, ...oteltrace.TracerOption) oteltrace.Tracer {
	return panicTracer{}
}

type panicTracer struct{ embedded.Tracer }

func (panicTracer) Start(context.Context, string, ...oteltrace.SpanStartOption) (context.Context, oteltrace.Span) {
	panic(errors.New("provider exploded"))
}

func TestExportOTelRecoversFromPanic(t *testing.T) {
	tr := New("trace-panic", time.Now())
	old := otel.GetTracerProvider()
	otel.SetTracerProvider(panicProvider{})
	t.Cleanup(func() { otel.SetTracerProvider(old) })
	err := ExportOTel(context.Background(), tr.Spans())
	if err == nil {
		t.Fatal("ExportOTel returned nil after the provider panicked, want an error")
	}
	if got := err.Error(); got == "" || got[:11] != "otel export" {
		t.Fatalf("ExportOTel error = %q, want an otel export error", got)
	}
}
