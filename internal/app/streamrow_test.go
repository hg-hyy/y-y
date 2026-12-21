// The shared process-row geometry of a reply: the mark column, the text
// column, the press highlight that bleeds past the column, and the two
// expand interactions (step details and the reasoning fold) that must not
// lay the reply out again while they animate.
package app

import (
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// TestStreamRowGeometry checks the shared process-row geometry: a 24 DIP
// mark column, an 8 DIP gap, the body on the text column, a row at least
// 32 DIPs tall, and a press highlight that bleeds 8 DIPs past the text
// column on both sides without moving the columns.
func TestStreamRowGeometry(t *testing.T) {
	view := func() {
		ui.Column().Style(s.Width(s.Fill), s.Padding(20)).Children(func() {
			streamRow(func() {
				ui.Box().Style(s.Width(14), s.Height(14), s.Background(fgAccent))
			}, func() {
				ui.Text("Row body").Style(s.FontSize(13), s.TextColor(fgText))
			}, "Row action", nil, func() {})
		})
	}
	tt := ui.NewTester(view, 400, 160)
	defer tt.Close()
	tt.Frame()

	body, ok := tt.Find("Row body")
	if !ok {
		t.Fatal("the row body did not show")
	}
	if want := float32(20 + streamMarkCol + streamRowGap); body.X != want {
		t.Fatalf("row body X = %.1f, want %.1f (padding + mark column + gap)", body.X, want)
	}
	btn, ok := tt.Find("Row action")
	if !ok {
		t.Fatal("the row's press target did not show")
	}
	if want := float32(20 - streamRowBleed); btn.X != want {
		t.Fatalf("press highlight X = %.1f, want %.1f (8 DIPs past the column)", btn.X, want)
	}
	if want := float32(400 - 2*20 + 2*streamRowBleed); btn.W < want-0.5 || btn.W > want+0.5 {
		t.Fatalf("press highlight width = %.1f, want %.1f (the column plus 8 DIPs each side)", btn.W, want)
	}
	if btn.H < streamRowHeight-0.5 {
		t.Fatalf("row height = %.1f, want at least %.1f", btn.H, streamRowHeight)
	}
}

// TestStatusAndStepRowsShareTextColumn checks the running heading and the
// step rows below it start their text on the same column, since both come
// through streamRow.
func TestStatusAndStepRowsShareTextColumn(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "light"})
	seedConversation(a, true)
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()

	head, ok := tt.Find("Looking into it")
	if !ok {
		t.Fatalf("no running heading: %q", tt.Texts())
	}
	// Find returns the step's press target (the button labeled with the
	// step's text), whose box bleeds streamRowBleed left of the row and pads
	// the same amount back inside; the heading's text sits on the text
	// column of its row. Both texts must start on the same column.
	step, ok := tt.Find("Read 3 dashboards and 12 release notes")
	if !ok {
		t.Fatalf("no step row: %q", tt.Texts())
	}
	if got := step.X + streamRowBleed + streamMarkCol + streamRowGap; got != head.X {
		t.Fatalf("step text X = %.1f, heading text X = %.1f; want the same text column", got, head.X)
	}
}

// expandFrameBudget is the most nodes an expansion frame may paint: the
// opened block and the path to it, not the reply around it.
const expandFrameBudget = 64

