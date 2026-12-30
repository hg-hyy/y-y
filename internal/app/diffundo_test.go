package app

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"yy/internal/audit"
	"yy/internal/tools"
)

// hunkDiffApp builds a project whose note.txt is rewritten in one
// write_file with two changed lines far apart, so the change has two
// hunks, and opens the Diff tab on it. It returns the app, its tester, the
// file and the texts before and after the rewrite.
func hunkDiffApp(t *testing.T) (a *app, tt *ui.Tester, note, before, after string) {
	t.Helper()
	dir := t.TempDir()
	note = filepath.Join(dir, "note.txt")
	var b strings.Builder
	for i := 1; i <= 30; i++ {
		fmt.Fprintf(&b, "line %02d\n", i)
	}
	before = b.String()
	lines := strings.Split(strings.TrimSuffix(before, "\n"), "\n")
	lines[2] = "changed 03"
	lines[26] = "changed 27"
	after = strings.Join(lines, "\n") + "\n"
	if err := os.WriteFile(note, []byte(before), 0o644); err != nil {
		t.Fatal(err)
	}
	writeArgs, _ := json.Marshal(map[string]string{"path": "note.txt", "content": after})
	_, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call-0", name: "read_file", args: `{"path":"note.txt"}`}},
		modelTurn{call: &modelCall{id: "call-1", name: "write_file", args: string(writeArgs)}},
		modelTurn{text: "rewrote note"},
	)
	a, tt = projectApp(t, dir, baseURL)
	sendPrompt(t, tt, "rewrite note")
	waitTurnDone(t, tt, a, 2)
	tt.Frame()
	sendPrompt(t, tt, "/diff")
	waitDiffReady(t, tt, a)
	tt.Frame()
	return a, tt, note, before, after
}

// TestDiffHunkRevertWritesFile undoes one hunk of the chat's change: the
// file on disk loses only that hunk, a saved copy of the file as it was
// before the revert is kept in the file history, the undo is audited and
// the Diff tab reads the changes again.
func TestDiffHunkRevertWritesFile(t *testing.T) {
	a, tt, note, _, after := hunkDiffApp(t)
	if changes := a.diffChanges.Peek(); len(changes) != 1 {
		t.Fatalf("changes = %+v, want the one rewrite", changes)
	}
	d := a.diffState
	if d == nil {
		t.Fatal("no diff viewer")
	}
	hs := d.Hunks()
	if len(hs) != 2 || hs[0].NewStart >= hs[1].NewStart {
		t.Fatalf("hunks = %+v, want two in file order", hs)
	}
	h := tools.NewHistory(tools.DefaultHistoryDir())
	histBefore := h.List("")
	auditBefore := len(audit.Recent(500))

	a.revertDiffHunk(0)
	waitDiffReady(t, tt, a)
	tt.Frame()

	want := strings.Replace(after, "changed 03", "line 03", 1)
	if data, err := os.ReadFile(note); err != nil || string(data) != want {
		t.Fatalf("note.txt after undoing hunk 0 = %q, %v; want only the first change undone", data, err)
	}
	if got := d.New.String(); got != want {
		t.Fatalf("the viewer's new text after the revert = %q, want %q", got, want)
	}
	if !tt.HasText("Undid one hunk of note.txt; the rest of the file is kept.") {
		t.Fatalf("no toast after the revert: %q", tt.Texts())
	}

	// A saved copy of the file as it was before the revert is kept.
	histAfter := h.List("")
	if len(histAfter) != len(histBefore)+1 {
		t.Fatalf("file history has %d entries after the revert, want %d", len(histAfter), len(histBefore)+1)
	}
	e := histAfter[0]
	if e.Note != "diff undo" || e.Undone || e.Session != a.cur.sid || e.Turn != 1 || !e.Existed ||
		filepath.Clean(e.Path) != filepath.Clean(note) {
		t.Fatalf("the saved copy = %+v, want an open diff undo copy of note.txt from turn 1", e)
	}
	bak, err := os.ReadFile(filepath.Join(tools.DefaultHistoryDir(), e.ID, "content.bak"))
	if err != nil || string(bak) != after {
		t.Fatalf("the saved copy's content = %q, %v; want the file before the revert", bak, err)
	}

	// The undo is audited.
	entries := audit.Recent(500)
	if len(entries) != auditBefore+1 {
		t.Fatalf("audit has %d new entries after the revert, want 1", len(entries)-auditBefore)
	}
	last := entries[len(entries)-1]
	if last.Type != audit.TypeFile || last.Tool != "diff" || last.Action != "undo" ||
		last.Detail != note || last.Session != a.cur.sid {
		t.Fatalf("audit entry = %+v, want a file/diff/undo of note.txt", last)
	}

	// The Diff tab reads the changes again: the revert is itself an edit
	// on show, with the file as it stands now, and the edit before it ends
	// where the revert began.
	afterChanges := a.diffChanges.Peek()
	if len(afterChanges) != 2 {
		t.Fatalf("changes after the revert = %+v, want the edit and the undo", afterChanges)
	}
	if afterChanges[0].ID != e.ID || afterChanges[0].New != want || afterChanges[0].Action != "Updated" {
		t.Fatalf("newest change after the revert = %+v, want the diff undo with the file now", afterChanges[0])
	}
	if afterChanges[1].New != after {
		t.Fatalf("the edit before the undo = %+v, want its new side the file before the revert", afterChanges[1])
	}
}

