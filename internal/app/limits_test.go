package app

import (
	"context"
	"strings"
	"testing"

	"github.com/microsoft/agent-framework-go/agent"
	"github.com/microsoft/agent-framework-go/message"
	"github.com/microsoft/agent-framework-go/tool/functool"
)

// callThroughLimits runs one tool call through the limits middleware with a
// stub tool, so a test can count how many calls actually execute.
func callThroughLimits(t *testing.T, lim *turnLimits, name, args string, next func(context.Context) (any, error)) (any, *agent.FunctionInvocationContext) {
	t.Helper()
	hooks := (&app{}).limitsMiddleware().Hooks()
	inv := &agent.FunctionInvocationContext{
		Function: functool.MustNew(functool.Config{
			Name:        name,
			Description: "test tool",
		}, func(context.Context, struct{}) (string, error) { return "", nil }),
		CallID:    "call_1",
		Arguments: args,
	}
	ctx := withTurnLimits(context.Background(), lim)
	res, err := hooks.Function(next, ctx, inv)
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return res, inv
}

// TestToolBudgetStopsAfterLimit checks the per-turn budget: calls over it do
// not execute, the first over-budget call gets a note the model can answer,
// and a second one ends the tool loop.
func TestToolBudgetStopsAfterLimit(t *testing.T) {
	lim := newTurnLimits(2)
	executed := 0
	next := func(context.Context) (any, error) {
		executed++
		return "ok", nil
	}
	for i, args := range []string{`{"path":"a"}`, `{"path":"b"}`} {
		res, inv := callThroughLimits(t, lim, "read_file", args, next)
		if res != "ok" || inv.Terminate {
			t.Fatalf("call %d = %v, terminate=%v; want ok, false", i+1, res, inv.Terminate)
		}
	}
	res, inv := callThroughLimits(t, lim, "read_file", `{"path":"c"}`, next)
	if !strings.Contains(res.(string), "tool budget") || inv.Terminate {
		t.Fatalf("first over-budget call = %v, terminate=%v; want budget note, false", res, inv.Terminate)
	}
	res, inv = callThroughLimits(t, lim, "read_file", `{"path":"d"}`, next)
	if !strings.Contains(res.(string), "tool budget") || !inv.Terminate {
		t.Fatalf("second over-budget call = %v, terminate=%v; want budget note, true", res, inv.Terminate)
	}
	if executed != 2 {
		t.Fatalf("executed %d calls, want 2", executed)
	}
}

// TestLoopGuardStopsRepeatedFailure checks repeated identical failures inside
// the loop window: the second identical result carries a warning note, and
// the third occurrence is blocked and stops the tool loop.
func TestLoopGuardStopsRepeatedFailure(t *testing.T) {
	lim := newTurnLimits(30)
	executed := 0
	next := func(context.Context) (any, error) {
		executed++
		return "Error: file not found", nil
	}
	for i := 0; i < 2; i++ {
		res, inv := callThroughLimits(t, lim, "read_file", `{"path":"missing"}`, next)
		s, _ := res.(string)
		if inv.Terminate {
			t.Fatalf("call %d terminated early", i+1)
		}
		if has := strings.Contains(s, "already returned the same result"); has != (i == 1) {
			t.Fatalf("call %d result = %q, note present=%v", i+1, s, has)
		}
	}
	res, inv := callThroughLimits(t, lim, "read_file", `{"path":"missing"}`, next)
	if !strings.Contains(res.(string), "Stopped") || !inv.Terminate {
		t.Fatalf("repeated call = %v, terminate=%v; want stop note, true", res, inv.Terminate)
	}
	if executed != 2 {
		t.Fatalf("executed %d calls, want 2", executed)
	}
}

