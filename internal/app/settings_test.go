package app

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestSaveSettings keeps the model the dialog holds, and writes it down.
func TestSaveSettings(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()

	if err := tt.Click("Settings"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	// The dialog opens on the theme page, with the navigation beside it.
	for _, want := range []string{"Theme", "Language", "Shortcuts", "Model", "Security", "Usage", "System", "Light", "Dark"} {
		if !tt.HasText(want) {
			t.Fatalf("the dialog lacks %q: %q", want, tt.Texts())
		}
	}
	if err := tt.Click("Model"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("Base URL") || !tt.HasText("API key") || !tt.HasText("Model") {
		t.Fatalf("incomplete model page: %q", tt.Texts())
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
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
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

// TestSettingsPages switches the settings dialog between its pages from the
// navigation on the left.
func TestSettingsPages(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	if err := tt.Click("Settings"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("System follows the appearance of Windows; Light and Dark keep yy as chosen.") {
		t.Fatalf("the theme page is not on show: %q", tt.Texts())
	}

	if err := tt.Click("Language"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	for _, want := range []string{"Interface language", "中文", "English"} {
		if !tt.HasText(want) {
			t.Fatalf("the language page lacks %q: %q", want, tt.Texts())
		}
	}
	if tt.HasText("System follows the appearance of Windows; Light and Dark keep yy as chosen.") {
		t.Fatalf("the theme page showed on the language page: %q", tt.Texts())
	}

	if err := tt.Click("Shortcuts"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	for _, want := range []string{"Send message", "Enter", "Ctrl+Enter", "Voice input",
		"Ctrl+Shift+Space", "Ctrl+Alt+V", "F9"} {
		if !tt.HasText(want) {
			t.Fatalf("the shortcuts page lacks %q: %q", want, tt.Texts())
		}
	}
	if tt.HasText("Base URL") {
		t.Fatalf("the model page showed on the shortcuts page: %q", tt.Texts())
	}

	if err := tt.Click("Model"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	for _, want := range []string{"Provider", "Base URL", "API key", "Model", "MCP servers", "Skills"} {
		if !tt.HasText(want) {
			t.Fatalf("the model page lacks %q: %q", want, tt.Texts())
		}
	}

	if err := tt.Click("Security"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	for _, want := range []string{"Approval mode", "Sandbox", "Trusted folders", "Approval log",
		"No approval records yet."} {
		if !tt.HasText(want) {
			t.Fatalf("the security page lacks %q: %q", want, tt.Texts())
		}
	}

	if err := tt.Click("Usage"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	for _, want := range []string{"Token usage", "No token usage recorded yet."} {
		if !tt.HasText(want) {
			t.Fatalf("the usage page lacks %q: %q", want, tt.Texts())
		}
	}
}
