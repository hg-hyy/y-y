package trace

import (
	"context"
	"testing"
	"time"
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
