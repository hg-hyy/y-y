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
// through streamRow. The running turn starts folded, so the heading is
// pressed first to open its steps.
func TestStatusAndStepRowsShareTextColumn(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "light"})
	seedConversation(a, true)
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()

	if _, ok := tt.Find("Looking into it"); !ok {
		t.Fatalf("no running heading: %q", tt.Texts())
	}
	if err := tt.Click("Looking into it"); err != nil {
		t.Fatalf("open the running steps: %v", err)
	}
	tt.Frame()
	head, ok := tt.Find("Looking into it")
	if !ok {
		t.Fatalf("no running heading after opening its steps: %q", tt.Texts())
	}
	// Find returns the press target of a pressable row (the button labeled
	// with the row's text), whose box bleeds streamRowBleed left of the row
	// and pads the same amount back inside; both the heading and the step
	// rows use that geometry, so their press targets and text columns line
	// up.
	step, ok := tt.Find("Read 3 dashboards and 12 release notes")
	if !ok {
		t.Fatalf("no step row: %q", tt.Texts())
	}
	if step.X != head.X {
		t.Fatalf("step row X = %.1f, heading row X = %.1f; want the same row column", step.X, head.X)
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
	if err := tt.Click(workedFor(reply, a.now.Get())); err != nil {
		t.Fatalf("open the steps: %v", err)
	}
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

// TestFinishedStepsFoldBehindSummary checks a finished run folds its steps
// behind the "Worked for" line: closed at first, opened by a press and
// closed again by the next, while a run in flight folds its steps behind
// the running heading the same way.
func TestFinishedStepsFoldBehindSummary(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "light"})
	seedConversation(a, false)
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()

	summary := workedFor(a.turns.Peek()[1], a.now.Get())
	step := "Read 3 dashboards and 12 release notes"
	if !tt.HasText(summary) {
		t.Fatalf("no worked-for summary: %q", tt.Texts())
	}
	if tt.HasText(step) {
		t.Fatal("a finished run's steps show before the summary is pressed")
	}
	if err := tt.Click(summary); err != nil {
		t.Fatalf("press the summary: %v", err)
	}
	tt.Frame()
	if !tt.HasText(step) {
		t.Fatalf("pressing the summary did not open the steps: %q", tt.Texts())
	}
	if err := tt.Click(summary); err != nil {
		t.Fatalf("press the summary again: %v", err)
	}
	tt.Frame()
	if tt.HasText(step) {
		t.Fatal("the steps still show after closing the summary")
	}

	b := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "light"})
	seedConversation(b, true)
	bt := ui.NewTester(b.view, 1120, 760)
	defer bt.Close()
	bt.Frame()
	if !bt.HasText("Looking into it") {
		t.Fatalf("no running heading: %q", bt.Texts())
	}
	if bt.HasText(step) {
		t.Fatalf("a run in flight shows its steps before the heading is pressed: %q", bt.Texts())
	}
	if bt.HasText("Completed in") {
		t.Fatalf("a run in flight shows the finished summary: %q", bt.Texts())
	}
	if err := bt.Click("Looking into it"); err != nil {
		t.Fatalf("press the running heading: %v", err)
	}
	bt.Frame()
	if !bt.HasText(step) {
		t.Fatalf("pressing the running heading did not open the steps: %q", bt.Texts())
	}
	if err := bt.Click("Looking into it"); err != nil {
		t.Fatalf("press the running heading again: %v", err)
	}
	bt.Frame()
	if bt.HasText(step) {
		t.Fatal("the running steps still show after closing the heading")
	}
}

// TestExpandedPanelsFillTheChatColumn checks the reasoning fold, the live
// reasoning window and an opened tool call span the chat column rather
// than stopping at a fixed narrower width.
func TestExpandedPanelsFillTheChatColumn(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "light"})
	seedConversation(a, false)
	reply := shortReply(a)
	reply.think.Set("Weighing the funnel numbers first.\nThen the second line of reasoning.")
	a.addStep(reply, "call-1", "Ran ", "ls", "")
	a.setStepCall(reply, "call-1", "bash", `{"command":"ls -la"}`)
	a.setStepResult(reply, "call-1", "result-line-one\nresult-line-two")
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()

	col, ok := tt.Find("Short answer.")
	if !ok {
		t.Fatalf("no reply text: %q", tt.Texts())
	}
	if err := tt.Click("Thinking"); err != nil {
		t.Fatalf("open the reasoning fold: %v", err)
	}
	tt.Frame()
	tt.Advance(400 * time.Millisecond)
	think, ok := tt.Find("Weighing the funnel numbers first.\nThen the second line of reasoning.")
	if !ok {
		t.Fatalf("the reasoning text did not show: %q", tt.Texts())
	}
	if wantX, wantW := col.X+12, col.W-24; think.X != wantX || think.W != wantW {
		t.Fatalf("open reasoning = %.1f+%.1f, want %.1f+%.1f (the chat column inside the panel's border and padding)",
			think.X, think.W, wantX, wantW)
	}
	if err := tt.Click("Thinking"); err != nil {
		t.Fatalf("close the reasoning fold: %v", err)
	}
	tt.Frame()
	tt.Advance(400 * time.Millisecond)

	if err := tt.Click(workedFor(reply, a.now.Get())); err != nil {
		t.Fatalf("open the steps: %v", err)
	}
	tt.Frame()
	if err := tt.Click("Ran ls"); err != nil {
		t.Fatalf("open the step: %v", err)
	}
	tt.Frame()
	tt.Advance(400 * time.Millisecond)
	detail, ok := tt.Find("result-line-one\nresult-line-two")
	if !ok {
		t.Fatalf("the step result did not show: %q", tt.Texts())
	}
	if wantX, wantW := col.X+32, col.W-42; detail.X != wantX || detail.W != wantW {
		t.Fatalf("opened step details = %.1f+%.1f, want %.1f+%.1f (the chat column inside the details' padding)",
			detail.X, detail.W, wantX, wantW)
	}

	// The live window of a reasoning reply spans the same column.
	b := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "light"})
	seedConversation(b, true)
	b.turns.Peek()[1].think = ui.NewSignal("line one\nline two\nline three\nline four")
	b.turns.Peek()[1].thinkOpen = ui.NewSignal(false)
	bt := ui.NewTester(b.view, 1120, 760)
	defer bt.Close()
	bt.Frame()
	if err := bt.Click("Looking into it"); err != nil {
		t.Fatalf("open the running steps: %v", err)
	}
	bt.Frame()
	row, ok := bt.Find("Read 3 dashboards and 12 release notes")
	if !ok {
		t.Fatalf("no step row: %q", bt.Texts())
	}
	live, ok := bt.Find("line two\nline three\nline four")
	if !ok {
		t.Fatalf("the live reasoning window did not show: %q", bt.Texts())
	}
	colX, colW := row.X+streamRowBleed, row.W-2*streamRowBleed
	if wantX, wantW := colX+12, colW-24; live.X != wantX || live.W != wantW {
		t.Fatalf("live reasoning = %.1f+%.1f, want %.1f+%.1f (the chat column inside the window's border and padding)",
			live.X, live.W, wantX, wantW)
	}
}
