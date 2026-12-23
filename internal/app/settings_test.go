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
	// The dialog opens on the general page, with the navigation beside it.
	for _, want := range []string{"General", "Model", "Security", "Usage",
		"System", "Light", "Dark", "Language", "Send message", "Voice input",
		"Show window", "New chat", "Stop task", "Updates", "Version", "yy v" + Version} {
		if !tt.HasText(want) {
			t.Fatalf("the dialog lacks %q: %q", want, tt.Texts())
		}
	}
	if err := tt.Click("Model"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("Models") || !tt.HasText("Add model") || !tt.HasText("gpt-4.1-mini") || !tt.HasText("MCP servers") {
		t.Fatalf("incomplete model page: %q", tt.Texts())
	}
	a.cfg.Model = "deepseek-chat"
	if err := tt.Click("Save"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.cfg.Model != "deepseek-chat" {
		t.Fatalf("model %q", a.cfg.Model)
	}
	if tt.HasText("Add model") {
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
	if tt.HasText("Add model") {
		t.Fatal("the dialog stayed open")
	}
	if a.cfg.Model != "gpt-4.1-mini" {
		t.Fatalf("the cancel changed the model: %q", a.cfg.Model)
	}
}

// TestSettingsPages checks the four areas of the general page and the
// navigation to the other pages.
func TestSettingsPages(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	if err := tt.Click("Settings"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	for _, want := range []string{"Appearance", "System", "Light", "Dark",
		"Language", "Shortcuts", "Send message", "Enter", "Voice input", "Ctrl+Shift+Space",
		"Show window", "Ctrl+Alt+Space", "New chat", "Ctrl+Alt+N", "Stop task", "Ctrl+Alt+Esc",
		"Startup", "Start on login", "Notifications", "Desktop notifications", "Notification sound",
		"Updates", "Version", "yy v" + Version, "Check for updates"} {
		if !tt.HasText(want) {
			t.Fatalf("the general page lacks %q: %q", want, tt.Texts())
		}
	}
	// The shortcut drop-downs list their other choices when opened.
	// The shortcuts sit below the first screen of the page: scroll to them.
	tt.Scroll(ui.Point{X: 560, Y: 400}, 0, 200)
	tt.Frame()
	if err := tt.Click("Send message"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("Ctrl+Enter") {
		t.Fatalf("the send shortcut drop-down lacks Ctrl+Enter: %q", tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if err := tt.Click("Voice input"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	for _, want := range []string{"Ctrl+Alt+V", "F9"} {
		if !tt.HasText(want) {
			t.Fatalf("the voice shortcut drop-down lacks %q: %q", want, tt.Texts())
		}
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()

	if err := tt.Click("Model"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	for _, want := range []string{"Models", "Add model", "gpt-4.1-mini", "MCP servers", "Skills"} {
		if !tt.HasText(want) {
			t.Fatalf("the model page lacks %q: %q", want, tt.Texts())
		}
	}

	if err := tt.Click("Security"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	for _, want := range []string{"Approval", "Sandbox", "Guard rules", "Trust & records",
		"Approval mode", "Approval log", "No approval records yet.", "Standing allows"} {
		if !tt.HasText(want) {
			t.Fatalf("the security approval group lacks %q: %q", want, tt.Texts())
		}
	}
	if err := tt.Click("Sandbox"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	for _, want := range []string{"Sandbox mode", "Sandbox rules"} {
		if !tt.HasText(want) {
			t.Fatalf("the security sandbox group lacks %q: %q", want, tt.Texts())
		}
	}
	if err := tt.Click("Guard rules"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	for _, want := range []string{"Program blacklist", "Command rules", "Network rules"} {
		if !tt.HasText(want) {
			t.Fatalf("the security rules group lacks %q: %q", want, tt.Texts())
		}
	}
	if err := tt.Click("Trust & records"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	for _, want := range []string{"Trusted folders", "Hooks", "Audit log", "Snapshots", "Snapshots kept per chat"} {
		if !tt.HasText(want) {
			t.Fatalf("the security records group lacks %q: %q", want, tt.Texts())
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
