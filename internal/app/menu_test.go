package app

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"yy/internal/approval"
)

// TestProjectMenu opens the menu of a project, and renames it from there.
func TestProjectMenu(t *testing.T) {
	dir := t.TempDir()
	a, tt := projectWindow(t)
	a.addProjectFolder(dir)
	a.trustAnswer(false)
	tt.Frame()

	if err := tt.Click("Project options"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	for _, item := range []string{"New chat", "Show the folder", "Rename…", "Remove"} {
		if _, ok := tt.Find(item); !ok {
			t.Fatalf("no %q in the menu: %q", item, tt.Texts())
		}
	}
	if err := tt.Click("Rename…"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("Rename the project") {
		t.Fatalf("the menu's rename opened no dialog: %q", tt.Texts())
	}
}

// TestModelMenuOpens opens the composer's model menu: it shows the model
// in use and the way to the settings, with no built-in model presets, and
// "Other model…" opens the settings on the model page.
func TestModelMenuOpens(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	tt := ui.NewTester(a.view, 1200, 760)
	defer tt.Close()
	tt.Frame()

	if err := tt.Click("Model"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if _, ok := tt.Find("Other model…"); !ok {
		t.Fatalf("the model menu did not open: %q", tt.Texts())
	}
	for _, gone := range []string{"deepseek-chat", "qwen-plus", "gpt-4o-mini"} {
		if tt.HasText(gone) {
			t.Fatalf("the model menu still offers the built-in %q: %q", gone, tt.Texts())
		}
	}
	if err := tt.Click("Other model…"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("Settings") || !tt.HasText("Save") {
		t.Fatalf("Other model… did not open the settings: %q", tt.Texts())
	}
	if a.cfg.Model != "gpt-4.1-mini" {
		t.Fatalf("opening the settings changed the model to %q", a.cfg.Model)
	}
}

// TestApprovalMenuOpens sets the rule from the composer's menu. A saved rule
// is written to the config; unsafe is a session switch and is not.
func TestApprovalMenuOpens(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	tt := ui.NewTester(a.view, 1200, 760)
	defer tt.Close()
	tt.Frame()

	if err := tt.Click("Approval"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	for _, item := range []string{"Auto", "Ask", "Unsafe"} {
		if _, ok := tt.Find(item); !ok {
			t.Fatalf("the approval menu has no %q: %q", item, tt.Texts())
		}
	}
	if err := tt.Click("Ask"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.mode() != approval.AskAll {
		t.Fatalf("mode %v, want ask", a.mode())
	}
	if got := loadConfig().Approval; got != "ask" {
		t.Fatalf("saved approval %q, want ask", got)
	}

	// Picking Unsafe changes this session only: the saved rule stays "ask".
	if err := tt.Click("Approval"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("Unsafe"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.mode() != approval.Unsafe {
		t.Fatalf("mode %v, want unsafe", a.mode())
	}
	if got := loadConfig().Approval; got != "ask" {
		t.Fatalf("saved approval %q, want ask after picking unsafe", got)
	}
}
