package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// TestSettings opens and closes the settings dialog.
func TestSettings(t *testing.T) {
	a := newApp(config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	tt := ui.NewTester(a.view, 940, 720)
	defer tt.Close()

	if tt.HasText("Base URL") {
		t.Fatal("the settings are open before they are asked for")
	}
	if err := tt.Click("Settings"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("Base URL") || !tt.HasText("API key") || !tt.HasText("Model") {
		t.Fatalf("incomplete dialog: %q", tt.Texts())
	}
	if err := tt.Click("Cancel"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if tt.HasText("Base URL") {
		t.Fatal("the dialog stayed open")
	}
}

// TestStop stops a run in flight.
func TestStop(t *testing.T) {
	a := newApp(config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	tt := ui.NewTester(a.view, 940, 720)
	defer tt.Close()

	tt.Type("Compare two caching designs")
	if err := tt.Click("Send"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.busy.Peek() {
		t.Fatal("the run did not start")
	}
	if err := tt.Click("Stop"); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for a.busy.Peek() && time.Now().Before(deadline) {
		tt.Frame()
		time.Sleep(20 * time.Millisecond)
	}
	if a.busy.Peek() {
		t.Fatal("the run did not stop")
	}
	if turns := a.turns.Peek(); len(turns) != 2 || !turns[1].done.Peek() {
		t.Fatalf("the reply did not finish: %d turns", len(turns))
	}
}

// TestNewChat forgets the conversation.
func TestNewChat(t *testing.T) {
	a := newApp(config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	tt := ui.NewTester(a.view, 940, 720)
	defer tt.Close()

	tt.Type("Why did signups drop last week?")
	if err := tt.Click("Send"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("New chat"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if n := len(a.turns.Peek()); n != 0 {
		t.Fatalf("%d turns after a new conversation", n)
	}
	if !tt.HasText("Ask anything. I'll read, compare, and summarize.") {
		t.Fatalf("no empty state in %q", tt.Texts())
	}
}
