package app

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/microsoft/agent-framework-go/message"

	"yy/internal/models"
)

// TestToolBudgetUnlimitedRunsPastSixty checks the unlimited tier: with -1
// no call is refused for the budget, the meter reads -1, the wrap-up note
// never fires, and zero still means the default.
func TestToolBudgetUnlimitedRunsPastSixty(t *testing.T) {
	if got := newTurnLimits(0).budget; got != DefaultToolCallsPerTurn {
		t.Fatalf("newTurnLimits(0).budget = %d, want %d", got, DefaultToolCallsPerTurn)
	}
	lim := newTurnLimits(toolCallsUnlimited)
	if got := lim.EffectiveBudget(); got != toolCallsUnlimited {
		t.Fatalf("EffectiveBudget of an unlimited turn = %d, want %d", got, toolCallsUnlimited)
	}
	lim.prices = models.Table{"m": {Input: 1, Output: 1, Context: 100_000}}
	lim.ObserveUsage(message.UsageDetails{InputTokenCount: 99_000}, 1, "m")
	if got := lim.EffectiveBudget(); got != toolCallsUnlimited {
		t.Fatalf("EffectiveBudget under 99%% context pressure = %d, want %d", got, toolCallsUnlimited)
	}
	executed := 0
	next := func(context.Context) (any, error) {
		executed++
		return fmt.Sprintf("ok %d", executed), nil
	}
	for i := 1; i <= 70; i++ {
		res, inv := callThroughLimits(t, lim, "read_file", fmt.Sprintf(`{"path":"f%d.txt"}`, i), next)
		s, _ := res.(string)
		if inv.Terminate || !strings.HasPrefix(s, "ok ") {
			t.Fatalf("call %d = %q, terminate=%v; want it to run untouched", i, s, inv.Terminate)
		}
		if strings.Contains(s, "tool budget") || strings.Contains(s, "start wrapping up") {
			t.Fatalf("call %d = %q; an unlimited turn has no budget note", i, s)
		}
	}
	if executed != 70 {
		t.Fatalf("executed %d calls, want 70", executed)
	}
	if lim.BudgetExhausted() || lim.ToolLoopStopped() {
		t.Fatalf("unlimited turn stopped: exhausted=%v stopped=%v", lim.BudgetExhausted(), lim.ToolLoopStopped())
	}
}

// TestToolBudgetPressureStartsAtSeventy checks the shrink curve: the base
// holds up to toolBudgetPressureStart of the window or cost cap, then falls
// linearly to toolBudgetMin at the limit.
func TestToolBudgetPressureStartsAtSeventy(t *testing.T) {
	if toolBudgetPressureStart != 70 || toolBudgetMin != 10 {
		t.Fatalf("pressure start/min = %d/%d, want 70/10", toolBudgetPressureStart, toolBudgetMin)
	}
	lim := newTurnLimits(30)
	lim.prices = models.Table{"m": {Input: 1, Output: 1, Context: 100_000}}
	for _, tc := range []struct {
		input int64
		want  int
	}{
		{70_000, 30},
		{80_000, 24},
		{90_000, 17},
		{100_000, 10},
	} {
		lim.ObserveUsage(message.UsageDetails{InputTokenCount: tc.input}, 1, "m")
		if got := lim.EffectiveBudget(); got != tc.want {
			t.Fatalf("at %d%% of the window the budget = %d, want %d", tc.input/1000, got, tc.want)
		}
	}
	cost := newTurnLimits(30)
	cost.SetCostCap(1000, nil)
	cost.costMicros = 700
	if got := cost.EffectiveBudget(); got != 30 {
		t.Fatalf("at 70%% of the cost cap the budget = %d, want 30", got)
	}
	cost.costMicros = 750
	if got := cost.EffectiveBudget(); got != 27 {
		t.Fatalf("at 75%% of the cost cap the budget = %d, want 27", got)
	}
	cost.costMicros = 900
	if got := cost.EffectiveBudget(); got != 17 {
		t.Fatalf("at 90%% of the cost cap the budget = %d, want 17", got)
	}
}

