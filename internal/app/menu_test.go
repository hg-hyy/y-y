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

// TestModelMenuOpens picks a model from the composer's menu.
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
	if _, ok := tt.Find("deepseek-chat"); !ok {
		t.Fatalf("the model menu did not open: %q", tt.Texts())
	}
	if err := tt.Click("deepseek-chat"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.cfg.Model != "deepseek-chat" {
		t.Fatalf("model %q", a.cfg.Model)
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
	for _, item := range []string{"Auto", "Ask network", "Ask all", "Unsafe"} {
		if _, ok := tt.Find(item); !ok {
			t.Fatalf("the approval menu has no %q: %q", item, tt.Texts())
		}
	}
	if err := tt.Click("Ask all"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.mode() != approval.Always {
		t.Fatalf("mode %v, want always", a.mode())
	}
	if got := loadConfig().Approval; got != "always" {
		t.Fatalf("saved approval %q, want always", got)
	}

	// Picking Unsafe changes this session only: the saved rule stays "always".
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
	if got := loadConfig().Approval; got != "always" {
		t.Fatalf("saved approval %q, want always after picking unsafe", got)
	}
}
