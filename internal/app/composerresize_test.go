package app

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestComposerDragResize drags the composer's top edge: the input gets
// taller and shorter within one line and its limit, keeps taking typing,
// and a double click lets it follow its text again.
func TestComposerDragResize(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	tt := ui.NewTester(a.view, 960, 560)
	defer tt.Close()
	tt.Frame()

	grip, ok := tt.Find("Resize input")
	if !ok {
		t.Fatal("the composer has no resize grip")
	}
	base := a.field.Bounds().H
	t.Logf("grip=%+v base=%.1f limit=%.1f", grip, base, a.composerHeightLimit())
	if base <= 0 {
		t.Fatalf("the field starts %v DIPs tall", base)
	}
	if a.composerH.Peek() != 0 {
		t.Fatalf("the field starts dragged to %v", a.composerH.Peek())
	}

	// Dragging up makes the field taller by the pointer's travel.
	from := grip.Center()
	tt.Drag(from, ui.Point{X: from.X, Y: from.Y - 80})
	tt.Frame()
	if got := a.composerH.Peek(); got < base+70 || got > base+90 {
		t.Fatalf("dragged height = %v, want about %v", got, base+80)
	}
	if got := a.field.Bounds().H; got < base+70 || got > base+90 {
		t.Fatalf("field height = %v, want about %v", got, base+80)
	}

	// Typing goes on after the resize: the field takes the keys again.
	tt.Type("hello")
	if got := a.draft.Peek(); got != "hello" {
		t.Fatalf("draft after typing = %q, want hello", got)
	}

	// Dragging up past the limit stops at it.
	grip, ok = tt.Find("Resize input")
	if !ok {
		t.Fatal("the resized composer has no resize grip")
	}
	from = grip.Center()
	tt.Drag(from, ui.Point{X: from.X, Y: from.Y - 1000})
	tt.Frame()
	if got, limit := a.composerH.Peek(), a.composerHeightLimit(); got != limit {
		t.Fatalf("height dragged past the top = %v, want the limit %v", got, limit)
	}
	if got := a.field.Bounds().H; got != a.composerHeightLimit() {
		t.Fatalf("field height at the limit = %v, want %v", got, a.composerHeightLimit())
	}

	// Dragging down past one line stops at the least height.
	grip, ok = tt.Find("Resize input")
	if !ok {
		t.Fatal("the tall composer has no resize grip")
	}
	from = grip.Center()
	tt.Drag(from, ui.Point{X: from.X, Y: from.Y + 1000})
	tt.Frame()
	if got := a.composerH.Peek(); got != composerMinH {
		t.Fatalf("height dragged past the bottom = %v, want %v", got, composerMinH)
	}
	if got := a.field.Bounds().H; got != composerMinH {
		t.Fatalf("field height at the least = %v, want %v", got, composerMinH)
	}

	// Double-clicking the edge lets the field follow its text again.
	grip, ok = tt.Find("Resize input")
	if !ok {
		t.Fatal("the short composer has no resize grip")
	}
	tt.ClickCount(grip.Center(), 2)
	tt.Frame()
	if got := a.composerH.Peek(); got != 0 {
		t.Fatalf("height after a double click = %v, want auto", got)
	}
	if got := a.field.Bounds().H; got < base-1 || got > base+1 {
		t.Fatalf("field height after a double click = %v, want %v", got, base)
	}
	if got := a.draft.Peek(); got != "hello" {
		t.Fatalf("draft after the double click = %q, want hello", got)
	}
}