// TestDiffHunkRevertRefused checks the hunk undo's guards: a chat that is
// running, a git source and a diff still being compared all refuse the
// revert with a notice, and the file, the file history and the audit stay
// as they were.
func TestDiffHunkRevertRefused(t *testing.T) {
	a, tt, note, _, after := hunkDiffApp(t)
	h := tools.NewHistory(tools.DefaultHistoryDir())
	histBefore := len(h.List(""))
	auditBefore := len(audit.Recent(500))

	// A chat that is running its tools: a hunk revert changes files
	// between turns, so it waits.
	a.cur.busy = true
	a.revertDiffHunk(0)
	tt.Frame()
	a.cur.busy = false
	if data, err := os.ReadFile(note); err != nil || string(data) != after {
		t.Fatalf("note.txt after a revert while busy = %q, %v; want it unchanged", data, err)
	}
	if !tt.HasText("Stop the run first: undoing a hunk changes files between turns.") {
		t.Fatalf("no busy notice: %q", tt.Texts())
	}

	// A git source: only the chat's own changes can have a hunk undone.
	setDiffSourceWait(t, tt, a, gitDiffSelection{src: srcUnstaged})
	a.revertDiffHunk(0)
	tt.Frame()
	if data, err := os.ReadFile(note); err != nil || string(data) != after {
		t.Fatalf("note.txt after a revert from a git source = %q, %v; want it unchanged", data, err)
	}
	if !tt.HasText("Undo hunk works only on this chat's own changes.") {
		t.Fatalf("no git source notice: %q", tt.Texts())
	}
	setDiffSourceWait(t, tt, a, gitDiffSelection{})

	if got := len(h.List("")); got != histBefore {
		t.Fatalf("file history has %d entries after the refused reverts, want %d", got, histBefore)
	}
	if got := len(audit.Recent(500)); got != auditBefore {
		t.Fatalf("audit has %d entries after the refused reverts, want %d", got, auditBefore)
	}

	// A diff large enough to be compared off the main thread refuses the
	// revert while its hunks are still being found.
	t.Run("comparing", func(t *testing.T) {
		dir := t.TempDir()
		big := filepath.Join(dir, "big.txt")
		var oldText, newText strings.Builder
		const n = 12000
		for i := 0; i < n; i++ {
			fmt.Fprintf(&oldText, "line %05d aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\n", i)
			if i%8 == 3 {
				fmt.Fprintf(&newText, "line %05d bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb\n", i)
			} else {
				fmt.Fprintf(&newText, "line %05d aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\n", i)
			}
		}
		if err := os.WriteFile(big, []byte(oldText.String()), 0o644); err != nil {
			t.Fatal(err)
		}
		writeArgs, _ := json.Marshal(map[string]string{"path": "big.txt", "content": newText.String()})
		_, baseURL := newFakeModel(t,
			modelTurn{call: &modelCall{id: "call-0", name: "read_file", args: `{"path":"big.txt"}`}},
			modelTurn{call: &modelCall{id: "call-1", name: "write_file", args: string(writeArgs)}},
			modelTurn{text: "rewrote big"},
		)
		a, tt := projectApp(t, dir, baseURL)
		sendPrompt(t, tt, "rewrite big")
		waitTurnDone(t, tt, a, 2)
		tt.Frame()
		sendPrompt(t, tt, "/diff")
		waitDiffReady(t, tt, a)
		tt.Frame()
		if a.diffState == nil {
			t.Fatal("no diff viewer for the large file")
		}
		if !a.diffState.Comparing() {
			t.Fatal("the large diff is not being compared off the main thread")
		}
		h := tools.NewHistory(tools.DefaultHistoryDir())
		histBefore := len(h.List(""))
		a.revertDiffHunk(0)
		tt.Frame()
		if !tt.HasText("The diff is still being compared; try again in a moment.") {
			t.Fatalf("no comparing notice: %q", tt.Texts())
		}
		if data, err := os.ReadFile(big); err != nil || string(data) != newText.String() {
			t.Fatalf("big.txt changed while the diff was still being compared")
		}
		if got := len(h.List("")); got != histBefore {
			t.Fatalf("file history has %d entries after the refused revert, want %d", got, histBefore)
		}
		// Let the comparison finish before the test ends.
		deadline := time.Now().Add(30 * time.Second)
		for time.Now().Before(deadline) {
			if !a.diffState.Comparing() {
				tt.Frame()
				return
			}
			tt.Frame()
			time.Sleep(5 * time.Millisecond)
		}
		t.Fatal("the large diff was still being compared after 30s")
	})
}

