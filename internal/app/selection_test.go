package app

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestAppendSelection checks the text the composer receives: the selected
// text as it is, with no quote marker, separated by blank lines.
func TestAppendSelection(t *testing.T) {
	if got := appendSelection("", "one\ntwo"); got != "one\ntwo\n\n" {
		t.Fatalf("appendSelection to empty = %q", got)
	}
	if got := appendSelection("question", "one"); got != "question\n\none\n\n" {
		t.Fatalf("appendSelection to a draft = %q", got)
	}
	if strings.HasPrefix(appendSelection("", "one"), ">") {
		t.Fatal("appendSelection added a quote marker")
	}
}

// TestSelectionBarCopiesAndQuotes selects text in a reply with a drag: the
// floating bar offers Copy text and Add to chat; Add to chat quotes the
// selection into the composer, and Copy text puts it on the clipboard.
func TestSelectionBarCopiesAndQuotes(t *testing.T) {
	isolateProfile(t)
	_, baseURL := newFakeModel(t, modelTurn{text: "Hello brave new world"})
	a := newTestApp(t, config{BaseURL: baseURL, APIKey: "test", Model: "m", Theme: "dark", Approval: "auto"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()
	sendPrompt(t, tt, "say hi")
	waitTurnDone(t, tt, a, 2)
	tt.Frame()

	r, ok := tt.Find("Hello brave new world")
	if !ok {
		t.Fatalf("the reply text is not on screen: %q", tt.Texts())
	}
	// The reply paragraph spans the whole thread width while its text is
	// much shorter. Select near the end of the text: the bar must follow the
	// selection, not sit at the paragraph's centre.
	from := ui.Point{X: r.X + 90, Y: r.Y + r.H/2}
	to := ui.Point{X: r.X + 170, Y: r.Y + r.H/2}
	tt.Drag(from, to)
	tt.Frame()
	if sel := a.selectionText(); !strings.Contains(sel, "world") {
		t.Fatalf("selection after drag = %q", sel)
	}
	if !tt.HasText("Copy text") || !tt.HasText("Add to chat") {
		t.Fatalf("the selection bar is missing: %q", tt.Texts())
	}
	// One row: Add to chat left of Copy text, both above the selected line.
	addR, ok1 := tt.Find("Add to chat")
	copyR, ok2 := tt.Find("Copy text")
	if !ok1 || !ok2 {
		t.Fatalf("selection buttons not found: %q", tt.Texts())
	}
	if addR.Y != copyR.Y || addR.X >= copyR.X {
		t.Fatalf("bar is not one row Add to chat -> Copy text: add %v copy %v", addR, copyR)
	}
	if addR.Y+addR.H > r.Y+1 {
		t.Fatalf("selection bar y=%.0f..%.0f is not above the reply y=%.0f", addR.Y, addR.Y+addR.H, r.Y)
	}
	if w := copyR.X + copyR.W - addR.X; w > 190 {
		t.Fatalf("selection bar is %.0f wide, want it sized to its two buttons", w)
	}
	if mid := addR.X + (copyR.X+copyR.W-addR.X)/2; mid >= r.X+r.W*0.4 {
		t.Fatalf("selection bar centre x=%.0f is at the paragraph centre, not near the selection (paragraph %.0f..%.0f)", mid, r.X, r.X+r.W)
	}
	if err := tt.Click("Add to chat"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if draft := a.draft.Peek(); !strings.Contains(draft, "world") || strings.Contains(draft, ">") {
		t.Fatalf("draft after Add to chat = %q, want the selected text with no quote marker", draft)
	}

	// Select again and copy: the clipboard holds the selected text.
	tt.Drag(from, to)
	tt.Frame()
	if err := tt.Click("Copy text"); err != nil {
		t.Fatal(err)
	}
	if got := tt.Clipboard(); !strings.Contains(got, "world") {
		t.Fatalf("clipboard after Copy text = %q", got)
	}
}