// TestStepDetailsExpandKeepsLayout checks opening and closing a step's
// details animates on the opened block alone: after the frame that mounts
// it, no binding runs, nothing is measured, arranged or shaped, and the
// painted nodes stay within the block's path.
func TestStepDetailsExpandKeepsLayout(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "light"})
	seedConversation(a, false)
	reply := shortReply(a)
	a.addStep(reply, "call-1", "Ran ", "ls", "")
	a.setStepCall(reply, "call-1", "bash", `{"command":"ls -la"}`)
	a.setStepResult(reply, "call-1", "file1.txt\nfile2.txt")
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()

	if err := tt.Click("Ran ls"); err != nil {
		t.Fatalf("open the step: %v", err)
	}
	if !tt.Animating() {
		t.Fatal("opening the step's details started no transition")
	}
	base := tt.Stats()
	for i := 0; i < 3; i++ {
		tt.Frame()
		cur := tt.Stats()
		d := since(base, cur)
		if d.bindings != 0 || d.measured != 0 || d.arranged != 0 || d.shaped != 0 {
			t.Fatalf("expand frame %d ran %d bindings, measured %d, arranged %d, shaped %d; want 0",
				i+1, d.bindings, d.measured, d.arranged, d.shaped)
		}
		if d.painted <= 0 || d.painted > expandFrameBudget {
			t.Fatalf("expand frame %d painted %d nodes, want 1 to %d (the block and the path to it)",
				i+1, d.painted, expandFrameBudget)
		}
		if d.reused == 0 {
			t.Fatalf("expand frame %d reused no subtree; the reply was painted with it", i+1)
		}
		base = cur
	}
	tt.Advance(300 * time.Millisecond)
	if tt.Animating() {
		t.Fatal("the details never settled after opening")
	}
	base = tt.Stats()
	tt.Frame()
	if d := since(base, tt.Stats()); d.bindings != 0 || d.measured != 0 || d.arranged != 0 || d.shaped != 0 {
		t.Fatalf("an idle frame after opening ran %d bindings, measured %d, arranged %d, shaped %d, want 0",
			d.bindings, d.measured, d.arranged, d.shaped)
	}

	if err := tt.Click("Ran ls"); err != nil {
		t.Fatalf("close the step: %v", err)
	}
	if !tt.Animating() {
		t.Fatal("closing the step's details started no transition")
	}
	base = tt.Stats()
	for i := 0; i < 3; i++ {
		tt.Frame()
		cur := tt.Stats()
		d := since(base, cur)
		if d.bindings != 0 || d.measured != 0 || d.arranged != 0 || d.shaped != 0 {
			t.Fatalf("collapse frame %d ran %d bindings, measured %d, arranged %d, shaped %d; want 0",
				i+1, d.bindings, d.measured, d.arranged, d.shaped)
		}
		base = cur
	}
	tt.Advance(300 * time.Millisecond)
	if tt.Animating() {
		t.Fatal("the details never settled after closing")
	}
}

// TestThinkingFoldExpandKeepsLayout checks the reasoning fold opens and
// closes with the same terms as the step details: a fade and a short rise
// on the fold's own panel, no layout work per frame.
func TestThinkingFoldExpandKeepsLayout(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "light"})
	seedConversation(a, false)
	reply := shortReply(a)
	reply.think.Set("Weighing the funnel numbers first.\nThen the second line of reasoning.")
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()

	if err := tt.Click("Thinking"); err != nil {
		t.Fatalf("open the reasoning fold: %v", err)
	}
	if !tt.Animating() {
		t.Fatal("opening the reasoning fold started no transition")
	}
	base := tt.Stats()
	for i := 0; i < 3; i++ {
		tt.Frame()
		cur := tt.Stats()
		d := since(base, cur)
		if d.bindings != 0 || d.measured != 0 || d.arranged != 0 || d.shaped != 0 {
			t.Fatalf("fold frame %d ran %d bindings, measured %d, arranged %d, shaped %d; want 0",
				i+1, d.bindings, d.measured, d.arranged, d.shaped)
		}
		if d.painted <= 0 || d.painted > expandFrameBudget {
			t.Fatalf("fold frame %d painted %d nodes, want 1 to %d (the fold and the path to it)",
				i+1, d.painted, expandFrameBudget)
		}
		if d.reused == 0 {
			t.Fatalf("fold frame %d reused no subtree; the reply was painted with it", i+1)
		}
		base = cur
	}
	tt.Advance(300 * time.Millisecond)
	if tt.Animating() {
		t.Fatal("the reasoning fold never settled after opening")
	}
	base = tt.Stats()
	tt.Frame()
	if d := since(base, tt.Stats()); d.bindings != 0 || d.measured != 0 || d.arranged != 0 || d.shaped != 0 {
		t.Fatalf("an idle frame after opening the fold ran %d bindings, measured %d, arranged %d, shaped %d, want 0",
			d.bindings, d.measured, d.arranged, d.shaped)
	}
}
