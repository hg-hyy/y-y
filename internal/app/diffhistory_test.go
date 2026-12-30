package app

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestDiffFileTimelineGroupsEdits edits one file three times, twice in the
// first turn and once in the second: the Diff tab groups the changes under
// one file row whose timeline is v0, the version each edit left behind,
// and the file as it stands now. The row carries the edit count, the turn
// range and the lines added and deleted over all edits; each node carries
// the turn, the step, the time and its own counts; and the detail opens on
// the newest edit comparing the version before it with the current one.
func TestDiffFileTimelineGroupsEdits(t *testing.T) {
	dir := t.TempDir()
	note := filepath.Join(dir, "note.txt")
	const before = "one\ntwo\nthree\nfour\nfive\n"
	if err := os.WriteFile(note, []byte(before), 0o644); err != nil {
		t.Fatal(err)
	}
	edit1, _ := json.Marshal(map[string]string{"path": "note.txt", "old_text": "one", "new_text": "ONE"})
	edit2, _ := json.Marshal(map[string]string{"path": "note.txt", "old_text": "five", "new_text": "FIVE"})
	edit3, _ := json.Marshal(map[string]string{"path": "note.txt", "old_text": "three", "new_text": "THREE"})
	_, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call-1", name: "edit_file", args: string(edit1)}},
		modelTurn{call: &modelCall{id: "call-2", name: "edit_file", args: string(edit2)}},
		modelTurn{text: "edited twice"},
		modelTurn{call: &modelCall{id: "call-3", name: "edit_file", args: string(edit3)}},
		modelTurn{text: "edited once more"},
	)
	a, tt := projectApp(t, dir, baseURL)
	sendPrompt(t, tt, "edit note twice")
	waitTurnDone(t, tt, a, 2)
	sendPrompt(t, tt, "edit note again")
	waitTurnDone(t, tt, a, 4)
	tt.Frame()

	sendPrompt(t, tt, "/diff")

	waitDiffReady(t, tt, a)
	tt.Frame()

	changes := a.diffChanges.Peek()
	if len(changes) != 3 {
		t.Fatalf("changes = %+v, want three edits of note.txt", changes)
	}
	files := groupDiffFiles(changes)
	if len(files) != 1 {
		t.Fatalf("files = %+v, want one file row", files)
	}
	f := files[0]
	if f.Key != diffPathKey(note) || f.Name != "note.txt" || len(f.Changes) != 3 {
		t.Fatalf("file = %+v, want note.txt with its three edits", f)
	}
	// Oldest edit first inside the file, with the step within its turn.
	wantOld := []string{
		before,
		"ONE\ntwo\nthree\nfour\nfive\n",
		"ONE\ntwo\nthree\nfour\nFIVE\n",
	}
	wantNew := []string{
		"ONE\ntwo\nthree\nfour\nfive\n",
		"ONE\ntwo\nthree\nfour\nFIVE\n",
		"ONE\ntwo\nTHREE\nfour\nFIVE\n",
	}
	wantTurn := []int{1, 1, 2}
	wantStep := []int{1, 2, 1}
	for i, c := range f.Changes {
		if c.Old != wantOld[i] || c.New != wantNew[i] {
			t.Fatalf("change %d compares %q with %q, want %q with %q", i, c.Old, c.New, wantOld[i], wantNew[i])
		}
		if c.Turn != wantTurn[i] || c.Step != wantStep[i] {
			t.Fatalf("change %d is turn %d step %d, want turn %d step %d", i, c.Turn, c.Step, wantTurn[i], wantStep[i])
		}
		if c.At.IsZero() {
			t.Fatalf("change %d has no time", i)
		}
		if c.Add != 1 || c.Del != 1 {
			t.Fatalf("change %d counts +%d -%d, want +1 -1", i, c.Add, c.Del)
		}
	}

	// The timeline: v0, the version each edit left behind, and the file as
	// it stands now.
	versions := diffVersions(f)
	if len(versions) != 4 {
		t.Fatalf("timeline = %+v, want v0 and three edits", versions)
	}
	if versions[0].ID != diffV0ID(f.Key) || versions[0].Name != "v0" || versions[0].Change != -1 || versions[0].Text != before {
		t.Fatalf("v0 = %+v, want the file before the first edit", versions[0])
	}
	for i, v := range versions[1:] {
		if v.ID != f.Changes[i].ID || v.Change != i || v.Text != wantNew[i] {
			t.Fatalf("version %d = %+v, want the text edit %d left behind", i+1, v, i)
		}
	}
	if versions[1].Name != "v1" || versions[2].Name != "v2" || versions[3].Name != "current" {
		t.Fatalf("timeline names = %s, %s, %s; want v1, v2, current",
			versions[1].Name, versions[2].Name, versions[3].Name)
	}
	if versions[1].Turn != 1 || versions[1].Step != 1 || versions[2].Turn != 1 || versions[2].Step != 2 ||
		versions[3].Turn != 2 || versions[3].Step != 1 {
		t.Fatalf("timeline turns and steps = %+v", versions[1:])
	}
	if got, want := diffNodeMeta(versions[0]), "before the first edit"; got != want {
		t.Fatalf("v0 meta = %q, want %q", got, want)
	}
	wantMeta1 := fmt.Sprintf("turn 1 · step 1 · %s", versions[1].At.Local().Format("15:04:05"))
	if got := diffNodeMeta(versions[1]); got != wantMeta1 {
		t.Fatalf("v1 meta = %q, want %q", got, wantMeta1)
	}
	wantMeta2 := fmt.Sprintf("turn 1 · step 2 · %s", versions[2].At.Local().Format("15:04:05"))
	if got := diffNodeMeta(versions[2]); got != wantMeta2 {
		t.Fatalf("v2 meta = %q, want %q", got, wantMeta2)
	}
	if got := diffNodeMeta(versions[3]); !strings.HasPrefix(got, "turn 2 · step 1 · ") {
		t.Fatalf("current meta = %q, want turn 2 · step 1 and a time", got)
	}

	// The file row's totals over every edit and the summary above it.
	if add, del := diffFileTotal(f); add != 3 || del != 3 {
		t.Fatalf("file totals = +%d -%d, want +3 -3", add, del)
	}
	if got := diffFileSummaryText(files); got != "1 files, +3 -3" {
		t.Fatalf("summary = %q, want 1 files, +3 -3", got)
	}
	if got := diffEditCountText(len(f.Changes)); got != "3 edits" {
		t.Fatalf("edit count = %q, want 3 edits", got)
	}
	if first, last := diffFileTurns(f); first != 1 || last != 2 {
		t.Fatalf("turns = %d–%d, want 1–2", first, last)
	}

	// The panel shows the file row with its timeline open, and the detail
	// compares the newest edit's old version with the current one.
	for _, want := range []string{"note.txt", "3 edits", "turns 1–2", "v0", "v1", "v2", "current",
		"before the first edit", wantMeta1, wantMeta2, "+3", "-3", "1 files, +3 -3"} {
		if !tt.HasText(want) {
			t.Fatalf("the changes panel does not show %q: %q", want, tt.Texts())
		}
	}
	if got := a.diffSel.Peek(); got != f.Changes[2].ID {
		t.Fatalf("selected change = %q, want the newest edit %q", got, f.Changes[2].ID)
	}
	d := a.diffState
	if d == nil {
		t.Fatal("no diff viewer was made")
	}
	if d.Old.String() != wantOld[2] || d.New.String() != wantNew[2] {
		t.Fatalf("the viewer compares %q with %q, want v2 with the current file", d.Old.String(), d.New.String())
	}
	if !d.HunkActions || d.RenderHunkActions == nil {
		t.Fatal("the chat's own change offers no hunk undo")
	}
}

