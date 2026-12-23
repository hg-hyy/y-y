package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestChatShortcutsStepAndWrap checks Ctrl+Alt+Down and Ctrl+Alt+Up open
// the next and previous chat of the sidebar's order and wrap at the ends.
func TestChatShortcutsStepAndWrap(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()
	a.newConversation()
	a.newConversation()
	order := a.chatOrder()
	if len(order) != 3 {
		t.Fatalf("chat order = %d chats, want 3", len(order))
	}
	a.openConversationNow(order[0])
	tt.Frame()
	tt.Key(ui.Ctrl|ui.Alt, ui.KeyDown)
	tt.Frame()
	if a.cur != order[1] {
		t.Fatal("Ctrl+Alt+Down did not open the next chat")
	}
	tt.Key(ui.Ctrl|ui.Alt, ui.KeyUp)
	tt.Frame()
	if a.cur != order[0] {
		t.Fatal("Ctrl+Alt+Up did not open the previous chat")
	}
	tt.Key(ui.Ctrl|ui.Alt, ui.KeyUp)
	tt.Frame()
	if a.cur != order[2] {
		t.Fatal("Ctrl+Alt+Up did not wrap to the last chat")
	}
}

// TestLocateChatShortcutShowsSidebarAndClearsFilter checks Ctrl+Alt+L
// brings the chat on show back into view: the sidebar opens and a filter
// hiding the chat is cleared.
func TestLocateChatShortcutShowsSidebarAndClearsFilter(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	seedConversation(a, false)
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()
	a.sidebar.Set(false)
	a.chatFilter.Set("zzz")
	tt.Frame()
	tt.Key(ui.Ctrl|ui.Alt, ui.KeyL)
	tt.Frame()
	if !a.sidebar.Peek() {
		t.Fatal("Ctrl+Alt+L did not show the sidebar")
	}
	if a.chatFilter.Peek() != "" {
		t.Fatalf("the chat filter stayed %q", a.chatFilter.Peek())
	}
}