// TestLoopGuardCatchesInterleavedRepeat checks the ring window catches a loop
// split across two calls: in A, B, A, B, A the fifth call is the third A
// inside the window of the last six calls, so it is blocked even though no
// two identical calls are ever adjacent.
func TestLoopGuardCatchesInterleavedRepeat(t *testing.T) {
	lim := newTurnLimits(30)
	executed := 0
	nextA := func(context.Context) (any, error) { executed++; return "same A result", nil }
	nextB := func(context.Context) (any, error) { executed++; return "same B result", nil }
	argsA, argsB := `{"path":"a.txt"}`, `{"path":"b.txt"}`
	for i := 0; i < 4; i++ {
		args, next := argsA, nextA
		if i%2 == 1 {
			args, next = argsB, nextB
		}
		res, inv := callThroughLimits(t, lim, "read_file", args, next)
		if inv.Terminate {
			t.Fatalf("call %d terminated early", i+1)
		}
		// The second occurrence of either signature carries the warning note.
		if warned := strings.Contains(res.(string), "already returned"); warned != (i >= 2) {
			t.Fatalf("call %d result = %q, warned=%v", i+1, res, warned)
		}
	}
	// The fifth call is the third A inside the window of the last six calls.
	res, inv := callThroughLimits(t, lim, "read_file", argsA, nextA)
	if !strings.Contains(res.(string), "Stopped") || !inv.Terminate {
		t.Fatalf("fifth call = %v, terminate=%v; want stop note, true", res, inv.Terminate)
	}
	if executed != 4 {
		t.Fatalf("executed %d calls, want 4 (the fifth is blocked)", executed)
	}
}

// TestLoopGuardIgnoresChangingResults checks a call whose results differ each
// time is not treated as a loop.
func TestLoopGuardIgnoresChangingResults(t *testing.T) {
	lim := newTurnLimits(30)
	n := 0
	next := func(context.Context) (any, error) {
		n++
		return strings.Repeat("x", n), nil
	}
	for i := 0; i < 5; i++ {
		res, inv := callThroughLimits(t, lim, "read_file", `{"path":"a"}`, next)
		if inv.Terminate || strings.Contains(res.(string), "already returned") {
			t.Fatalf("call %d = %v, terminate=%v; want no loop guard", i+1, res, inv.Terminate)
		}
	}
	if n != 5 {
		t.Fatalf("executed %d calls, want 5", n)
	}
}

// TestLoopGuardSkipsScreenshotSuccess checks a successful screenshot is not a
// loop even though its text result is the same each time, while a failing
// screenshot is still guarded.
func TestLoopGuardSkipsScreenshotSuccess(t *testing.T) {
	lim := newTurnLimits(30)
	next := func(context.Context) (any, error) {
		return "Took a desktop screenshot (100x100 px, PNG)", nil
	}
	for i := 0; i < 4; i++ {
		res, inv := callThroughLimits(t, lim, "desktop_screenshot", `{}`, next)
		if inv.Terminate || strings.Contains(res.(string), "already returned") {
			t.Fatalf("screenshot %d = %v, terminate=%v; want untouched", i+1, res, inv.Terminate)
		}
	}
	lim = newTurnLimits(30)
	fail := func(context.Context) (any, error) { return "Error: no desktop", nil }
	for i := 0; i < 2; i++ {
		callThroughLimits(t, lim, "desktop_screenshot", `{}`, fail)
	}
	res, inv := callThroughLimits(t, lim, "desktop_screenshot", `{}`, fail)
	if !inv.Terminate || !strings.Contains(res.(string), "Stopped") {
		t.Fatalf("repeated failing screenshot = %v, terminate=%v; want stop", res, inv.Terminate)
	}
}

// TestTurnLimitsObserveUsage checks the usage meter counts model calls and
// input tokens and warns once when the turn crosses the high-usage line.
func TestTurnLimitsObserveUsage(t *testing.T) {
	lim := newTurnLimits(30)
	lim.ObserveUsage(message.UsageDetails{}, 1, "m")
	if lim.usageCalls != 0 {
		t.Fatalf("zero usage counted as a call: %d", lim.usageCalls)
	}
	lim.ObserveUsage(message.UsageDetails{InputTokenCount: 120_000, OutputTokenCount: 50, CachedInputTokenCount: 1000}, 1, "m")
	if lim.usageCalls != 1 || lim.inputTokens != 120_000 || lim.warnedTurn {
		t.Fatalf("after first call: calls=%d input=%d warned=%v", lim.usageCalls, lim.inputTokens, lim.warnedTurn)
	}
	lim.ObserveUsage(message.UsageDetails{InputTokenCount: 90_000, OutputTokenCount: 10}, 1, "m")
	if lim.usageCalls != 2 || lim.inputTokens != 210_000 || !lim.warnedTurn {
		t.Fatalf("after second call: calls=%d input=%d warned=%v", lim.usageCalls, lim.inputTokens, lim.warnedTurn)
	}
}