// TestDiffFileTimelineCompareAnyTwo picks versions of one file's timeline:
// a press on a node shows the edit that made it, "Compare versions…" then a
// second node compares those two versions, picking the same node again
// says to pick another, and opening another chat drops the comparison.
func TestDiffFileTimelineCompareAnyTwo(t *testing.T) {
	dir := t.TempDir()
	note := filepath.Join(dir, "note.txt")
	const before = "one\ntwo\nthree\n"
	if err := os.WriteFile(note, []byte(before), 0o644); err != nil {
		t.Fatal(err)
	}
	edit1, _ := json.Marshal(map[string]string{"path": "note.txt", "old_text": "one", "new_text": "ONE"})
	edit2, _ := json.Marshal(map[string]string{"path": "note.txt", "old_text": "three", "new_text": "THREE"})
	_, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call-1", name: "edit_file", args: string(edit1)}},
		modelTurn{text: "edited one"},
		modelTurn{call: &modelCall{id: "call-2", name: "edit_file", args: string(edit2)}},
		modelTurn{text: "edited three"},
	)
	a, tt := projectApp(t, dir, baseURL)
	sendPrompt(t, tt, "edit one")
	waitTurnDone(t, tt, a, 2)
	sendPrompt(t, tt, "edit three")
	waitTurnDone(t, tt, a, 4)
	tt.Frame()
	sendPrompt(t, tt, "/diff")
	waitDiffReady(t, tt, a)
	tt.Frame()

	const after1 = "ONE\ntwo\nthree\n"
	const after2 = "ONE\ntwo\nTHREE\n"
	changes := a.diffChanges.Peek()
	if len(changes) != 2 {
		t.Fatalf("changes = %+v, want two edits", changes)
	}
	// Default: the newest edit, v1 -> current.
	if d := a.diffState; d == nil || d.Old.String() != after1 || d.New.String() != after2 {
		if d == nil {
			t.Fatal("no default viewer")
		}
		t.Fatalf("default viewer compares %q with %q, want v1 with the current file", d.Old.String(), d.New.String())
	}

	// Pressing v1 shows the first edit, v0 -> v1.
	if err := tt.Click("v1"); err != nil {
		t.Fatalf("v1 node is not clickable: %v", err)
	}
	tt.Frame()
	if got := a.diffSel.Peek(); got != changes[1].ID {
		t.Fatalf("selected change = %q, want the first edit %q", got, changes[1].ID)
	}
	if d := a.diffState; d == nil || d.Old.String() != before || d.New.String() != after1 {
		if d == nil {
			t.Fatal("no viewer after picking v1")
		}
		t.Fatalf("viewer after picking v1 compares %q with %q, want v0 with v1", d.Old.String(), d.New.String())
	}

	// "Compare versions…" starts picking the other version; picking the same
	// node says to pick another and ends the picking.
	if err := tt.Click("Compare versions…"); err != nil {
		t.Fatalf("no compare button: %v", err)
	}
	tt.Frame()
	cmp := a.diffCmpSig().Peek()
	if !cmp.Picking() || cmp.From != changes[1].ID {
		t.Fatalf("comparison = %+v, want picking from v1", cmp)
	}
	if err := tt.Click("v1"); err != nil {
		t.Fatalf("v1 node is not clickable while picking: %v", err)
	}
	tt.Frame()
	if got := a.diffCmpSig().Peek(); got != (diffCompare{}) {
		t.Fatalf("comparison after picking the same node = %+v, want none", got)
	}
	if !tt.HasText("Pick another version to compare with.") {
		t.Fatalf("picking the same node gave no hint: %q", tt.Texts())
	}
	if a.diffState == nil {
		t.Fatal("the viewer went away after picking the same node")
	}

	// Compare v1 with the current file: the viewer shows v1 on the old side
	// and the current file on the new side, read-only and with no hunk
	// undo.
	if err := tt.Click("Compare versions…"); err != nil {
		t.Fatalf("no compare button: %v", err)
	}
	tt.Frame()
	if err := tt.Click("current"); err != nil {
		t.Fatalf("current node is not clickable: %v", err)
	}
	tt.Frame()
	cmp = a.diffCmpSig().Peek()
	if !cmp.Active() || cmp.From != changes[1].ID || cmp.To != changes[0].ID {
		t.Fatalf("comparison = %+v, want v1 against current", cmp)
	}
	d := a.diffState
	if d == nil {
		t.Fatal("no viewer for the comparison")
	}
	if d.Old.String() != after1 || d.New.String() != after2 {
		t.Fatalf("comparison viewer compares %q with %q, want v1 with current", d.Old.String(), d.New.String())
	}
	if d.HunkActions || d.RenderHunkActions != nil {
		t.Fatal("a comparison of two versions offers hunk undo")
	}
	if !tt.HasText("v1 → current") || !tt.HasText("Cancel") {
		t.Fatalf("the comparison header is missing: %q", tt.Texts())
	}
	if err := tt.Click("Cancel"); err != nil {
		t.Fatalf("no cancel button for the comparison: %v", err)
	}
	tt.Frame()
	if got := a.diffCmpSig().Peek(); got != (diffCompare{}) {
		t.Fatalf("comparison after Cancel = %+v, want none", got)
	}
	// The node picked for the comparison's second side is the one on show.
	if got := a.diffSel.Peek(); got != changes[0].ID {
		t.Fatalf("selected change after Cancel = %q, want the second edit %q", got, changes[0].ID)
	}
	if d := a.diffState; d == nil || d.Old.String() != after1 || d.New.String() != after2 {
		if d == nil {
			t.Fatal("no viewer after Cancel")
		}
		t.Fatalf("viewer after Cancel compares %q with %q, want v1 with current", d.Old.String(), d.New.String())
	}

	// Comparing again and then opening another chat goes back to default.
	if err := tt.Click("v1"); err != nil {
		t.Fatalf("v1 node is not clickable: %v", err)
	}
	tt.Frame()
	if err := tt.Click("Compare versions…"); err != nil {
		t.Fatalf("no compare button: %v", err)
	}
	tt.Frame()
	if err := tt.Click("current"); err != nil {
		t.Fatalf("current node is not clickable: %v", err)
	}
	tt.Frame()
	if !a.diffCmpSig().Peek().Active() {
		t.Fatal("the comparison did not start before switching chats")
	}
	a.newChat()
	tt.Frame()
	if got := a.diffCmpSig().Peek(); got != (diffCompare{}) {
		t.Fatalf("comparison after opening another chat = %+v, want none", got)
	}
	if got := a.diffNodeSig().Peek(); got != "" {
		t.Fatalf("timeline node after opening another chat = %q, want none", got)
	}
	if open := a.diffOpenSig().Peek(); len(open) != 0 {
		t.Fatalf("open timelines after opening another chat = %+v, want none", open)
	}
}
