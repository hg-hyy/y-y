package app

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	oteltrace "go.opentelemetry.io/otel/trace"
	"go.opentelemetry.io/otel/trace/embedded"

	"yy/internal/audit"
	"yy/internal/session"
)

// TestTurnTraceLinksJournalModelToolAndAudit runs a real turn with one tool
// call and checks the unified trace: the turn_start and turn_end lines carry
// the same trace id, every model and tool journal line shares that trace id
// and points at the turn root span with a positive duration, the turn_stats
// record splits model and tool time, the reply's usage detail shows both
// call times, and the audit entry for the tool invocation carries the trace
// id.
func TestTurnTraceLinksJournalModelToolAndAudit(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	_, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "trace-call-1", name: "write_file", args: `{"path":"note.txt","content":"hi"}`}},
		modelTurn{text: "done", delay: 20 * time.Millisecond},
	)
	yes := true
	a, tt := appInProject(t, dir, baseURL, &yes, nil)
	sendPrompt(t, tt, "write note.txt")
	waitTurnDone(t, tt, a, 2)

	events, err := session.Events(a.cur.store.Dir())
	if err != nil {
		t.Fatal(err)
	}
	var traceID, endTrace string
	var modelEvents, toolEvents []session.Event
	var stats turnStat
	for _, ev := range events {
		switch ev.Type {
		case "turn_start":
			if traceID != "" && ev.TraceID != traceID {
				t.Fatalf("turn_start trace id = %q, want %q", ev.TraceID, traceID)
			}
			traceID = ev.TraceID
		case "turn_end":
			endTrace = ev.TraceID
		case "model":
			modelEvents = append(modelEvents, ev)
		case "tool":
			if ev.Tool == "write_file" {
				toolEvents = append(toolEvents, ev)
			}
		case eventTurnStats:
			if err := json.Unmarshal([]byte(ev.Text), &stats); err != nil {
				t.Fatalf("turn_stats event %q is not a turnStat: %v", ev.Text, err)
			}
		}
	}
	if traceID == "" || !strings.HasPrefix(traceID, "trace-c") {
		t.Fatalf("turn_start trace id = %q, want a generated trace id", traceID)
	}
	if endTrace != traceID {
		t.Fatalf("turn_end trace id = %q, want the turn's %q", endTrace, traceID)
	}
	if len(modelEvents) != 2 {
		t.Fatalf("model events = %d, want 2 (one per model call)", len(modelEvents))
	}
	for i, ev := range modelEvents {
		if ev.TraceID != traceID || ev.SpanID == "" || ev.ParentID != "s1" || ev.DurationMS <= 0 || ev.Text == "" {
			t.Fatalf("model event %d = %+v, want trace %q under root span s1 with a host and a duration", i, ev, traceID)
		}
	}
	if len(toolEvents) != 1 {
		t.Fatalf("tool events = %d, want 1", len(toolEvents))
	}
	te := toolEvents[0]
	if te.TraceID != traceID || te.SpanID == "" || te.ParentID != "s1" || te.DurationMS <= 0 || te.CallID != "trace-call-1" {
		t.Fatalf("tool event = %+v, want trace %q under root span s1 with call id and duration", te, traceID)
	}
	if stats.ModelMS <= 0 || stats.ToolMS <= 0 {
		t.Fatalf("turn_stats call time = model %d ms, tool %d ms, want both positive", stats.ModelMS, stats.ToolMS)
	}

	turns := a.turns.Peek()
	if len(turns) == 0 {
		t.Fatal("no turn recorded")
	}
	usage := turns[len(turns)-1].usage
	if usage.ModelMS <= 0 || usage.ToolMS <= 0 {
		t.Fatalf("turn usage call time = model %d ms, tool %d ms, want both positive", usage.ModelMS, usage.ToolMS)
	}
	detail := turnUsageDetail(usage)
	if !strings.Contains(detail, "model ") || !strings.Contains(detail, "tools ") {
		t.Fatalf("usage detail = %q, want model and tools call time", detail)
	}

	found := false
	for _, e := range audit.Recent(200) {
		if e.Type == audit.TypeTool && e.Tool == "write_file" && e.Action == "invoked" && e.TraceID == traceID {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("no audit entry for the tool invocation carries trace id %q", traceID)
	}
}

// recordingProvider is a minimal OpenTelemetry TracerProvider that records
// the spans started through it. When panicOn is set, starting a span with
// that name panics, so the export's failure path can be exercised while the
// rest of the provider still works.
type recordingProvider struct {
	embedded.TracerProvider
	panicOn string
	mu      sync.Mutex
	spans   []recordedSpan
}

type recordedSpan struct {
	name    string
	traceID string
	kind    string
}

func (p *recordingProvider) Tracer(string, ...oteltrace.TracerOption) oteltrace.Tracer {
	return &recordingTracer{p: p}
}

type recordingTracer struct {
	embedded.Tracer
	p *recordingProvider
}

