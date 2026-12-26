// The "Worked for" line and the per-turn token use under a reply.
package app

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"yy/internal/transcript"
)

// TestWorkedForMeasuresTheRunNotNow checks a finished turn's line measures
// from its start to its own end: it stops when the run does, never growing
// with the clock while a later turn runs. A turn rebuilt from the transcript
// uses the elapsed time kept with its usage, and shows its steps alone when
// there is none.
func TestWorkedForMeasuresTheRunNotNow(t *testing.T) {
	now := time.Now()
	mk := func(done bool, began time.Time, finished time.Time, steps int, usage transcript.TurnUsage) *turn {
		turn := &turn{
			began:      began,
			done:       ui.NewSignal(done),
			steps:      ui.NewSignalFunc[[]*step](nil, nil),
			finishedAt: finished,
			usage:      usage,
		}
		if steps > 0 {
			ss := make([]*step, steps)
			for i := range ss {
				ss[i] = &step{id: i + 1}
			}
			turn.steps.Set(ss)
		}
		return turn
	}
	began := now.Add(-5286 * time.Second)
	finished := began.Add(15 * time.Second)
	live := mk(true, began, finished, 10, transcript.TurnUsage{})
	for _, at := range []time.Time{now, now.Add(time.Hour)} {
		if got, want := workedFor(live, at), "Completed in 15s · 10 steps"; got != want {
			t.Errorf("finished turn at %v = %q, want %q", at.Sub(now), got, want)
		}
	}
	loaded := mk(true, began, time.Time{}, 10, transcript.TurnUsage{ElapsedMS: 42000})
	if got, want := workedFor(loaded, now), "Completed in 42s · 10 steps"; got != want {
		t.Errorf("loaded turn = %q, want %q", got, want)
	}
	untimed := mk(true, began, time.Time{}, 10, transcript.TurnUsage{})
	if got, want := workedFor(untimed, now), "10 steps"; got != want {
		t.Errorf("untimed loaded turn = %q, want %q", got, want)
	}
	running := mk(false, now.Add(-5*time.Second), time.Time{}, 2, transcript.TurnUsage{})
	if got, want := workedFor(running, now), "Worked for 5s · 2 steps"; got != want {
		t.Errorf("running turn = %q, want %q", got, want)
	}
	if got := workedFor(mk(true, began, finished, 0, transcript.TurnUsage{}), now); got != "Completed in 15s" {
		t.Errorf("finished turn without steps = %q, want its time", got)
	}
	if got := workedFor(mk(true, began, time.Time{}, 0, transcript.TurnUsage{}), now); got != "" {
		t.Errorf("untimed turn without steps = %q, want empty", got)
	}
}

// TestWorkedForTitleMatchesThinkingHeight checks the "Worked for" fold's
// title row is as tall as the reasoning fold's title row above it.
func TestWorkedForTitleMatchesThinkingHeight(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "light"})
	seedConversation(a, false)
	reply := shortReply(a)
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()

	worked := workedFor(reply, a.now.Get())
	heights := map[string]float32{}
	for _, ai := range tt.AccessAll() {
		if ai.Name == "Thinking" || ai.Name == worked {
			heights[ai.Name] = ai.Bounds.H
		}
	}
	thinkH, ok := heights["Thinking"]
	if !ok || thinkH == 0 {
		t.Fatalf("no Thinking title row: %v", heights)
	}
	workedH, ok := heights[worked]
	if !ok || workedH == 0 {
		t.Fatalf("no %q title row: %v", worked, heights)
	}
	if workedH != thinkH {
		t.Fatalf("worked title height = %.1f, thinking = %.1f; want the same", workedH, thinkH)
	}
}

