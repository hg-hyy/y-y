// The run trajectory: the model row split at the first token, every step
// placed on the waterfall, a run in flight never given an invented end,
// and the dialog that shows it.
package app

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// trajStep makes a step for a trajectory test.
func trajStep(id int, lead, strong string, start, end time.Time, done bool) *step {
	st := &step{id: id, lead: lead, strong: strong, started: start, done: ui.NewSignal(done),
		note: ui.NewSignal(""), open: ui.NewSignal(false), detail: ui.NewSignal(stepDetail{})}
	if done {
		st.doneAt = end
	}
	return st
}

// trajTurn makes a turn for a trajectory test with the given clock fields.
func trajTurn(began, first, finished time.Time, running bool, steps ...*step) *turn {
	t := &turn{
		id:         2,
		text:       ui.NewSignal(""),
		done:       ui.NewSignal(!running),
		err:        ui.NewSignal(""),
		steps:      ui.NewSignalFunc[[]*step](nil, nil),
		began:      began,
		firstText:  first,
		finishedAt: finished,
	}
	t.steps.Set(steps)
	return t
}

// TestBuildTrajectoryModelRow checks a finished run's model row splits its
// time at the first text into TTFT and decoding, spans the whole run, and
// keeps its end once done.
func TestBuildTrajectoryModelRow(t *testing.T) {
	began := time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC)
	first := began.Add(2 * time.Second)
	fin := began.Add(10 * time.Second)
	steps := []*step{
		trajStep(1, "Read ", "a.go", began.Add(2*time.Second), began.Add(6*time.Second), true),
		trajStep(2, "Ran ", "go test", began.Add(6*time.Second), began.Add(9*time.Second), true),
	}
	trj := buildTrajectory(trajTurn(began, first, fin, false, steps...), fin.Add(time.Minute))
	if trj.running {
		t.Fatal("a finished turn reads as running")
	}
	if trj.span != 10*time.Second {
		t.Fatalf("span = %v, want 10s", trj.span)
	}
	if len(trj.rows) != 3 {
		t.Fatalf("rows = %d, want the model row and 2 steps", len(trj.rows))
	}
	model := trj.rows[0]
	if !model.model || !model.done || model.running {
		t.Fatalf("model row state = %+v, want a finished model row", model)
	}
	if model.duration != 10*time.Second {
		t.Fatalf("model duration = %v, want 10s", model.duration)
	}
	if !strings.Contains(model.detail, "TTFT 2s") || !strings.Contains(model.detail, "decode 8s") {
		t.Fatalf("model detail = %q, want TTFT 2s and decode 8s", model.detail)
	}
	if !model.ended.Equal(fin) {
		t.Fatalf("model ended = %v, want %v", model.ended, fin)
	}
	if model.offsetFrac != 0 || model.widthFrac != 1 {
		t.Fatalf("model bar = %.2f..%.2f, want the whole span", model.offsetFrac, model.widthFrac)
	}
	firstStep := trj.rows[1]
	if firstStep.label != "Read a.go" || firstStep.detail != "4s" {
		t.Fatalf("step row = %q %q, want Read a.go 4s", firstStep.label, firstStep.detail)
	}
	if firstStep.offsetFrac < 0.19 || firstStep.offsetFrac > 0.21 || firstStep.widthFrac < 0.39 || firstStep.widthFrac > 0.41 {
		t.Fatalf("step bar = %.2f..%.2f, want 0.2..0.4 of the span", firstStep.offsetFrac, firstStep.widthFrac)
	}
}

// TestBuildTrajectoryRunningInventNoEnd checks a run in flight shows how
// long it and its steps have been going, with no end or decode time.
func TestBuildTrajectoryRunningInventNoEnd(t *testing.T) {
	began := time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC)
	first := began.Add(2 * time.Second)
	now := began.Add(5 * time.Second)
	steps := []*step{
		trajStep(1, "Read ", "a.go", began.Add(2*time.Second), time.Time{}, true),
		trajStep(2, "Ran ", "go test", began.Add(4*time.Second), time.Time{}, false),
	}
	trj := buildTrajectory(trajTurn(began, first, time.Time{}, true, steps...), now)
	if !trj.running {
		t.Fatal("a turn in flight reads as finished")
	}
	model := trj.rows[0]
	if !model.model || !model.running || model.done {
		t.Fatalf("model row state = %+v, want running", model)
	}
	if !model.ended.IsZero() {
		t.Fatalf("a running model row got an end at %v", model.ended)
	}
	if model.duration != 5*time.Second {
		t.Fatalf("model duration = %v, want 5s so far", model.duration)
	}
	if !strings.Contains(model.detail, "TTFT 2s") || !strings.Contains(model.detail, "decoding 3s") {
		t.Fatalf("model detail = %q, want TTFT 2s and decoding 3s", model.detail)
	}
	if strings.Contains(model.detail, "decode ") {
		t.Fatalf("a running model row names a finished decode: %q", model.detail)
	}
	step := trj.rows[2]
	if !step.running || step.done || !step.ended.IsZero() {
		t.Fatalf("running step state = %+v, want running with no end", step)
	}
	if !strings.HasPrefix(step.detail, tr("running · ", "进行中 · ")) {
		t.Fatalf("running step detail = %q, want it marked running", step.detail)
	}
}