// TestToolBudgetDefault checks the budget defaults to 30 and honours a
// positive config value.
func TestToolBudgetDefault(t *testing.T) {
	if got := (config{}).Tools.maxCalls(); got != DefaultToolCallsPerTurn {
		t.Fatalf("default budget = %d, want %d", got, DefaultToolCallsPerTurn)
	}
	cfg := config{Tools: toolConfig{MaxCallsPerTurn: 5}}
	if got := cfg.Tools.maxCalls(); got != 5 {
		t.Fatalf("configured budget = %d, want 5", got)
	}
}

// TestLoopGuardStopsRepeatedFailingCall runs the real agent over the fake
// model: a tool that fails the same way three times is stopped on the third
// occurrence, so the model gets no fourth request.
func TestLoopGuardStopsRepeatedFailingCall(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	call := func(id string) modelTurn {
		return modelTurn{call: &modelCall{id: id, name: "read_file", args: `{"path":"missing.txt"}`}}
	}
	fm, baseURL := newFakeModel(t, call("c1"), call("c2"), call("c3"), call("c4"), modelTurn{text: "done"})
	yes := true
	a, tt := appInProject(t, dir, baseURL, &yes, nil)
	sendPrompt(t, tt, "read missing.txt")
	waitTurnDone(t, tt, a, 2)
	if got := fm.requests(); got != 3 {
		t.Fatalf("model requests = %d, want 3 (the third call is stopped)", got)
	}
}

// TestToolBudgetStopsLongTurn runs the real agent: with a budget of two tool
// calls, the third and fourth calls do not execute and the loop stops on the
// second over-budget call.
func TestToolBudgetStopsLongTurn(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	call := func(id, path string) modelTurn {
		return modelTurn{call: &modelCall{id: id, name: "read_file", args: `{"path":"` + path + `"}`}}
	}
	fm, baseURL := newFakeModel(t,
		call("c1", "a.txt"), call("c2", "b.txt"), call("c3", "c.txt"), call("c4", "d.txt"), modelTurn{text: "done"})
	yes := true
	a, tt := appInProject(t, dir, baseURL, &yes, func(cfg *config) {
		cfg.Tools.MaxCallsPerTurn = 2
	})
	sendPrompt(t, tt, "read four files")
	waitTurnDone(t, tt, a, 2)
	if got := fm.requests(); got != 4 {
		t.Fatalf("model requests = %d, want 4 (the fourth call is stopped)", got)
	}
}

// TestTurnLimitsAbsorb checks a fan-out branch's recorded usage folds into
// the main turn's meter: tokens, call count and cost, and crossing the cost
// cap stops the turn through the cap callback; a nil source is a no-op.
func TestTurnLimitsAbsorb(t *testing.T) {
	hit := false
	parent := newTurnLimits(30)
	parent.SetCostCap(1000, func() { hit = true })
	child := newTurnLimits(10)
	child.usageCalls = 2
	child.inputTokens = 150
	child.costMicros = 2000
	parent.Absorb(nil, 3)
	if parent.inputTokens != 0 || parent.usageCalls != 0 {
		t.Fatalf("Absorb(nil) changed the parent: %d tokens, %d calls", parent.inputTokens, parent.usageCalls)
	}
	parent.Absorb(child, 3)
	if parent.inputTokens != 150 || parent.usageCalls != 2 || parent.costMicros != 2000 {
		t.Fatalf("after Absorb: %d tokens, %d calls, cost %d; want 150, 2, 2000", parent.inputTokens, parent.usageCalls, parent.costMicros)
	}
	if !parent.CostExceeded() || !hit {
		t.Fatalf("Absorb over the cost cap: exceeded=%v callback=%v, want both true", parent.CostExceeded(), hit)
	}
	if child := newTurnLimits(10); child.usageCalls == 0 && parent.Calls() != 0 {
		t.Fatalf("parent calls = %d, want 0 (branches keep separate call budgets)", parent.Calls())
	}
}