// TestToolBudgetExhaustedSeparateFromLoopGuard checks the two flags: a
// refused budget call sets BudgetExhausted, the second one also stops the
// loop, and a repeated call blocked by the loop guard stops the loop without
// claiming the budget ran out.
func TestToolBudgetExhaustedSeparateFromLoopGuard(t *testing.T) {
	lim := newTurnLimits(2)
	next := func(context.Context) (any, error) { return "ok", nil }
	for i := 0; i < 2; i++ {
		callThroughLimits(t, lim, "read_file", fmt.Sprintf(`{"path":"f%d"}`, i), next)
	}
	if lim.BudgetExhausted() || lim.ToolLoopStopped() {
		t.Fatalf("within budget: exhausted=%v stopped=%v, want both false", lim.BudgetExhausted(), lim.ToolLoopStopped())
	}
	res, inv := callThroughLimits(t, lim, "read_file", `{"path":"over"}`, next)
	if !strings.Contains(res.(string), "tool budget") || inv.Terminate {
		t.Fatalf("first over-budget call = %v, terminate=%v; want note, false", res, inv.Terminate)
	}
	if !lim.BudgetExhausted() || lim.ToolLoopStopped() {
		t.Fatalf("after the first refusal: exhausted=%v stopped=%v, want true/false", lim.BudgetExhausted(), lim.ToolLoopStopped())
	}
	res, inv = callThroughLimits(t, lim, "read_file", `{"path":"over2"}`, next)
	if !inv.Terminate {
		t.Fatalf("second over-budget call = %v, want terminate", res)
	}
	if !lim.BudgetExhausted() || !lim.ToolLoopStopped() {
		t.Fatalf("after the second refusal: exhausted=%v stopped=%v, want both true", lim.BudgetExhausted(), lim.ToolLoopStopped())
	}

	guard := newTurnLimits(60)
	fail := func(context.Context) (any, error) { return "Error: file not found", nil }
	for i := 0; i < 3; i++ {
		callThroughLimits(t, guard, "read_file", `{"path":"missing"}`, fail)
	}
	if !guard.ToolLoopStopped() {
		t.Fatal("the loop guard did not stop the repeated call")
	}
	if guard.BudgetExhausted() {
		t.Fatal("the loop guard marked the turn's budget as exhausted")
	}
}

// TestOutcomeNoticeOnlyOffersContinueWhenAppropriate checks which outcomes
// carry a note and the Continue button: an answerless, empty, budget-hit or
// announced turn does; a done, truncated, stopped, cost-capped or timed-out
// turn does not.
func TestOutcomeNoticeOnlyOffersContinueWhenAppropriate(t *testing.T) {
	for _, o := range []turnOutcome{outcomeDone, outcomeTruncated, outcomeStopped, outcomeCostCapped, outcomeTimedOut} {
		if note, answerless := outcomeNotice(o); note != "" || answerless {
			t.Fatalf("outcome %q = note %q, answerless %v; want no notice", o, note, answerless)
		}
	}
	for _, o := range []turnOutcome{outcomeNoFinalAnswer, outcomeEmpty, outcomeToolBudget, outcomeAnnounced} {
		note, answerless := outcomeNotice(o)
		if strings.TrimSpace(note) == "" || !answerless {
			t.Fatalf("outcome %q = note %q, answerless %v; want a notice and Continue", o, note, answerless)
		}
	}
	if note, _ := outcomeNotice(outcomeToolBudget); !strings.Contains(note, "tool call limit") {
		t.Fatalf("tool budget notice = %q, want it to name the tool call limit", note)
	}
	if note, _ := outcomeNotice(outcomeAnnounced); !strings.Contains(note, "did not take it") {
		t.Fatalf("announcement notice = %q, want it to say the step was not taken", note)
	}
}