// TestBuildTrajectoryWaitingForFirstToken checks a running turn with no
// text yet still has its model row, waiting, with the time so far.
func TestBuildTrajectoryWaitingForFirstToken(t *testing.T) {
	began := time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC)
	now := began.Add(3 * time.Second)
	trj := buildTrajectory(trajTurn(began, time.Time{}, time.Time{}, true), now)
	if len(trj.rows) != 1 {
		t.Fatalf("rows = %d, want the waiting model row", len(trj.rows))
	}
	row := trj.rows[0]
	if !row.model || !row.running || !row.ended.IsZero() || row.duration != 3*time.Second {
		t.Fatalf("waiting model row = %+v, want running for 3s with no end", row)
	}
	if !strings.Contains(row.detail, "3s") {
		t.Fatalf("waiting detail = %q, want the time so far", row.detail)
	}
}

// TestBuildTrajectoryRebuiltTurnHasNoModelRow checks a turn rebuilt from
// the transcript, which has no timing, gets only its steps and never a
// made-up model row.
func TestBuildTrajectoryRebuiltTurnHasNoModelRow(t *testing.T) {
	began := time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC)
	steps := []*step{
		trajStep(1, "Read ", "a.go", began, began.Add(time.Second), true),
	}
	trj := buildTrajectory(trajTurn(began, time.Time{}, time.Time{}, false, steps...), began.Add(time.Minute))
	if len(trj.rows) != 1 || trj.rows[0].model {
		t.Fatalf("rows = %+v, want only the step row", trj.rows)
	}
	if !strings.HasPrefix(trj.rows[0].detail, "+0 -0") && strings.Contains(trj.rows[0].detail, "TTFT") {
		t.Fatalf("rebuilt step row = %q, got model timing", trj.rows[0].detail)
	}
}

// TestTrajSpan checks the waterfall places a step inside the run and keeps
// a zero-length step visible.
func TestTrajSpan(t *testing.T) {
	began := time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC)
	span := 10 * time.Second
	off, w := trajSpan(began.Add(5*time.Second), began.Add(5*time.Second), began, span)
	if off < 0.49 || off > 0.51 || w < 0.02 {
		t.Fatalf("zero-length step at the middle = %.2f..%.2f, want a minimum width at 0.5", off, w)
	}
	off, w = trajSpan(began.Add(9*time.Second), began.Add(12*time.Second), began, span)
	if off+w > 1.001 {
		t.Fatalf("a step past the end = %.2f..%.2f, want it clamped to the run", off, w)
	}
	off, w = trajSpan(began.Add(2*time.Second), began.Add(4*time.Second), began, 0)
	if off != 0 || w != 1 {
		t.Fatalf("a zero span = %.2f..%.2f, want the whole bar", off, w)
	}
}

// TestTrajectoryDialogOpensAndCloses checks the trajectory dialog shows a
// turn's model row and steps and closes from its button.
func TestTrajectoryDialogOpensAndCloses(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "light"})
	seedConversation(a, false)
	reply := a.turns.Peek()[1]
	reply.firstText = reply.began.Add(2 * time.Second)
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()

	a.openTrajectory(reply)
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	if !a.trajOpen.Peek() {
		t.Fatal("openTrajectory did not open the dialog")
	}
	for _, want := range []string{"Run trajectory", "Model", "TTFT 2s", "Read 3 dashboards", "Writing a short summary"} {
		if !tt.HasText(want) {
			t.Fatalf("the trajectory dialog lacks %q: %q", want, tt.Texts())
		}
	}
	// The sheet rises from the bottom over the chat column: the same left
	// edge and width as the replies, so the title and the close button sit
	// on the column's own gutters.
	left, width := a.sheetBox()
	if width != 820 {
		t.Fatalf("sheet width = %.1f, want 820 (the chat column at 1120)", width)
	}
	title, ok := tt.Find("Run trajectory")
	if !ok {
		t.Fatal("no trajectory title")
	}
	if want := left + 19; title.X != want {
		t.Fatalf("trajectory title X = %.1f, want %.1f (the sheet's border and padding)", title.X, want)
	}
	closeBtn, ok := tt.Find("Close trajectory")
	if !ok {
		t.Fatal("no close button")
	}
	if want := left + width - 19; closeBtn.X+closeBtn.W != want {
		t.Fatalf("close button right edge = %.1f, want %.1f (the sheet's right padding)", closeBtn.X+closeBtn.W, want)
	}
	if closeBtn.Y+closeBtn.H > 760-16 {
		t.Fatalf("close button bottom = %.1f, want the sheet above the window's bottom edge", closeBtn.Y+closeBtn.H)
	}
	if err := tt.Click("Close trajectory"); err != nil {
		t.Fatalf("close the trajectory dialog: %v", err)
	}
	tt.Frame()
	if a.trajOpen.Peek() {
		t.Fatal("Close trajectory left the dialog open")
	}
}
