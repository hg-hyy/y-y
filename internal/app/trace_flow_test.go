package app

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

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
