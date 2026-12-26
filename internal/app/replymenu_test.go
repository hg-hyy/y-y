// The unified message menu: a right click on a reply opens the same menu
// as its "..." button, and a right click on the reader's own message opens
// copy and edit.
package app

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestReplyContextMenuSharesTheMoreMenu checks a right click on a reply
// opens the menu the "..." button opens: a disabled preview row, then only
// what the action row under the reply does not offer (copy as quote, export),
// so the two never repeat each other, and choosing an item runs its action.
func TestReplyContextMenuSharesTheMoreMenu(t *testing.T) {
	isolateProfile(t)
	_, baseURL := newFakeModel(t, modelTurn{text: "The answer is 42."})
	a := newTestApp(t, config{BaseURL: baseURL, APIKey: "test", Model: "m", Theme: "dark", Approval: "auto"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()
	sendPrompt(t, tt, "answer me")
	waitTurnDone(t, tt, a, 2)
	tt.Frame()

	if err := tt.RightClick("yy"); err != nil {
		t.Fatalf("right-click the reply: %v", err)
	}
	tt.Frame()
	menu := tt.Menu()
	want := []string{
		"The answer is 42.", "-",
		"Copy as quote", "Remember this reply", "Export this reply",
	}
	if strings.Join(menu, "|") != strings.Join(want, "|") {
		t.Fatalf("reply context menu = %q, want %q", menu, want)
	}
	if m := tt.SystemMenu(); m == nil || len(m.Items) == 0 || m.Items[0].Enabled {
		t.Fatal("the preview row is not a disabled row")
	}
	if err := tt.ChooseMenuItem("Copy as quote"); err != nil {
		t.Fatalf("choose Copy as quote: %v", err)
	}
	tt.Frame()
	if got := tt.Clipboard(); got != "> The answer is 42." {
		t.Fatalf("clipboard after Copy as quote = %q", got)
	}

	// The "..." button opens the same menu, drawn in the window.
	if err := tt.Click("More reply actions"); err != nil {
		t.Fatalf("open the ... menu: %v", err)
	}
	tt.Frame()
	for _, label := range []string{"Copy as quote", "Export this reply"} {
		if !tt.HasText(label) {
			t.Fatalf("the ... menu lacks %q: %q", label, tt.Texts())
		}
	}
}

// TestUserMessageContextMenu checks a right click on the reader's own
// message offers copying it, editing it where it sits and rewinding to it.
func TestUserMessageContextMenu(t *testing.T) {
	isolateProfile(t)
	_, baseURL := newFakeModel(t, modelTurn{text: "ok"}, modelTurn{text: "ok"})
	a := newTestApp(t, config{BaseURL: baseURL, APIKey: "test", Model: "m", Theme: "dark", Approval: "auto"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()
	// The first prompt titles the chat in the sidebar, so the message this
	// test right-clicks is the second one and its text is unique in the window.
	sendPrompt(t, tt, "first question")
	waitTurnDone(t, tt, a, 2)
	sendPrompt(t, tt, "hello there")
	waitTurnDone(t, tt, a, 4)
	tt.Frame()

	if err := tt.RightClick("hello there"); err != nil {
		t.Fatalf("right-click the message: %v", err)
	}
	tt.Frame()
	menu := tt.Menu()
	want := []string{"hello there", "-", "Copy message", "Edit message", "Rewind to here"}
	if strings.Join(menu, "|") != strings.Join(want, "|") {
		t.Fatalf("message context menu = %q, want %q", menu, want)
	}
	if err := tt.ChooseMenuItem("Copy message"); err != nil {
		t.Fatalf("choose Copy message: %v", err)
	}
	tt.Frame()
	if got := tt.Clipboard(); got != "hello there" {
		t.Fatalf("clipboard after Copy message = %q", got)
	}

	if err := tt.RightClick("hello there"); err != nil {
		t.Fatalf("right-click the message again: %v", err)
	}
	tt.Frame()
	if err := tt.ChooseMenuItem("Edit message"); err != nil {
		t.Fatalf("choose Edit message: %v", err)
	}
	tt.Frame()
	if a.editID.Peek() == 0 {
		t.Fatalf("Edit message did not open the editor: %q", tt.Texts())
	}
}

// TestRightClickOnReplyTextOpensTheTextMenu checks a right click on a
// reply's text is the thread's text menu (copy, select all), not the
// reply's actions menu, which stays on the header strip, the action row
// and the "..." button.
func TestRightClickOnReplyTextOpensTheTextMenu(t *testing.T) {
	isolateProfile(t)
	_, baseURL := newFakeModel(t, modelTurn{text: "The answer is 42."})
	a := newTestApp(t, config{BaseURL: baseURL, APIKey: "test", Model: "m", Theme: "dark", Approval: "auto"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()
	sendPrompt(t, tt, "answer me")
	waitTurnDone(t, tt, a, 2)
	tt.Frame()

	box, ok := tt.Find("The answer is 42.")
	if !ok {
		t.Fatalf("no reply text: %q", tt.Texts())
	}
	tt.RightClickAt(ui.Point{X: box.X + box.W/2, Y: box.Y + box.H/2})
	tt.Frame()
	menu := tt.Menu()
	want := []string{"Copy", "-", "Select All"}
	if strings.Join(menu, "|") != strings.Join(want, "|") {
		t.Fatalf("right click on reply text menu = %q, want the text menu %q", menu, want)
	}
}

// TestReplyMenuWidthIsCapped checks the "..." menu stays narrow and
// right-aligned under its button even when the reply's preview line is
// long: the preview is cut short and the panel is capped at menuMaxWidth.
func TestReplyMenuWidthIsCapped(t *testing.T) {
	isolateProfile(t)
	long := strings.Repeat("A long reply sentence. ", 10)
	_, baseURL := newFakeModel(t, modelTurn{text: long})
	a := newTestApp(t, config{BaseURL: baseURL, APIKey: "test", Model: "m", Theme: "dark", Approval: "auto"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()
	sendPrompt(t, tt, "answer me")
	waitTurnDone(t, tt, a, 2)
	tt.Frame()

	if err := tt.Click("More reply actions"); err != nil {
		t.Fatalf("open the ... menu: %v", err)
	}
	tt.Frame()
	btn, ok := tt.Find("More reply actions")
	if !ok {
		t.Fatal("no ... button")
	}
	item, ok := tt.Find("Copy as quote")
	if !ok {
		t.Fatalf("the ... menu lacks Copy as quote: %q", tt.Texts())
	}
	if item.W > menuMaxWidth {
		t.Fatalf("menu item width = %.1f, want at most %.1f", item.W, menuMaxWidth)
	}
	if d := (btn.X + btn.W) - (item.X + item.W); d < 0 || d > 8 {
		t.Fatalf("menu right edge = %.1f, button right edge = %.1f; want the menu right-aligned under the button",
			item.X+item.W, btn.X+btn.W)
	}
	preview := ""
	for _, s := range tt.Texts() {
		if strings.HasPrefix(s, "A long reply sentence.") {
			preview = s
		}
	}
	if preview == "" || len([]rune(preview)) > 37 || !strings.HasSuffix(preview, "…") {
		t.Fatalf("menu preview = %q, want it cut to 36 runes with an ellipsis", preview)
	}
}