// TestDiffHunkRevertIsUndoable undoes a hunk revert with /undo: the saved
// copy the revert kept is put back, the file returns to how the revert
// left it, the revert is marked undone in the Diff tab, and the next /undo
// goes to the turn's edit instead.
func TestDiffHunkRevertIsUndoable(t *testing.T) {
	a, tt, note, _, after := hunkDiffApp(t)
	h := tools.NewHistory(tools.DefaultHistoryDir())
	a.revertDiffHunk(0)
	waitDiffReady(t, tt, a)
	tt.Frame()
	wantReverted := strings.Replace(after, "changed 03", "line 03", 1)
	if data, err := os.ReadFile(note); err != nil || string(data) != wantReverted {
		t.Fatalf("note.txt after undoing hunk 0 = %q, %v", data, err)
	}
	entries := h.List("")
	if len(entries) == 0 || entries[0].Note != "diff undo" {
		t.Fatalf("no diff undo copy was kept: %+v", entries)
	}
	undoID := entries[0].ID

	sendPrompt(t, tt, "/undo")
	waitDiffReady(t, tt, a)
	tt.Frame()
	if data, err := os.ReadFile(note); err != nil || string(data) != after {
		t.Fatalf("note.txt after /undo = %q, %v; want the file as the revert left it", data, err)
	}
	reply := lastReplyText(a)
	if !strings.Contains(reply, "Undid the hunk revert: restored ") || !strings.Contains(reply, "note.txt") {
		t.Fatalf("/undo reply = %q, want it to say the hunk revert was undone", reply)
	}
	var kept *tools.Entry
	for _, e := range h.List("") {
		if e.ID == undoID {
			ee := e
			kept = &ee
		}
	}
	if kept == nil || !kept.Undone {
		t.Fatalf("the diff undo copy = %+v, want it marked undone", kept)
	}
	if next, ok := h.LatestOpen(a.cur.sid); ok && next.Note == "diff undo" {
		t.Fatalf("the next /undo would take the hunk revert again: %+v", next)
	}
	found := false
	for _, c := range a.diffChanges.Peek() {
		if c.ID != undoID {
			continue
		}
		found = true
		if !c.Undone || c.New != after {
			t.Fatalf("the diff undo change = %+v, want it undone with the restored file as its new side", c)
		}
	}
	if !found {
		t.Fatalf("the diff undo change is gone: %+v", a.diffChanges.Peek())
	}
}

// TestDiffHunkRevertWriteFails tries to undo a hunk of a read-only file:
// the revert says the file could not be written, the viewer's new text
// goes back to what it was, the file on disk is unchanged, and the copy
// taken for the failed revert is not left for /undo.
func TestDiffHunkRevertWriteFails(t *testing.T) {
	a, tt, note, _, after := hunkDiffApp(t)
	d := a.diffState
	if d == nil {
		t.Fatal("no diff viewer")
	}
	orig := d.New.String()
	if orig != after {
		t.Fatalf("viewer's new text = %q, want %q", orig, after)
	}
	h := tools.NewHistory(tools.DefaultHistoryDir())
	histBefore := len(h.List(""))
	auditBefore := len(audit.Recent(500))

	if err := os.Chmod(note, 0o444); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(note, 0o644) })

	a.revertDiffHunk(0)
	tt.Frame()

	if !tt.HasText("Undo hunk failed: the file could not be written:") {
		t.Fatalf("no write failure notice: %q", tt.Texts())
	}
	if got := d.New.String(); got != orig {
		t.Fatalf("viewer's new text after the failed revert = %q, want it put back to %q", got, orig)
	}
	if hs := d.Hunks(); len(hs) != 2 {
		t.Fatalf("hunks after the failed revert = %+v, want the two still there", hs)
	}
	if data, err := os.ReadFile(note); err != nil || string(data) != after {
		t.Fatalf("note.txt after the failed revert = %q, %v; want it unchanged", data, err)
	}
	if got := len(h.List("")); got != histBefore {
		t.Fatalf("file history has %d entries after the failed revert, want %d", got, histBefore)
	}
	if got := len(audit.Recent(500)); got != auditBefore {
		t.Fatalf("audit has %d entries after the failed revert, want %d", got, auditBefore)
	}
	if next, ok := h.LatestOpen(a.cur.sid); ok && next.Note == "diff undo" {
		t.Fatalf("the failed revert left a copy for /undo: %+v", next)
	}
}
