// The change summary under a finished reply: the files a turn changed
// summed over its steps, and the card that lists them and opens the
// Changes tab.
package app

import (
	"encoding/json"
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
// summary card with at most three files folded and a count of the rest,
// that its title unfolds every file and folds them back, and that its
// footer opens the Changes tab.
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
		t.Fatal("the folded card listed more than three files")
	}

	// The title row unfolds the rest of the files.
	if err := tt.Click("Changed 4 files"); err != nil {
		t.Fatalf("press the card title: %v", err)
	}
	tt.Frame()
	if !tt.HasExactText("file4.go") {
		t.Fatalf("the unfolded card does not list file4.go: %q", tt.Texts())
	}
	if tt.HasText("and 1 more files") {
		t.Fatalf("the unfolded card still counts the hidden files: %q", tt.Texts())
	}
	for _, want := range []string{"file1.go", "file2.go", "file3.go", "View changes"} {
		if !tt.HasText(want) {
			t.Fatalf("the unfolded card lacks %q: %q", want, tt.Texts())
		}
	}

	// The title row folds them back.
	if err := tt.Click("Changed 4 files"); err != nil {
		t.Fatalf("press the card title again: %v", err)
	}
	tt.Frame()
	if tt.HasExactText("file4.go") || !tt.HasText("and 1 more files") {
		t.Fatalf("the folded card = %q, want three files and a count", tt.Texts())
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

// TestTurnChangesCardOpensOneFile checks pressing a file row of the change
// card opens the Changes tab on that file's change of the turn, not on the
// newest change the card lists first.
func TestTurnChangesCardOpensOneFile(t *testing.T) {
	dir := t.TempDir()
	writeA, _ := json.Marshal(map[string]string{"path": "a.txt", "content": "hello world\n"})
	writeB, _ := json.Marshal(map[string]string{"path": "b.go", "content": "package main\n\nfunc main() {}\n"})
	_, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call-1", name: "write_file", args: string(writeA)}},
		modelTurn{call: &modelCall{id: "call-2", name: "write_file", args: string(writeB)}},
		modelTurn{text: "wrote both"},
	)
	a, tt := projectApp(t, dir, baseURL)
	sendPrompt(t, tt, "write two files")
	waitTurnDone(t, tt, a, 2)
	tt.Frame()

	if !tt.HasText("Changed 2 files") {
		t.Fatalf("no change summary card: %q", tt.Texts())
	}
	for _, label := range []string{"Changes to a.txt", "Changes to b.go"} {
		if _, ok := tt.Find(label); !ok {
			t.Fatalf("the change card lacks the file row %q: %q", label, tt.Texts())
		}
	}
	if err := tt.Click("Changes to a.txt"); err != nil {
		t.Fatalf("press the a.txt row: %v", err)
	}
	tt.Frame()
	if !a.panel.Get() || a.panelTab.Peek() != tabDiff {
		t.Fatalf("pressing a file row left panel %v tab %v, want the Changes tab open", a.panel.Get(), a.panelTab.Peek())
	}
	sel, ok := a.selectedDiffChange()
	if !ok || sel.Name != "a.txt" {
		t.Fatalf("selected change = %+v, want a.txt", sel)
	}
	// The newest change is b.go: a.txt was picked by the row's press.
	if changes := a.diffChanges.Peek(); len(changes) == 0 || changes[0].Name != "b.go" {
		t.Fatalf("changes = %+v, want b.go newest first", changes)
	}
}
