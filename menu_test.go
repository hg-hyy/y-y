package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestProjectMenu opens the menu of a project, and renames it from there.
func TestProjectMenu(t *testing.T) {
	dir := t.TempDir()
	a, tt := projectWindow(t)
	a.addProjectFolder(dir)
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
	a := newApp(config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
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

// TestApprovalMenuOpens sets the rule from the composer's menu.
func TestApprovalMenuOpens(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	a := newApp(config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	tt := ui.NewTester(a.view, 1200, 760)
	defer tt.Close()
	tt.Frame()

	if err := tt.Click("Approval"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if _, ok := tt.Find("Ask all"); !ok {
		t.Fatalf("the approval menu did not open: %q", tt.Texts())
	}
	if err := tt.Click("Ask all"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if approvalMode(a.approval.Peek()) != approveAlways {
		t.Fatalf("rule %v", a.approval.Peek())
	}
}
