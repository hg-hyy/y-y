package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestSaveSettings keeps the model the dialog holds, and writes it down.
func TestSaveSettings(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	a := newApp(config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()

	if err := tt.Click("Settings"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("Base URL") || !tt.HasText("API key") || !tt.HasText("Model") {
		t.Fatalf("incomplete dialog: %q", tt.Texts())
	}
	for _, word := range []string{"System", "Light", "Dark"} {
		if tt.HasText(word) {
			t.Fatalf("the dialog still offers the theme (%s): %q", word, tt.Texts())
		}
	}
	a.fModel.Set("deepseek-chat")
	if err := tt.Click("Save"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.cfg.Model != "deepseek-chat" {
		t.Fatalf("model %q", a.cfg.Model)
	}
	if tt.HasText("Base URL") {
		t.Fatal("the dialog stayed open")
	}
	path, err := configPath()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(path), "config.json")); err != nil {
		t.Fatalf("the config was not written: %v", err)
	}
}

// TestSettingsCloses cancels the dialog without keeping anything.
func TestSettingsCloses(t *testing.T) {
	isolateProfile(t)
	a := newApp(config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()

	if err := tt.Click("Settings"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("Cancel"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if tt.HasText("Base URL") {
		t.Fatal("the dialog stayed open")
	}
	if a.cfg.Model != "gpt-4.1-mini" {
		t.Fatalf("the cancel changed the model: %q", a.cfg.Model)
	}
}
