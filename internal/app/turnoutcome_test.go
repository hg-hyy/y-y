package app

import (
	"strings"
	"testing"

	"github.com/microsoft/agent-framework-go/message"

	"yy/internal/models"
	"yy/internal/session"
)

// TestClassifyTurn checks how a finished turn is labelled: cut off by the
// output limit, empty, or done.
func TestClassifyTurn(t *testing.T) {
	cases := []struct {
		name      string
		finish    string
		textLen   int
		toolCalls int
		want      turnOutcome
	}{
		{"stop with text", "stop", 10, 0, outcomeDone},
		{"stop with a tool call and no text", "stop", 0, 1, outcomeDone},
		{"tool_calls with a tool call", "tool_calls", 0, 1, outcomeDone},
		{"length is truncated even with text", "length", 10, 0, outcomeTruncated},
		{"length is truncated even with a tool call", "length", 0, 1, outcomeTruncated},
		{"nothing said and nothing called", "stop", 0, 0, outcomeEmpty},
		{"empty finish with nothing", "", 0, 0, outcomeEmpty},
	}
	for _, c := range cases {
		if got := classifyTurn(c.finish, c.textLen, c.toolCalls); got != c.want {
			t.Errorf("%s: classifyTurn(%q, %d, %d) = %q, want %q", c.name, c.finish, c.textLen, c.toolCalls, got, c.want)
		}
	}
}

// TestTurnLimitsCostCap checks the per-turn cost meter: priced usage adds up,
// crossing the cap stops the turn once, an unpriced model or no cap never
// trips it.
func TestTurnLimitsCostCap(t *testing.T) {
	t.Run("cap trips once and reports spent and cap", func(t *testing.T) {
		lim := newTurnLimits(30)
		lim.prices = models.Table{"m": {Input: 1, Output: 1}}
		lim.costCap = 150
		stops := 0
		lim.onCostCap = func() { stops++ }
		lim.observeUsage(message.UsageDetails{InputTokenCount: 100, OutputTokenCount: 0}, 1, "m")
		if lim.costExceeded() || stops != 0 {
			t.Fatalf("100 micros under the 150 cap tripped: exceeded=%v stops=%d", lim.costExceeded(), stops)
		}
		lim.observeUsage(message.UsageDetails{InputTokenCount: 100, OutputTokenCount: 0}, 1, "m")
		if !lim.costExceeded() || stops != 1 {
			t.Fatalf("200 micros over the 150 cap: exceeded=%v stops=%d", lim.costExceeded(), stops)
		}
		lim.observeUsage(message.UsageDetails{InputTokenCount: 100, OutputTokenCount: 0}, 1, "m")
		if stops != 1 {
			t.Fatalf("the cap callback ran %d times, want once", stops)
		}
		spent, capMicros := lim.costSpent()
		if spent != 300 || capMicros != 150 {
			t.Fatalf("costSpent = %d/%d, want 300/150", spent, capMicros)
		}
	})

	t.Run("an unpriced model never trips", func(t *testing.T) {
		lim := newTurnLimits(30)
		lim.prices = models.Table{"m": {Input: 1, Output: 1}}
		lim.costCap = 1
		lim.onCostCap = func() { t.Error("unpriced model tripped the cap") }
		lim.observeUsage(message.UsageDetails{InputTokenCount: 1_000_000}, 1, "unknown-model")
		if lim.costExceeded() {
			t.Fatal("an unpriced model must not trip the cap")
		}
		if spent, _ := lim.costSpent(); spent != 0 {
			t.Fatalf("unpriced usage counted %d micros", spent)
		}
	})

	t.Run("no cap never trips", func(t *testing.T) {
		lim := newTurnLimits(30)
		lim.prices = models.Table{"m": {Input: 1, Output: 1}}
		lim.onCostCap = func() { t.Error("no cap set but the cap tripped") }
		lim.observeUsage(message.UsageDetails{InputTokenCount: 1_000_000}, 1, "m")
		if lim.costExceeded() {
			t.Fatal("no cap set but costExceeded is true")
		}
		if spent, capMicros := lim.costSpent(); spent == 0 || capMicros != 0 {
			t.Fatalf("costSpent = %d/%d, want spent>0 and cap 0", spent, capMicros)
		}
	})
}

// TestCostCapConfig checks the config's cap converts to micro-dollars and
// zero or negative means no cap.
func TestCostCapConfig(t *testing.T) {
	if got := (costConfig{}).maxPerTurnMicros(); got != 0 {
		t.Fatalf("unset cap = %d, want 0", got)
	}
	if got := (costConfig{MaxPerTurnUSD: -1}).maxPerTurnMicros(); got != 0 {
		t.Fatalf("negative cap = %d, want 0", got)
	}
	if got := (costConfig{MaxPerTurnUSD: 0.5}).maxPerTurnMicros(); got != 500_000 {
		t.Fatalf("0.5 USD cap = %d micros, want 500000", got)
	}
}

// lastTurnEnd returns the text of the last turn_end event of a chat.
func lastTurnEnd(t *testing.T, dir string) string {
	t.Helper()
	events, err := session.Events(dir)
	if err != nil {
		t.Fatal(err)
	}
	text := ""
	for _, ev := range events {
		if ev.Type == "turn_end" {
			text = ev.Text
		}
	}
	return text
}