// TestComposerResizeKeepsThreadAtEnd drags the composer taller while the
// thread is at its end: the last message stays in view and no scroll-to-end
// button appears. Scrolled away, a resize leaves the reader where they are.
func TestComposerResizeKeepsThreadAtEnd(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	seedConversation(a, false)
	reply := a.turns.Peek()[1]
	tt := ui.NewTester(a.view, 960, 560)
	defer tt.Close()
	tt.Frame()
	for range 6 {
		grow(t, a, reply, strings.Repeat("A paragraph of the answer, so the thread is taller than the window.\n\n", 4))
		waitFrames(tt)
	}
	if !a.list.AtEnd() {
		t.Fatal("the thread did not start at its end")
	}
	before := a.list.Bounds().H

	grip, ok := tt.Find("Resize input")
	if !ok {
		t.Fatal("the composer has no resize grip")
	}
	from := grip.Center()
	tt.Drag(from, ui.Point{X: from.X, Y: from.Y - 150})
	tt.Frame()
	if a.list.Bounds().H >= before {
		t.Fatalf("the thread is %v high after the drag, before %v: the composer took no room", a.list.Bounds().H, before)
	}
	if !a.list.AtEnd() {
		t.Fatalf("the thread left its end when the composer grew taller (list %v high, was %v)", a.list.Bounds().H, before)
	}
	if _, ok := tt.Find("Scroll to the latest message"); ok {
		t.Fatal("the scroll-to-end button shows while the thread is still at its end")
	}

	// Scrolled away, a resize must not pull the reader back to the end.
	tt.Wheel(ui.Point{X: 480, Y: 200}, 0, -200, false, 0)
	waitFrames(tt)
	if a.list.AtEnd() {
		t.Fatal("the wheel up did not scroll away from the end")
	}
	a.setComposerHeight(0)
	tt.Frame()
	if a.list.AtEnd() {
		t.Fatal("resetting the composer dragged the reader back to the end")
	}
	if _, ok := tt.Find("Scroll to the latest message"); !ok {
		t.Fatal("the scroll-to-end button vanished while the reader is still scrolled away")
	}
}

// TestComposerHeightLimit checks the limit is the fixed maximum on a tall
// window and leaves room for the thread on a short one.
func TestComposerHeightLimit(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	tt := ui.NewTester(a.view, 1120, 900)
	defer tt.Close()
	tt.Frame()
	if got := a.composerHeightLimit(); got != composerMaxH {
		t.Fatalf("limit on a tall window = %v, want %v", got, composerMaxH)
	}
	tt.Resize(700, 420)
	tt.Frame()
	want := float32(420) * 0.45
	if got := a.composerHeightLimit(); got < want-1 || got > want+1 {
		t.Fatalf("limit on a short window = %v, want about %v", got, want)
	}
	a.composerH.Set(composerMaxH)
	tt.Frame()
	if got := a.field.Bounds().H; got != a.composerHeightLimit() {
		t.Fatalf("field height on a short window = %v, want the limit %v", got, a.composerHeightLimit())
	}
	a.setComposerHeight(1000)
	if got := a.composerH.Peek(); got != a.composerHeightLimit() {
		t.Fatalf("height set past the limit = %v, want %v", got, a.composerHeightLimit())
	}
	a.setComposerHeight(0)
	if got := a.composerH.Peek(); got != composerMinH {
		t.Fatalf("height set below the least = %v, want %v", got, composerMinH)
	}
}

// TestComposerAutoHeight checks the field follows its text from one line up
// to eight while it was not dragged, and holds the dragged height once it
// was.
func TestComposerAutoHeight(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	tt := ui.NewTester(a.view, 960, 560)
	defer tt.Close()
	tt.Frame()

	if got := a.field.Bounds().H; got != composerMinH {
		t.Fatalf("empty field height = %v, want one line, %v", got, composerMinH)
	}
	a.draft.Set(strings.Repeat("line\n", 3) + "last")
	tt.Frame()
	grown := a.field.Bounds().H
	if grown <= composerMinH+20 {
		t.Fatalf("four lines are %v high, want taller than one line %v", grown, composerMinH)
	}
	// Eight lines is the most it follows: more lines scroll inside it.
	a.draft.Set(strings.Repeat("line\n", 7) + "last")
	tt.Frame()
	most := a.field.Bounds().H
	if most <= grown {
		t.Fatalf("eight lines are %v high, want taller than four lines %v", most, grown)
	}
	if most > composerMaxH {
		t.Fatalf("eight lines are %v high, past the drag maximum %v", most, composerMaxH)
	}
	a.draft.Set(strings.Repeat("line\n", 200) + "last")
	tt.Frame()
	if got := a.field.Bounds().H; got != most {
		t.Fatalf("two hundred lines are %v high, want the eight-line height %v", got, most)
	}

	// Dragged, the field holds that height whatever the text.
	a.setComposerHeight(120)
	tt.Frame()
	if got := a.field.Bounds().H; got != 120 {
		t.Fatalf("dragged field height = %v, want 120", got)
	}
	a.draft.Set("one line")
	tt.Frame()
	if got := a.field.Bounds().H; got != 120 {
		t.Fatalf("dragged field height with short text = %v, want 120", got)
	}
	a.setComposerHeight(0)
	tt.Frame()
	if got := a.field.Bounds().H; got != composerMinH {
		t.Fatalf("field height after resetting to auto = %v, want %v", got, composerMinH)
	}
}