// TestToolBudgetContinueOffersFreshTurn runs the real agent: with a budget
// of two calls the third call is refused, the model answers with progress,
// the turn is recorded as tool_budget and offers Continue; pressing it
// starts a new turn whose budget is fresh, so the next tool call runs.
func TestToolBudgetContinueOffersFreshTurn(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	call := func(id, path string) modelTurn {
		return modelTurn{call: &modelCall{id: id, name: "read_file", args: `{"path":"` + path + `"}`}}
	}
	fm, baseURL := newFakeModel(t,
		call("c1", "a.txt"), call("c2", "b.txt"), call("c3", "c.txt"), modelTurn{text: "progress so far"},
		call("c4", "d.txt"), modelTurn{text: "finished"})
	yes := true
	a, tt := appInProject(t, dir, baseURL, &yes, func(cfg *config) {
		cfg.Tools.MaxCallsPerTurn = 2
	})
	sendPrompt(t, tt, "read the files")
	waitTurnDone(t, tt, a, 2)
	if got := fm.requests(); got != 4 {
		t.Fatalf("model requests = %d, want 4 (two calls ran, the third was refused)", got)
	}
	if got := lastTurnEnd(t, a.cur.store.Dir()); got != string(outcomeToolBudget) {
		t.Fatalf("turn_end = %q, want %q", got, outcomeToolBudget)
	}
	turns := a.turns.Peek()
	if got := turns[1].outcome.Peek(); got != string(outcomeToolBudget) {
		t.Fatalf("reply outcome = %q, want %q", got, outcomeToolBudget)
	}
	if note := turns[1].note.Peek(); !strings.Contains(note, "tool call limit") {
		t.Fatalf("reply note = %q, want the tool call limit notice", note)
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "Continue"); !ok {
		t.Fatalf("a budget-hit reply offers no Continue button: %q", tt.Texts())
	}
	if err := tt.Click("Continue"); err != nil {
		t.Fatal(err)
	}
	waitTurnDone(t, tt, a, 4)
	if got := fm.requests(); got != 6 {
		t.Fatalf("model requests = %d, want 6 (Continue ran a fresh turn with a tool call)", got)
	}
	if got := lastTurnEnd(t, a.cur.store.Dir()); got != string(outcomeDone) {
		t.Fatalf("second turn_end = %q, want %q", got, outcomeDone)
	}
	turns = a.turns.Peek()
	if got := turns[3].outcome.Peek(); got != "" {
		t.Fatalf("second reply outcome = %q, want none", got)
	}
	users := userTextsOf(fm.bodyAt(4))
	if len(users) == 0 || !strings.Contains(users[len(users)-1], "continue the task from where you stopped") {
		t.Fatalf("Continue sent %q, want the carry-on prompt", users)
	}
	if res := fm.lastToolResults(); len(res) == 0 || strings.Contains(res[len(res)-1], "tool budget") {
		t.Fatalf("second turn tool results = %q, want the call to run under a fresh budget", res)
	}
	if meter := a.meterText(turns[3]); !strings.Contains(meter, "tools 1/2") {
		t.Fatalf("second turn meter = %q, want tools 1/2", meter)
	}
}

// TestToolBudgetNoContinueForDoneAndLoopGuard checks that a normal reply
// shows no Continue button, and that a repeated call blocked by the loop
// guard ends as no_final_answer (the existing answerless path) rather than
// claiming the tool budget ran out.
func TestToolBudgetNoContinueForDoneAndLoopGuard(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	_, baseURL := newFakeModel(t, modelTurn{text: "hello"})
	yes := true
	a, tt := appInProject(t, dir, baseURL, &yes, nil)
	sendPrompt(t, tt, "hi")
	waitTurnDone(t, tt, a, 2)
	if got := lastTurnEnd(t, a.cur.store.Dir()); got != string(outcomeDone) {
		t.Fatalf("turn_end = %q, want %q", got, outcomeDone)
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "Continue"); ok {
		t.Fatalf("a done reply offers Continue: %q", tt.Texts())
	}
	if turns := a.turns.Peek(); turns[1].outcome.Peek() != "" {
		t.Fatalf("a done reply has outcome %q, want none", turns[1].outcome.Peek())
	}

	isolateProfile(t)
	dir2 := t.TempDir()
	fail := func(id string) modelTurn {
		return modelTurn{call: &modelCall{id: id, name: "read_file", args: `{"path":"missing.txt"}`}}
	}
	fm2, baseURL2 := newFakeModel(t, fail("c1"), fail("c2"), fail("c3"), modelTurn{text: "gave up"})
	a2, tt2 := appInProject(t, dir2, baseURL2, &yes, nil)
	sendPrompt(t, tt2, "read missing.txt")
	waitTurnDone(t, tt2, a2, 2)
	if got := fm2.requests(); got != 3 {
		t.Fatalf("loop-guard requests = %d, want 3", got)
	}
	if got := lastTurnEnd(t, a2.cur.store.Dir()); got != string(outcomeNoFinalAnswer) {
		t.Fatalf("loop-guard turn_end = %q, want %q (not tool_budget)", got, outcomeNoFinalAnswer)
	}
	if turns := a2.turns.Peek(); turns[1].outcome.Peek() != string(outcomeNoFinalAnswer) {
		t.Fatalf("loop-guard reply outcome = %q, want %q", turns[1].outcome.Peek(), outcomeNoFinalAnswer)
	}
}