// TestTruncatedReplyContinuesOnce runs the real agent: a reply cut off by the
// output token limit is asked to continue once from where it stopped, the
// reply shown is the joined text, and the turn is recorded as done.
func TestTruncatedReplyContinuesOnce(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	fm, baseURL := newFakeModel(t,
		modelTurn{text: "part one ", finish: "length"},
		modelTurn{text: "part two"},
	)
	yes := true
	a, tt := appInProject(t, dir, baseURL, &yes, nil)
	sendPrompt(t, tt, "write a long answer")
	waitTurnDone(t, tt, a, 2)
	if got := fm.requests(); got != 2 {
		t.Fatalf("model requests = %d, want 2 (the cut reply is continued once)", got)
	}
	second := strings.Join(userTextsOf(fm.bodyAt(1)), "\n")
	if !strings.Contains(second, "cut off by the output token limit") {
		t.Fatalf("continuation request = %q, want the harness continuation note", second)
	}
	if got := lastReplyText(a); got != "part one part two" {
		t.Fatalf("reply = %q, want the joined text", got)
	}
	if got := lastTurnEnd(t, a.cur.store.Dir()); got != string(outcomeDone) {
		t.Fatalf("turn_end = %q, want %q", got, outcomeDone)
	}
}

// TestTruncatedReplyTwiceRecordsTruncated runs the real agent: when the
// continuation is also cut off, it is not continued a second time and the
// turn is recorded as truncated.
func TestTruncatedReplyTwiceRecordsTruncated(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	fm, baseURL := newFakeModel(t,
		modelTurn{text: "first half ", finish: "length"},
		modelTurn{text: "second half", finish: "length"},
		modelTurn{text: "never asked"},
	)
	yes := true
	a, tt := appInProject(t, dir, baseURL, &yes, nil)
	sendPrompt(t, tt, "write a very long answer")
	waitTurnDone(t, tt, a, 2)
	if got := fm.requests(); got != 2 {
		t.Fatalf("model requests = %d, want 2 (only one continuation)", got)
	}
	if got := lastReplyText(a); got != "first half second half" {
		t.Fatalf("reply = %q, want both parts", got)
	}
	if got := lastTurnEnd(t, a.cur.store.Dir()); got != string(outcomeTruncated) {
		t.Fatalf("turn_end = %q, want %q", got, outcomeTruncated)
	}
}

// TestEmptyTurnRecordsEmptyAndNotes runs the real agent: a turn with no text
// and no tool call is recorded as empty, and the next request carries a
// harness note telling the model to answer directly.
func TestEmptyTurnRecordsEmptyAndNotes(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	fm, baseURL := newFakeModel(t,
		modelTurn{text: ""},
		modelTurn{text: "here is the answer"},
	)
	yes := true
	a, tt := appInProject(t, dir, baseURL, &yes, nil)
	sendPrompt(t, tt, "say something")
	waitTurnDone(t, tt, a, 2)
	if got := lastTurnEnd(t, a.cur.store.Dir()); got != string(outcomeEmpty) {
		t.Fatalf("turn_end = %q, want %q", got, outcomeEmpty)
	}
	sendPrompt(t, tt, "again")
	waitTurnDone(t, tt, a, 4)
	if got := fm.requests(); got != 2 {
		t.Fatalf("model requests = %d, want 2", got)
	}
	next := strings.Join(userTextsOf(fm.bodyAt(1)), "\n")
	if !strings.Contains(next, "without any answer text or tool call") {
		t.Fatalf("next request = %q, want the empty-turn note", next)
	}
}

// TestCostCapStopsTurn runs the real agent with a tiny per-turn cost cap: the
// first priced call trips it, the turn stops with a clear error, keeps the
// text already streamed, records cost_capped, and never asks for a
// continuation.
func TestCostCapStopsTurn(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	fm, baseURL := newFakeModel(t,
		modelTurn{
			text:   "part of the answer",
			usage:  &modelUsage{prompt: 1_000_000, completion: 0},
			finish: "length",
		},
		modelTurn{text: "never asked"},
	)
	yes := true
	a, tt := appInProject(t, dir, baseURL, &yes, func(cfg *config) {
		cfg.Model = "gpt-4.1-mini"
		cfg.Cost.MaxPerTurnUSD = 0.01
	})
	sendPrompt(t, tt, "do something expensive")
	waitTurnDone(t, tt, a, 2)
	if got := fm.requests(); got != 1 {
		t.Fatalf("model requests = %d, want 1 (no continuation after the cap)", got)
	}
	turns := a.turns.Peek()
	if len(turns) == 0 {
		t.Fatal("no turn recorded")
	}
	if errText := turns[len(turns)-1].err.Peek(); !strings.Contains(errText, "cost cap reached") {
		t.Fatalf("turn error = %q, want the cost cap message", errText)
	}
	if got := lastReplyText(a); got != "part of the answer" {
		t.Fatalf("reply = %q, want the text streamed before the cap", got)
	}
	if got := lastTurnEnd(t, a.cur.store.Dir()); got != string(outcomeCostCapped) {
		t.Fatalf("turn_end = %q, want %q", got, outcomeCostCapped)
	}
}
