package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestDraftKeptPerChat checks that unsent text typed in one chat stays with
// that chat: starting a new chat shows an empty composer, switching back puts
// the draft back, and the new chat's own draft is still there after another
// switch.
func TestDraftKeptPerChat(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	seedConversation(a, false)
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()
	first := a.cur
	if first == nil {
		t.Fatal("no chat on show")
	}
	if err := tt.Focus("Ask a follow up"); err != nil {
		t.Fatal(err)
	}
	tt.Type("draft for the first chat")
	tt.Frame()
	if got := a.draft.Peek(); got != "draft for the first chat" {
		t.Fatalf("draft after typing = %q", got)
	}

	if err := tt.Click("New chat"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	second := a.cur
	if second == nil || second == first {
		t.Fatal("New chat did not open another chat")
	}
	if got := a.draft.Peek(); got != "" {
		t.Fatalf("new chat shows draft %q, want an empty composer", got)
	}
	if err := tt.Focus("Ask a follow up"); err != nil {
		t.Fatal(err)
	}
	tt.Type("draft for the second chat")
	tt.Frame()

	a.openConversation(first)
	tt.Frame()
	if got := a.draft.Peek(); got != "draft for the first chat" {
		t.Fatalf("first chat came back with draft %q", got)
	}

	a.openConversation(second)
	tt.Frame()
	if got := a.draft.Peek(); got != "draft for the second chat" {
		t.Fatalf("second chat came back with draft %q", got)
	}
}

// TestNewChatClearsReusedDraft checks the blank chat "New chat" reuses keeps
// no stale draft once the composer is cleared for it.
func TestNewChatClearsReusedDraft(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()
	if err := tt.Focus("Ask a follow up"); err != nil {
		t.Fatal(err)
	}
	tt.Type("half typed")
	tt.Frame()
	a.newChat()
	tt.Frame()
	if got := a.draft.Peek(); got != "" {
		t.Fatalf("reused blank chat keeps draft %q", got)
	}
	if got := a.cur.draft; got != "" {
		t.Fatalf("reused blank chat stored draft %q", got)
	}
}

// TestCommandNotKeptAsDraft checks a slash command that opens another chat
// does not leave its own text as the draft of the chat it left behind.
func TestCommandNotKeptAsDraft(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	seedConversation(a, false)
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()
	first := a.cur
	if first == nil {
		t.Fatal("no chat on show")
	}
	sendPrompt(t, tt, "/new")
	if a.cur == first {
		t.Fatal("/new did not open another chat")
	}
	if got := first.draft; got != "" {
		t.Fatalf("chat left behind kept command as draft %q", got)
	}
	a.openConversation(first)
	tt.Frame()
	if got := a.draft.Peek(); got != "" {
		t.Fatalf("composer came back with command text %q", got)
	}
}