// TestToolBudgetMeterShowsUsedOfLimit checks the activity meter: it names
// the tool calls used of the turn's effective budget, and with the unlimited
// tier it shows the used count alone.
func TestToolBudgetMeterShowsUsedOfLimit(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	call := modelTurn{
		call:  &modelCall{id: "c1", name: "read_file", args: `{"path":"a.txt"}`},
		usage: &modelUsage{prompt: 1000, completion: 100},
	}
	fm, baseURL := newFakeModel(t, call, modelTurn{text: "done", usage: &modelUsage{prompt: 1200, completion: 50}})
	yes := true
	a, tt := appInProject(t, dir, baseURL, &yes, func(cfg *config) {
		cfg.Tools.MaxCallsPerTurn = 10
	})
	sendPrompt(t, tt, "read a.txt")
	waitTurnDone(t, tt, a, 2)
	if fm.requests() != 2 {
		t.Fatalf("requests = %d, want 2", fm.requests())
	}
	turns := a.turns.Peek()
	meter := a.meterText(turns[1])
	if !strings.Contains(meter, "tools 1/10") {
		t.Fatalf("meter = %q, want tools 1/10", meter)
	}

	isolateProfile(t)
	dir2 := t.TempDir()
	fm2, baseURL2 := newFakeModel(t,
		modelTurn{call: &modelCall{id: "c1", name: "read_file", args: `{"path":"a.txt"}`}, usage: &modelUsage{prompt: 1000, completion: 100}},
		modelTurn{text: "done", usage: &modelUsage{prompt: 1200, completion: 50}})
	a2, tt2 := appInProject(t, dir2, baseURL2, &yes, func(cfg *config) {
		cfg.Tools.MaxCallsPerTurn = toolCallsUnlimited
	})
	sendPrompt(t, tt2, "read a.txt")
	waitTurnDone(t, tt2, a2, 2)
	if fm2.requests() != 2 {
		t.Fatalf("unlimited requests = %d, want 2", fm2.requests())
	}
	turns2 := a2.turns.Peek()
	meter2 := a2.meterText(turns2[1])
	if !strings.Contains(meter2, "tools 1") || strings.Contains(meter2, "tools 1/") {
		t.Fatalf("unlimited meter = %q, want the used count alone", meter2)
	}
}

// TestToolBudgetSettingsTierSaved checks the Tools card's budget drop-down:
// it offers 30, 60, 120 and Unlimited, saves the chosen tier to config.json
// (the default clears the field, Unlimited writes -1), and opens again on
// the saved value.
func TestToolBudgetSettingsTierSaved(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "m", Theme: "dark"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	a.openSettingsOn(settingsModelTab)
	tt.Frame()
	opts := a.toolCallOptions()
	wantKeys := []string{"30", "60", "120", "-1"}
	if len(opts) != len(wantKeys) {
		t.Fatalf("budget options = %+v, want keys %v", opts, wantKeys)
	}
	for i, k := range wantKeys {
		if opts[i].key != k {
			t.Fatalf("option %d = %+v, want key %q", i, opts[i], k)
		}
	}
	if opts[3].label != "Unlimited" {
		t.Fatalf("unlimited option label = %q, want Unlimited", opts[3].label)
	}
	if got := a.fToolCalls.Peek(); got != "60" {
		t.Fatalf("default selection = %q, want 60", got)
	}

	a.fToolCalls.Set("120")
	tt.Frame()
	if err := tt.Click("Save"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.cfg.Tools.MaxCallsPerTurn != 120 {
		t.Fatalf("saved MaxCallsPerTurn = %d, want 120", a.cfg.Tools.MaxCallsPerTurn)
	}
	if got := loadConfig().Tools.MaxCallsPerTurn; got != 120 {
		t.Fatalf("config.json MaxCallsPerTurn = %d, want 120", got)
	}
	a.openSettingsOn(settingsModelTab)
	tt.Frame()
	if got := a.fToolCalls.Peek(); got != "120" {
		t.Fatalf("reopened selection = %q, want 120", got)
	}

	a.fToolCalls.Set("-1")
	tt.Frame()
	if err := tt.Click("Save"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := loadConfig().Tools.MaxCallsPerTurn; got != toolCallsUnlimited {
		t.Fatalf("config.json MaxCallsPerTurn = %d, want %d", got, toolCallsUnlimited)
	}
	if got := a.cfgCopy().Tools.maxCalls(); got != toolCallsUnlimited {
		t.Fatalf("unlimited tier maxCalls = %d, want %d", got, toolCallsUnlimited)
	}

	a.openSettingsOn(settingsModelTab)
	tt.Frame()
	a.fToolCalls.Set("60")
	tt.Frame()
	if err := tt.Click("Save"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := loadConfig().Tools.MaxCallsPerTurn; got != 0 {
		t.Fatalf("config.json MaxCallsPerTurn = %d after choosing the default, want 0", got)
	}
	if got := loadConfig().Tools.maxCalls(); got != DefaultToolCallsPerTurn {
		t.Fatalf("default tier maxCalls = %d, want %d", got, DefaultToolCallsPerTurn)
	}
}

// TestFanoutBranchBudgetTwenty checks a research branch gets twenty tool
// calls, so a branch can read more before it has to report.
func TestFanoutBranchBudgetTwenty(t *testing.T) {
	if fanoutBranchCalls != 20 {
		t.Fatalf("fanoutBranchCalls = %d, want 20", fanoutBranchCalls)
	}
}
