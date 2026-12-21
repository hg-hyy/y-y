// The change summary under a finished reply: the files a turn changed
// summed over its steps, and the card that lists them and opens the
// Changes tab.
package app

import (
	"fmt"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

// changeStep makes a step whose detail says it changed file.
func changeStep(id int, file string, added, removed int, hasFile bool) *step {
	d := ui.NewSignal(stepDetail{File: file, Added: added, Removed: removed, HasFile: hasFile})
	return &step{id: id, detail: d}
}

// TestTurnFileChanges checks the changed files are summed over every step
// that touched them, kept in first-touched order, and steps without a
// file change add nothing.
func TestTurnFileChanges(t *testing.T) {
	steps := []*step{
		changeStep(1, "/work/a.go", 3, 1, true),
		nil,
		{id: 2}, // no detail signal at all
		changeStep(3, "/work/b.go", 5, 0, true),
		changeStep(4, "/work/a.go", 2, 4, true),
		changeStep(5, "/work/c.go", 9, 9, false),
	}
	changes := turnFileChanges(steps)
	if len(changes) != 2 {
		t.Fatalf("changes = %+v, want a.go and b.go", changes)
	}
	a := changes[0]
	if a.Path != "/work/a.go" || a.Name != "a.go" || a.Added != 5 || a.Removed != 5 || a.Count != 2 {
		t.Fatalf("a.go = %+v, want +5 -5 over 2 steps", a)
	}
	b := changes[1]
	if b.Path != "/work/b.go" || b.Added != 5 || b.Removed != 0 || b.Count != 1 {
		t.Fatalf("b.go = %+v, want +5 -0 over 1 step", b)
	}
	added, removed := turnChangeTotals(changes)
	if added != 10 || removed != 5 {
		t.Fatalf("totals = +%d -%d, want +10 -5", added, removed)
	}
	if got := turnChangesSummary(1); got != tr("Changed 1 file", "改动了 1 个文件") {
		t.Fatalf("summary(1) = %q", got)
	}
	if got := turnChangesSummary(4); got != fmt.Sprintf(tr("Changed %d files", "改动了 %d 个文件"), 4) {
		t.Fatalf("summary(4) = %q", got)
	}
}

// TestTurnChangesCard checks a finished reply that changed files shows the
// summary card with at most three files, folds the rest into a count, and
// opens the Changes tab from its footer.
func TestTurnChangesCard(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "light"})
	seedConversation(a, false)
	reply := shortReply(a)
	dir := t.TempDir()
	for i := 1; i <= 4; i++ {
		file := filepath.Join(dir, fmt.Sprintf("file%d.go", i))
		id := fmt.Sprintf("call-%d", i)
		a.addStep(reply, id, "Edited ", file, "")
		a.setStepCall(reply, id, "edit_file",
			fmt.Sprintf(`{"path":%q,"old_text":"a","new_text":"a\nb"}`, file))
		a.setStepResult(reply, id, "Edited "+filepath.Base(file))
	}
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()

	if !tt.HasText("Changed 4 files") {
		t.Fatalf("no change summary card: %q", tt.Texts())
	}
	for _, want := range []string{"+4", "-0", "file1.go", "file2.go", "file3.go", "and 1 more files", "View changes"} {
		if !tt.HasText(want) {
			t.Fatalf("the change card lacks %q: %q", want, tt.Texts())
		}
	}
	if !tt.HasExactText("file3.go") {
		t.Fatalf("the card does not list the third file: %q", tt.Texts())
	}
	if tt.HasExactText("file4.go") {
		t.Fatal("the card listed more than three files")
	}
	if err := tt.Click("View changes"); err != nil {
		t.Fatalf("View changes: %v", err)
	}
	tt.Frame()
	if !a.panel.Get() || a.panelTab.Peek() != tabDiff {
		t.Fatalf("View changes left panel %v tab %v, want the Changes tab open", a.panel.Get(), a.panelTab.Peek())
	}
}

// TestTurnChangesCardHiddenWithoutFiles checks a reply that changed no
// file shows no summary card.
func TestTurnChangesCardHiddenWithoutFiles(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "light"})
	seedConversation(a, false)
	shortReply(a)
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()
	if tt.HasText("View changes") {
		t.Fatalf("a reply with no changed files shows the change card: %q", tt.Texts())
	}
}
