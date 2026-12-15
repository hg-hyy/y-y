package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// TestConversations keeps each chat apart: a new one starts empty, and the one
// before it keeps its messages.
func TestConversations(t *testing.T) {
	a := newApp(config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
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
	a := newApp(config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()

	if err := tt.Click("Model"); err != nil {
		t.Fatalf("no model button: %v", err)
	}
	tt.Frame()
	if !tt.HasText("gpt-4.1") {
		t.Fatalf("no models in the menu: %q", tt.Texts())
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

// TestApprovalRule asks about a tool when the rule says so, and runs the call
// only when allowed.
func TestApprovalRule(t *testing.T) {
	a := newApp(config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark", Approval: "always"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()

	answer := make(chan bool, 1)
	go func() { answer <- a.approvalFor("fetch_url example.com", "Reads the page.", true) }()

	deadline := time.Now().Add(5 * time.Second)
	for !a.askOpen.Peek() && time.Now().Before(deadline) {
		tt.Frame()
		time.Sleep(10 * time.Millisecond)
	}
	if !a.askOpen.Peek() {
		t.Fatal("the tool did not ask")
	}
	if !tt.HasText("Allow this tool call?") {
		t.Fatalf("no dialog: %q", tt.Texts())
	}
	if err := tt.Click("Allow"); err != nil {
		t.Fatal(err)
	}
	select {
	case ok := <-answer:
		if !ok {
			t.Fatal("the allow did not reach the tool")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the tool never heard the answer")
	}

	// And the same rule denies when the dialog's Deny is clicked.
	go func() { answer <- a.approvalFor("fetch_url example.com", "Reads the page.", true) }()
	deadline = time.Now().Add(5 * time.Second)
	for !a.askOpen.Peek() && time.Now().Before(deadline) {
		tt.Frame()
		time.Sleep(10 * time.Millisecond)
	}
	if err := tt.Click("Deny"); err != nil {
		t.Fatal(err)
	}
	select {
	case ok := <-answer:
		if ok {
			t.Fatal("the deny reached the tool as an allow")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the tool never heard the deny")
	}
}

// TestThemeButton turns the theme over from the mark at the sidebar's foot.
func TestThemeButton(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	a := newApp(config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()
	if !a.c.Theme().Dark {
		t.Fatal("the window is not dark to begin with")
	}
	if err := tt.Click("Theme"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.c.Theme().Dark || a.cfg.Theme != "light" {
		t.Fatalf("after a click: dark=%v, config %q", a.c.Theme().Dark, a.cfg.Theme)
	}
	if err := tt.Click("Theme"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.c.Theme().Dark || a.cfg.Theme != "dark" {
		t.Fatalf("after another click: dark=%v, config %q", a.c.Theme().Dark, a.cfg.Theme)
	}
}

// TestSidebarToggle keeps one button, at the window's left, open or shut.
func TestSidebarToggle(t *testing.T) {
	a := newApp(config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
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
