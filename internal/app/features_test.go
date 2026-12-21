package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestConversations keeps each chat apart: a new one starts empty, and the one
// before it keeps its messages.
func TestConversations(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	seedConversation(a, false)
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()
	if n := len(a.turns.Peek()); n != 2 {
		t.Fatalf("the first chat holds %d turns", n)
	}

	if err := tt.Click("New chat"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if n := len(a.convs.Peek()); n != 2 {
		t.Fatalf("%d chats in the list", n)
	}
	if n := len(a.turns.Peek()); n != 0 {
		t.Fatalf("the new chat shows %d turns", n)
	}
	if !tt.HasText("Ask anything. I'll read, compare, and summarize.") {
		t.Fatal("the new chat has no empty state")
	}

	first := a.convs.Peek()[1]
	a.openConversation(first)
	tt.Frame()
	if n := len(a.turns.Peek()); n != 2 {
		t.Fatalf("the first chat came back with %d turns", n)
	}
	if a.active.Peek() != first.id {
		t.Fatal("the list does not mark the chat on show")
	}

	// And the empty one is still empty.
	a.openConversation(a.convs.Peek()[0])
	tt.Frame()
	if n := len(a.turns.Peek()); n != 0 {
		t.Fatalf("the new chat holds %d turns after the switch", n)
	}
}

// TestModelSelector asks for another model, and finds it kept.
func TestModelSelector(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()

	if err := tt.Click("Model"); err != nil {
		t.Fatalf("no model button: %v", err)
	}
	tt.Frame()
	if _, ok := tt.Find("Other model…"); !ok {
		t.Fatalf("the model menu did not open: %q", tt.Texts())
	}
	for _, gone := range []string{"deepseek-chat", "qwen-plus"} {
		if tt.HasText(gone) {
			t.Fatalf("the model menu still offers the built-in %q: %q", gone, tt.Texts())
		}
	}
	tt.CloseMenu()
	a.useModel("deepseek-chat")
	if a.cfg.Model != "deepseek-chat" {
		t.Fatalf("model %q", a.cfg.Model)
	}
	tt.Frame()
	if !tt.HasText("deepseek-chat") {
		t.Fatalf("the composer does not show the model: %q", tt.Texts())
	}
}

// TestThemeButton turns the theme over from the settings dialog the mark at
// the sidebar's foot opens.
func TestThemeButton(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()
	if !a.c.Theme().Dark {
		t.Fatal("the window is not dark to begin with")
	}
	if err := tt.Click("Settings"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("Light"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.cfg.Theme != "dark" {
		t.Fatalf("the choice applied before Save: config %q", a.cfg.Theme)
	}
	if a.c.Theme().Dark {
		t.Fatal("choosing Light did not preview the theme at once")
	}
	if err := tt.Click("Save"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.c.Theme().Dark || a.cfg.Theme != "light" {
		t.Fatalf("after choosing Light: dark=%v, config %q", a.c.Theme().Dark, a.cfg.Theme)
	}
	if err := tt.Click("Settings"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("Dark"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("Save"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.c.Theme().Dark || a.cfg.Theme != "dark" {
		t.Fatalf("after choosing Dark: dark=%v, config %q", a.c.Theme().Dark, a.cfg.Theme)
	}
}

// TestSidebarToggle keeps one button, at the window's left, open or shut.
func TestSidebarToggle(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()
	if !tt.HasText("Hide chats") && !hasLabel(tt, "Hide chats") {
		t.Fatalf("no toggle while open: %q", tt.Texts())
	}
	if err := tt.Click("Hide chats"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if _, ok := tt.AccessNamed("Show chats"); !ok {
		t.Fatalf("no toggle while shut: %q", tt.Texts())
	}
	if a.sidebar.Peek() {
		t.Fatal("the sidebar is still open")
	}
}

// hasLabel says whether a named control is in the window, as its label alone
// does not put it in Texts.
func hasLabel(tt *ui.Tester, name string) bool {
	_, ok := tt.AccessNamed(name)
	return ok
}