func (t *recordingTracer) Start(ctx context.Context, name string, opts ...oteltrace.SpanStartOption) (context.Context, oteltrace.Span) {
	if t.p.panicOn != "" && name == t.p.panicOn {
		panic("tracer exploded")
	}
	cfg := oteltrace.NewSpanStartConfig(opts...)
	var traceID, kind string
	for _, kv := range cfg.Attributes() {
		switch string(kv.Key) {
		case "yy.trace_id":
			traceID = kv.Value.AsString()
		case "yy.kind":
			kind = kv.Value.AsString()
		}
	}
	t.p.mu.Lock()
	t.p.spans = append(t.p.spans, recordedSpan{name: name, traceID: traceID, kind: kind})
	t.p.mu.Unlock()
	return oteltrace.ContextWithSpan(ctx, &recordingSpan{p: t.p}), &recordingSpan{p: t.p}
}

type recordingSpan struct {
	embedded.Span
	p *recordingProvider
}

func (s *recordingSpan) End(...oteltrace.SpanEndOption)              {}
func (s *recordingSpan) AddEvent(string, ...oteltrace.EventOption)   {}
func (s *recordingSpan) AddLink(oteltrace.Link)                      {}
func (s *recordingSpan) IsRecording() bool                           { return true }
func (s *recordingSpan) RecordError(error, ...oteltrace.EventOption) {}
func (s *recordingSpan) SpanContext() oteltrace.SpanContext          { return oteltrace.SpanContext{} }
func (s *recordingSpan) SetStatus(codes.Code, string)                {}
func (s *recordingSpan) SetName(string)                              {}
func (s *recordingSpan) SetAttributes(...attribute.KeyValue)         {}
func (s *recordingSpan) TracerProvider() oteltrace.TracerProvider    { return s.p }

// TestTurnExportsTraceOnlyWhenOtelEnabled checks the export switch: with
// extensions.otel off no turn trace reaches the tracer provider; with it on
// the turn and its model span are exported under the turn's trace id.
func TestTurnExportsTraceOnlyWhenOtelEnabled(t *testing.T) {
	for _, on := range []bool{false, true} {
		name := "off"
		if on {
			name = "on"
		}
		t.Run(name, func(t *testing.T) {
			isolateProfile(t)
			dir := t.TempDir()
			_, baseURL := newFakeModel(t, modelTurn{text: "ok"})
			fp := &recordingProvider{}
			old := otel.GetTracerProvider()
			otel.SetTracerProvider(fp)
			t.Cleanup(func() { otel.SetTracerProvider(old) })
			a, tt := appInProject(t, dir, baseURL, boolPtr(true), func(c *config) {
				c.Extensions.OTel = boolPtr(on)
			})
			sendPrompt(t, tt, "hi")
			waitTurnDone(t, tt, a, 2)

			events, err := session.Events(a.cur.store.Dir())
			if err != nil {
				t.Fatal(err)
			}
			traceID := ""
			for _, ev := range events {
				if ev.Type == "turn_end" {
					traceID = ev.TraceID
				}
			}
			if traceID == "" {
				t.Fatal("turn_end carries no trace id")
			}
			fp.mu.Lock()
			spans := append([]recordedSpan(nil), fp.spans...)
			fp.mu.Unlock()
			sawTurn, sawModel := false, false
			for _, sp := range spans {
				if sp.traceID != traceID {
					continue
				}
				if sp.name == "turn" && sp.kind == "turn" {
					sawTurn = true
				}
				if sp.name == "model" && sp.kind == "model" {
					sawModel = true
				}
			}
			if on && (!sawTurn || !sawModel) {
				t.Fatalf("exported spans = %+v, want the turn and model spans for %q", spans, traceID)
			}
			if !on && (sawTurn || sawModel) {
				t.Fatalf("exported spans = %+v with otel off, want none for %q", spans, traceID)
			}
		})
	}
}

// TestTurnSurvivesOtelExportFailure checks a panicking tracer provider on
// the turn span does not take the turn down: the export is best effort and
// the turn still ends done with the model's answer.
func TestTurnSurvivesOtelExportFailure(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	_, baseURL := newFakeModel(t, modelTurn{text: "still ok"})
	fp := &recordingProvider{panicOn: "turn"}
	old := otel.GetTracerProvider()
	otel.SetTracerProvider(fp)
	t.Cleanup(func() { otel.SetTracerProvider(old) })
	yes := true
	a, tt := appInProject(t, dir, baseURL, &yes, func(c *config) {
		c.Extensions.OTel = boolPtr(true)
	})
	sendPrompt(t, tt, "hi")
	waitTurnDone(t, tt, a, 2)
	if got := lastReplyText(a); got != "still ok" {
		t.Fatalf("reply = %q, want the model's answer despite the export failure", got)
	}
	if got := lastTurnEnd(t, a.cur.store.Dir()); got != string(outcomeDone) {
		t.Fatalf("turn_end = %q, want %q", got, outcomeDone)
	}
}