// TestReplyShowsTurnTokens checks a finished reply shows what its turn spent
// at the right end of its action row, and that the same record comes back
// when the chat is rebuilt from its transcript.
func TestReplyShowsTurnTokens(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	_, baseURL := newFakeModel(t, modelTurn{
		text:  "done",
		usage: &modelUsage{prompt: 120, completion: 30, cached: 20},
	})
	yes := true
	a, tt := appInProject(t, dir, baseURL, &yes, func(cfg *config) { cfg.Language = "zh" })
	if err := tt.Focus("继续提问"); err != nil {
		t.Fatal(err)
	}
	tt.Type("hello")
	if err := tt.Click("发送"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	waitTurnDone(t, tt, a, 2)

	reply := a.turns.Peek()[1]
	if reply.usage.Input != 120 || reply.usage.Output != 30 || reply.usage.Cached != 20 {
		t.Fatalf("turn usage = %+v, want in 120 / out 30 / cached 20", reply.usage)
	}
	if reply.usage.ElapsedMS <= 0 {
		t.Fatalf("turn usage elapsed = %d ms, want > 0", reply.usage.ElapsedMS)
	}
	if !tt.HasText("已消耗：150") {
		t.Fatalf("reply does not show its turn's tokens: %q", tt.Texts())
	}
	used, ok := tt.Find("已消耗：150")
	if !ok {
		t.Fatal("no usage text rect")
	}
	more, ok := tt.Find("更多回复操作")
	if !ok {
		t.Fatal("no more-actions button rect")
	}
	if used.X <= more.X+more.W {
		t.Fatalf("usage at x=%.1f is not right of the action buttons (more ends at %.1f)", used.X, more.X+more.W)
	}
	detail := turnUsageDetail(transcript.TurnUsage{Input: 120, Output: 30, Cached: 20, CostMicros: 1140, CostKnown: true})
	for _, want := range []string{"输入 120", "缓存 20", "输出 30", "$0.0011"} {
		if !strings.Contains(detail, want) {
			t.Errorf("usage detail = %q, want %q", detail, want)
		}
	}

	saved := a.cur.store.TurnUsage(1)
	if saved.Input != 120 || saved.Output != 30 || saved.Cached != 20 || saved.ElapsedMS <= 0 {
		t.Fatalf("saved turn usage = %+v, want the turn's use", saved)
	}
	rebuilt := a.turnsFromStore(a.cur, a.cur.store)
	var loaded *turn
	for _, x := range rebuilt {
		if !x.mine {
			loaded = x
		}
	}
	if loaded == nil {
		t.Fatal("the rebuilt transcript has no reply turn")
	}
	if loaded.usage.Tokens() != 150 {
		t.Fatalf("rebuilt reply usage = %+v, want 150 tokens", loaded.usage)
	}
	if got := workedFor(loaded, time.Now()); !strings.HasPrefix(got, "已完成 ") {
		t.Fatalf("rebuilt reply worked line = %q, want its kept elapsed time", got)
	}
}

// TestSpanFormatting checks the worked-for time reads like a stopwatch:
// seconds under a minute, minutes and seconds under an hour, hours above.
func TestSpanFormatting(t *testing.T) {
	cases := []struct {
		d    time.Duration
		want string
	}{
		{-time.Second, "1s"},
		{0, "1s"},
		{15 * time.Second, "15s"},
		{59 * time.Second, "59s"},
		{time.Minute, "1m"},
		{24*time.Minute + 2*time.Second, "24m2s"},
		{time.Hour, "1h"},
		{time.Hour + 2*time.Minute, "1h2m"},
		{5286 * time.Second, "1h28m6s"},
	}
	for _, c := range cases {
		if got := formatSpan(c.d); got != c.want {
			t.Errorf("formatSpan(%v) = %q, want %q", c.d, got, c.want)
		}
	}
}

// TestAskOnlyTurnHasNoEmptyStepFold checks a finished turn whose only step is
// ask_user shows its time alone: the question and answer stay in the chat
// already, so a fold toggle over them would open onto nothing, and the step
// count would count a step that never folded.
func TestAskOnlyTurnHasNoEmptyStepFold(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "light"})
	now := time.Now()
	began := now.Add(-4 * time.Second)
	a.ids = 2
	user := &turn{id: 1, conv: a.cur.id, mine: true, text: ui.NewSignal("hi"), done: ui.NewSignal(true),
		err: ui.NewSignal(""), steps: ui.NewSignalFunc[[]*step](nil, nil), began: began}
	reply := &turn{id: 2, conv: a.cur.id, mine: false, text: ui.NewSignal(""), done: ui.NewSignal(true),
		err: ui.NewSignal(""), steps: ui.NewSignalFunc[[]*step](nil, nil), began: began.Add(time.Second), finishedAt: now}
	ask := &step{
		id: 10, tool: "ask_user", lead: "Asked ", strong: "what to eat",
		started: began.Add(time.Second), doneAt: began.Add(2 * time.Second),
		done: ui.NewSignal(true), note: ui.NewSignal("You chose: anything"),
	}
	reply.steps.Set([]*step{ask})
	reply.text.Set("好的")
	a.turns.Set([]*turn{user, reply})
	a.busy.Set(false)
	a.now.Set(now)

	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()
	if !tt.HasText("Asked what to eat") || !tt.HasText("You chose: anything") {
		t.Fatalf("ask row missing: %q", tt.Texts())
	}
	if label := workedFor(reply, now); label != "Completed in 3s" {
		t.Fatalf("workedFor = %q, want the time alone", label)
	}
	if !tt.HasText("Completed in 3s") {
		t.Fatalf("finished line missing: %q", tt.Texts())
	}
	for _, bad := range []string{"1 step", "1 步", "Completed in 3s · 1"} {
		if tt.HasText(bad) {
			t.Fatalf("ask-only turn shows a step fold label %q: %q", bad, tt.Texts())
		}
	}
}

