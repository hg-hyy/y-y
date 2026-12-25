package app

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/microsoft/agent-framework-go/agent"
	"github.com/microsoft/agent-framework-go/message"
	"github.com/microsoft/agent-framework-go/tool/functool"

	"yy/internal/models"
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

// TestToolBudgetWarnsAtSeventyPercent checks the wrap-up note: once the turn
// has used toolBudgetWarnPercent of its budget the tool result tells the
// model to start wrapping up, and the note is said only once.
func TestToolBudgetWarnsAtSeventyPercent(t *testing.T) {
	lim := newTurnLimits(10)
	executed := 0
	next := func(context.Context) (any, error) {
		executed++
		return fmt.Sprintf("result %d", executed), nil
	}
	for i := 1; i <= 9; i++ {
		res, inv := callThroughLimits(t, lim, "read_file", fmt.Sprintf(`{"path":"f%d"}`, i), next)
		s, _ := res.(string)
		if inv.Terminate {
			t.Fatalf("call %d terminated early", i)
		}
		has := strings.Contains(s, "start wrapping up")
		if has != (i == 7) {
			t.Fatalf("call %d result = %q, wrap-up note present=%v, want %v", i, s, has, i == 7)
		}
		if has && !strings.Contains(s, "7 of 10 tool calls") {
			t.Fatalf("call %d result = %q, want it to name 7 of 10 calls", i, s)
		}
	}
	if executed != 9 {
		t.Fatalf("executed %d calls, want 9", executed)
	}
}

// TestToolBudgetShrinksWithContextAndCost checks the effective budget: the
// base holds while the context or cost is under toolBudgetPressureStart of
// its limit, shrinks linearly to toolBudgetMin as either reaches its limit,
// and the shrunk budget is what blocks calls and what the budget note names.
func TestToolBudgetShrinksWithContextAndCost(t *testing.T) {
	lim := newTurnLimits(30)
	lim.prices = models.Table{"m": {Input: 1, Output: 1, Context: 100_000}}
	lim.ObserveUsage(message.UsageDetails{InputTokenCount: 50_000}, 1, "m")
	if got := lim.budgetLocked(); got != 30 {
		t.Fatalf("at 50%% of the window the budget = %d, want 30", got)
	}
	lim.ObserveUsage(message.UsageDetails{InputTokenCount: 70_000}, 1, "m")
	if got := lim.budgetLocked(); got != 30 {
		t.Fatalf("at 70%% of the window the budget = %d, want 30", got)
	}
	lim.ObserveUsage(message.UsageDetails{InputTokenCount: 80_000}, 1, "m")
	if got := lim.budgetLocked(); got != 24 {
		t.Fatalf("at 80%% of the window the budget = %d, want 24", got)
	}
	lim.ObserveUsage(message.UsageDetails{InputTokenCount: 100_000}, 1, "m")
	if got := lim.budgetLocked(); got != toolBudgetMin {
		t.Fatalf("at the window limit the budget = %d, want %d", got, toolBudgetMin)
	}

	cost := newTurnLimits(30)
	cost.prices = models.Table{"m": {Input: 1, Output: 1}}
	cost.SetCostCap(1000, nil)
	cost.costMicros = 800
	if got := cost.budgetLocked(); got != 24 {
		t.Fatalf("at 80%% of the cost cap the budget = %d, want 24", got)
	}

	shrunk := newTurnLimits(10)
	shrunk.prices = models.Table{"m": {Input: 1, Output: 1, Context: 100_000}}
	shrunk.ObserveUsage(message.UsageDetails{InputTokenCount: 100_000}, 1, "m")
	if got := shrunk.budgetLocked(); got != toolBudgetMin {
		t.Fatalf("shrunk budget = %d, want %d", got, toolBudgetMin)
	}
	executed := 0
	next := func(context.Context) (any, error) {
		executed++
		return fmt.Sprintf("ok %d", executed), nil
	}
	for i := 1; i <= toolBudgetMin; i++ {
		res, inv := callThroughLimits(t, shrunk, "read_file", fmt.Sprintf(`{"path":"f%d"}`, i), next)
		if inv.Terminate {
			t.Fatalf("call %d terminated early", i)
		}
		if s, _ := res.(string); !strings.HasPrefix(s, "ok ") {
			t.Fatalf("call %d result = %q, want it to run", i, s)
		}
	}
	res, inv := callThroughLimits(t, shrunk, "read_file", `{"path":"over"}`, next)
	if s, _ := res.(string); !strings.Contains(s, "used up (10 calls)") || inv.Terminate {
		t.Fatalf("call over the shrunk budget = %q, terminate=%v; want the 10-call budget note, false", s, inv.Terminate)
	}
	if executed != toolBudgetMin {
		t.Fatalf("executed %d calls, want %d", executed, toolBudgetMin)
	}
}

// TestToolBudgetDefault checks the budget defaults to 60, honours a positive
// config value and takes -1 as no limit.
func TestToolBudgetDefault(t *testing.T) {
	if DefaultToolCallsPerTurn != 60 {
		t.Fatalf("DefaultToolCallsPerTurn = %d, want 60", DefaultToolCallsPerTurn)
	}
	if got := (config{}).Tools.maxCalls(); got != DefaultToolCallsPerTurn {
		t.Fatalf("default budget = %d, want %d", got, DefaultToolCallsPerTurn)
	}
	cfg := config{Tools: toolConfig{MaxCallsPerTurn: 5}}
	if got := cfg.Tools.maxCalls(); got != 5 {
		t.Fatalf("configured budget = %d, want 5", got)
	}
	unlimited := config{Tools: toolConfig{MaxCallsPerTurn: -1}}
	if got := unlimited.Tools.maxCalls(); got != toolCallsUnlimited {
		t.Fatalf("unlimited budget = %d, want %d", got, toolCallsUnlimited)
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

// TestToolBudgetWarnsLongTurn runs the real agent: with a budget of ten tool
// calls the seventh call's result carries the wrap-up note, and the turn
// still reaches its final answer.
func TestToolBudgetWarnsLongTurn(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	turns := make([]modelTurn, 0, 8)
	for i := 1; i <= 7; i++ {
		turns = append(turns, modelTurn{call: &modelCall{
			id: fmt.Sprintf("c%d", i), name: "read_file", args: fmt.Sprintf(`{"path":"f%d.txt"}`, i),
		}})
	}
	turns = append(turns, modelTurn{text: "done"})
	fm, baseURL := newFakeModel(t, turns...)
	yes := true
	a, tt := appInProject(t, dir, baseURL, &yes, func(cfg *config) {
		cfg.Tools.MaxCallsPerTurn = 10
	})
	sendPrompt(t, tt, "read seven files")
	waitTurnDone(t, tt, a, 2)
	if got := fm.requests(); got != 8 {
		t.Fatalf("model requests = %d, want 8", got)
	}
	res := fm.lastToolResults()
	if len(res) != 7 {
		t.Fatalf("tool results = %d, want 7", len(res))
	}
	if strings.Contains(res[5], "start wrapping up") {
		t.Fatalf("sixth result = %q, want no wrap-up note yet", res[5])
	}
	if !strings.Contains(res[6], "[harness] 7 of 10 tool calls used this turn") {
		t.Fatalf("seventh result = %q, want the wrap-up note", res[6])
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
