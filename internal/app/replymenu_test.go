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
// opens the menu the "..." button opens: a disabled preview row, the
// actions, and Fork chat last, and choosing an item runs its action.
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
		"Copy reply", "Copy as quote", "Export this reply", "Read aloud", "Regenerate", "Share",
		"-", "Fork chat",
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
	for _, label := range []string{"Copy reply", "Copy as quote", "Export this reply", "Read aloud", "Regenerate", "Share", "Fork chat"} {
		if !tt.HasText(label) {
			t.Fatalf("the ... menu lacks %q: %q", label, tt.Texts())
		}
	}
}

// TestUserMessageContextMenu checks a right click on the reader's own
// message offers copying it and editing it where it sits.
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
	want := []string{"hello there", "-", "Copy message", "Edit message"}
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