// foldedNoteTurn builds a conversation whose reply has one ordinary step
// carrying a note, such as an approval receipt, and one ask_user step.
func foldedNoteTurn(t *testing.T, running bool) (*app, *turn) {
	t.Helper()
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "light"})
	now := time.Now()
	began := now.Add(-5 * time.Second)
	a.ids = 2
	user := &turn{id: 1, conv: a.cur.id, mine: true, text: ui.NewSignal("go ahead"), done: ui.NewSignal(true),
		err: ui.NewSignal(""), steps: ui.NewSignalFunc[[]*step](nil, nil), began: began}
	reply := &turn{id: 2, conv: a.cur.id, mine: false, text: ui.NewSignal("all done"), done: ui.NewSignal(!running),
		err: ui.NewSignal(""), steps: ui.NewSignalFunc[[]*step](nil, nil), began: began.Add(time.Second)}
	if !running {
		reply.finishedAt = now
	}
	ran := &step{
		id: 10, tool: "bash", lead: "Ran ", strong: "rm -rf build",
		started: began.Add(time.Second), doneAt: began.Add(2 * time.Second),
		done: ui.NewSignal(true), note: ui.NewSignal("✓ Approved · only this once"),
	}
	ask := &step{
		id: 11, tool: "ask_user", lead: "Asked ", strong: "what to eat",
		started: began.Add(2 * time.Second), doneAt: began.Add(3 * time.Second),
		done: ui.NewSignal(true), note: ui.NewSignal("You chose: anything"),
	}
	reply.steps.Set([]*step{ran, ask})
	a.turns.Set([]*turn{user, reply})
	a.busy.Set(running)
	a.now.Set(now)
	return a, reply
}

// TestRunningFoldHidesStepNotes checks the fold of a running turn hides the
// step and the line under it, such as an approval receipt, together: a note
// belongs to its step and does not keep the step showing while the fold is
// closed. The ask_user step and its answer stay in the chat, and opening the
// fold shows the step and its note again.
func TestRunningFoldHidesStepNotes(t *testing.T) {
	a, _ := foldedNoteTurn(t, true)
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()
	if tt.HasText("Ran rm -rf build") || tt.HasText("✓ Approved · only this once") {
		t.Fatalf("a folded step or its note shows while the fold is closed: %q", tt.Texts())
	}
	if !tt.HasText("Asked what to eat") || !tt.HasText("You chose: anything") {
		t.Fatalf("the ask_user step folded away: %q", tt.Texts())
	}
	if err := tt.Click("Looking into it"); err != nil {
		t.Fatalf("open the steps: %v", err)
	}
	tt.Frame()
	if !tt.HasText("Ran rm -rf build") || !tt.HasText("✓ Approved · only this once") {
		t.Fatalf("the opened step or its note is missing: %q", tt.Texts())
	}
	if err := tt.Click("Looking into it"); err != nil {
		t.Fatalf("close the steps: %v", err)
	}
	tt.Frame()
	if tt.HasText("Ran rm -rf build") || tt.HasText("✓ Approved · only this once") {
		t.Fatalf("the step or its note still shows after closing: %q", tt.Texts())
	}
}

// TestFinishedFoldHidesStepNotes checks the same rule over a finished turn:
// the summary line folds the step and its note away, and opens them again.
func TestFinishedFoldHidesStepNotes(t *testing.T) {
	a, reply := foldedNoteTurn(t, false)
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()
	if tt.HasText("Ran rm -rf build") || tt.HasText("✓ Approved · only this once") {
		t.Fatalf("a folded step or its note shows while the fold is closed: %q", tt.Texts())
	}
	if !tt.HasText("Asked what to eat") || !tt.HasText("You chose: anything") {
		t.Fatalf("the ask_user step folded away: %q", tt.Texts())
	}
	if err := tt.Click(workedFor(reply, a.now.Get())); err != nil {
		t.Fatalf("open the steps: %v", err)
	}
	tt.Frame()
	if !tt.HasText("Ran rm -rf build") || !tt.HasText("✓ Approved · only this once") {
		t.Fatalf("the opened step or its note is missing: %q", tt.Texts())
	}
	if err := tt.Click(workedFor(reply, a.now.Get())); err != nil {
		t.Fatalf("close the steps: %v", err)
	}
	tt.Frame()
	if tt.HasText("Ran rm -rf build") || tt.HasText("✓ Approved · only this once") {
		t.Fatalf("the step or its note still shows after closing: %q", tt.Texts())
	}
}

// TestWorkedForCountsOnlyFoldableSteps checks the step count beside the time
// is how many steps the fold hides: ask_user steps, which stay in the chat,
// are left out.
func TestWorkedForCountsOnlyFoldableSteps(t *testing.T) {
	now := time.Now()
	began := now.Add(-9 * time.Second)
	done := func() *ui.Signal[bool] { return ui.NewSignal(true) }
	reply := &turn{
		began:      began,
		finishedAt: now,
		done:       ui.NewSignal(true),
		steps:      ui.NewSignalFunc[[]*step](nil, nil),
	}
	reply.steps.Set([]*step{
		{id: 1, tool: "ask_user", done: done(), note: ui.NewSignal("You chose: a")},
		{id: 2, done: done()},
		{id: 3, done: done()},
	})
	if got, want := workedFor(reply, now), "Completed in 9s · 2 steps"; got != want {
		t.Fatalf("workedFor = %q, want %q", got, want)
	}
}
