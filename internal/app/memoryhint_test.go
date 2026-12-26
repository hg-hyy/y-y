package app

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"yy/internal/memory"
)

func TestMemoryOffHintShownOnlyWhenNotesExistAndEnables(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "m", Theme: "dark"})
	a.fMemory.Set(false)
	root, err := memoryRoot()
	if err != nil {
		t.Fatal(err)
	}
	store := memory.New(root)
	if _, err := store.Write(memory.Global, "", memory.Entry{
		Name: "brief-style", Type: "user", Description: "User prefers brief answers",
		Content: "Keep answers concise.", Source: "user",
	}); err != nil {
		t.Fatal(err)
	}
	tt := ui.NewTester(func() {
		ui.Column().Children(func() { a.settingsMemory() })
	}, 780, 700)
	defer tt.Close()
	tt.Frame()
	if !tt.HasText("Enable memory") {
		t.Fatalf("memory-off hint button not shown with existing notes: %v", tt.Texts())
	}
	if err := tt.Click("Enable memory"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.fMemory.Peek() {
		t.Fatal("clicking Enable memory did not set fMemory to true")
	}
	if tt.HasText("Enable memory") {
		t.Fatal("hint did not hide after memory enabled")
	}
}

func TestMemoryOffHintHiddenWithoutNotes(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "m", Theme: "dark"})
	a.fMemory.Set(false)
	tt := ui.NewTester(func() {
		ui.Column().Children(func() { a.settingsMemory() })
	}, 780, 700)
	defer tt.Close()
	tt.Frame()
	if tt.HasText("Enable memory") {
		t.Fatalf("empty memory store must not show enable hint: %v", tt.Texts())
	}
}
