package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// statsDelta is the work the window did between two reads of the tester's
// counters.
type statsDelta struct{ bindings, measured, arranged, shaped, painted, reused int }

// since subtracts the earlier read from the later one.
func since(prev, cur ui.Stats) statsDelta {
	return statsDelta{
		bindings: cur.Bindings - prev.Bindings,
		measured: cur.Measured - prev.Measured,
		arranged: cur.Arranged - prev.Arranged,
		shaped:   cur.Shaped - prev.Shaped,
		painted:  cur.Painted - prev.Painted,
		reused:   cur.Reused - prev.Reused,
	}
}

// motionFrameBudget is the most nodes a frame of a running transition may
// paint here. Painted counts the path from the root to the animated element
// (its ancestors along with the element's own subtree), which is a fixed
// small number; a transition that reached the reply, the list or the
// composer would paint tens to hundreds of nodes. The exact counts today
// are 21 for a pressed reply button and 20 for the streaming cursor.
const motionFrameBudget = 32

// TestPressFeedbackRepaintsOnlyTheButton locks the motion red line on the
// press feedback: the scale transition runs on the pressed button alone, so
// while it runs no binding runs, nothing is measured, arranged or shaped
// anew, and the frame paints only the button's path in the tree.
func TestPressFeedbackRepaintsOnlyTheButton(t *testing.T) {
	isolateProfile(t)
	_, baseURL := newFakeModel(t, modelTurn{text: "The answer is 42."})
	a := newTestApp(t, config{BaseURL: baseURL, APIKey: "test", Model: "m", Theme: "light", Approval: "auto"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()
	sendPrompt(t, tt, "answer me")
	waitTurnDone(t, tt, a, 2)
	tt.Advance(3 * time.Second)
	if tt.Animating() {
		t.Fatal("the window is still animating before the press; the budget cannot be read")
	}
	r, ok := tt.Find("Copy reply")
	if !ok {
		t.Fatalf("the reply footer has no copy button: %q", tt.Texts())
	}
	p := r.Center()
	tt.PressButton(p, 1, 1)
	if !tt.Animating() {
		t.Fatal("pressing the button started no transition")
	}
	base := tt.Stats()
	for i := 0; i < 3; i++ {
		tt.Frame()
		cur := tt.Stats()
		d := since(base, cur)
		if d.bindings != 0 || d.measured != 0 || d.arranged != 0 || d.shaped != 0 {
			t.Fatalf("press frame %d ran %d bindings, measured %d, arranged %d, shaped %d; want 0",
				i+1, d.bindings, d.measured, d.arranged, d.shaped)
		}
		if d.painted <= 0 || d.painted > motionFrameBudget {
			t.Fatalf("press frame %d painted %d nodes, want 1 to %d (the button and the path to it)",
				i+1, d.painted, motionFrameBudget)
		}
		if d.reused == 0 {
			t.Fatalf("press frame %d reused no subtree; the rest of the window was painted", i+1)
		}
		base = cur
	}
	tt.ReleaseButton(p, 1)
	// Let the copy feedback (check mark, toast, timer) finish, then an idle
	// frame must do no work at all.
	tt.Advance(4 * time.Second)
	if tt.Animating() {
		t.Fatal("the window never settled after the click")
	}
	base = tt.Stats()
	tt.Frame()
	if d := since(base, tt.Stats()); d.bindings != 0 || d.painted != 0 {
		t.Fatalf("an idle frame ran %d bindings and painted %d nodes, want 0", d.bindings, d.painted)
	}
}

// TestStreamCursorRepaintsOnlyItself locks the same red line on the
// streaming cursor: it breathes on a paint-time value of its own element, so
// each frame repaints the bar and the path to it, runs no binding, reshapes
// no text and leaves the Markdown above it to the reused subtrees.
func TestStreamCursorRepaintsOnlyItself(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "light", Language: "zh"})
	seedGoldenConversation(a)
	turns := a.turns.Peek()
	reply := turns[len(turns)-1]
	reply.done.Set(false)
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()
	// Let the reply's reveal settle; the cursor keeps breathing.
	tt.Advance(3 * time.Second)
	if !tt.Animating() {
		t.Fatal("the streaming cursor is not animating")
	}
	base := tt.Stats()
	for i := 0; i < 5; i++ {
		tt.Frame()
		cur := tt.Stats()
		d := since(base, cur)
		if d.bindings != 0 || d.measured != 0 || d.arranged != 0 || d.shaped != 0 {
			t.Fatalf("cursor frame %d ran %d bindings, measured %d, arranged %d, shaped %d; want 0",
				i+1, d.bindings, d.measured, d.arranged, d.shaped)
		}
		if d.painted <= 0 || d.painted > motionFrameBudget {
			t.Fatalf("cursor frame %d painted %d nodes, want 1 to %d (the bar and the path to it)",
				i+1, d.painted, motionFrameBudget)
		}
		if d.reused == 0 {
			t.Fatalf("cursor frame %d reused no subtree; the reply was painted with it", i+1)
		}
		base = cur
	}
	// A finished reply shows no cursor and goes idle.
	reply.done.Set(true)
	tt.Frame()
	tt.Advance(2 * time.Second)
	if tt.Animating() {
		t.Fatal("the window still animates after the reply finished")
	}
}
