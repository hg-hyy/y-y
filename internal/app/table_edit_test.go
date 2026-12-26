package app

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"yy/internal/dsv"
)

func TestTableHeaderDoesNotSortAndEditUndoRedo(t *testing.T) {
	a, h := tableTestApp(t)
	path := writeTempCSV(t, "sort.csv", "name,n\nzeta,3\nalpha,1\nbeta,2\n")
	a.openFile(path)
	tb := h.activeTab()
	tt := ui.NewTester(a.view, 1200, 760)
	defer tt.Close()
	tt.Frame()
	// Clicking a column header no longer sorts the view: the rows keep the
	// document's order, so the row numbers in the # column stay 1, 2, 3.
	if err := tt.Click("name"); err != nil {
		t.Fatalf("click column header: %v", err)
	}
	tt.Frame()
	ids := tb.rowsSig.Peek()
	names := make([]string, len(tb.doc.Rows))
	for i := range tb.doc.Rows {
		names[i] = tb.doc.Rows[tb.doc.RowIndex(ids[i])].Cells[0]
	}
	if names[0] != "zeta" || names[1] != "alpha" || names[2] != "beta" {
		t.Fatalf("clicking the header sorted the rows: view order %v", names)
	}
	// Edit the row named alpha in view order.
	h.commitCellSignal(tb, ids[1], 1, "99")
	// Save and verify disk row order is still original (zeta first), with alpha's qty updated.
	if !h.saveNow(tb) {
		t.Fatal("save failed")
	}
	data, _ := os.ReadFile(path)
	d, _ := dsv.Parse(data, ".csv")
	if d.Rows[0].Cells[0] != "zeta" || d.Rows[1].Cells[0] != "alpha" || d.Rows[1].Cells[1] != "99" {
		t.Fatalf("edit landed on the wrong row or changed the row order: %#v", d.Rows)
	}
	// Undo restores 99 -> 1, redo re-applies.
	h.undoTable(tb)
	if got := tb.doc.Rows[tb.doc.RowIndex(ids[1])].Cells[1]; got != "1" {
		t.Fatalf("undo did not restore cell: %q", got)
	}
	h.redoTable(tb)
	if got := tb.doc.Rows[tb.doc.RowIndex(ids[1])].Cells[1]; got != "99" {
		t.Fatalf("redo did not reapply cell: %q", got)
	}
}

func TestTableRowColOpsAndOneColumnGuard(t *testing.T) {
	_, h := tableTestApp(t)
	path := writeTempCSV(t, "ops.csv", "A,B\n1,2\n3,4\n")
	h.openTablePath(path)
	tb := h.activeTab()
	tb.selRows.Clear()
	h.insertRow(tb, false)
	if len(tb.doc.Rows) != 3 {
		t.Fatalf("insert row failed: %d", len(tb.doc.Rows))
	}
	tb.selRows.Add(tb.doc.Rows[0].ID)
	tb.selRows.Add(tb.doc.Rows[1].ID)
	h.deleteRows(tb, nil)
	if len(tb.doc.Rows) != 1 || tb.doc.Rows[0].Cells[0] != "3" {
		t.Fatalf("delete selected rows wrong: %#v", tb.doc.Rows)
	}
	// Insert col + rename via prompt + delete col.
	h.insertCol(tb, 1)
	h.startRenameCol(tb, 1)
	h.promptText.Set("Kind")
	h.applyPrompt()
	if tb.doc.Header[1] != "Kind" {
		t.Fatalf("rename prompt failed: %v", tb.doc.Header)
	}
	h.deleteCol(tb, 1)
	h.deleteCol(tb, 0)
	// Only 1 column left; deleting it must refuse and keep table intact.
	h.deleteCol(tb, 0)
	if len(tb.doc.Header) != 1 || tb.notice == "" {
		t.Fatalf("last column guard failed: header=%v notice=%q", tb.doc.Header, tb.notice)
	}
	// Multiline cell edit prompt keeps real newline.
	rowID := tb.doc.Rows[0].ID
	h.startEditCell(tb, rowID, 0)
	h.promptText.Set("line1\nline2")
	h.applyPrompt()
	if got := tb.doc.Rows[0].Cells[0]; got != "line1\nline2" {
		t.Fatalf("multiline edit lost newline: %q", got)
	}
	if !strings.Contains(string(formatTable(tb)), "\"line1\nline2\"") {
		t.Fatalf("multiline cell not quoted in CSV output: %q", formatTable(tb))
	}
}

func TestTableClipboardCopyCutPasteClearWithInjection(t *testing.T) {
	_, h := tableTestApp(t)
	clip := "seed"
	h.readClipboard = func() string { return clip }
	h.writeClipboard = func(s string) error { clip = s; return nil }
	path := writeTempCSV(t, "clip.csv", "a,b\n1,2\n3,4\n")
	h.openTablePath(path)
	tb := h.activeTab()
	tb.selRows.Add(tb.doc.Rows[0].ID)
	tb.cells.Set(ui.ColumnRange{Cursor: colID(0), Anchor: colID(1)})
	got := h.copySelection(tb)
	if got != "1\t2\r\n" {
		t.Fatalf("TSV copy format wrong: %q", got)
	}
	// Paste 2x2 TSV at row 0 col 0 from fake clipboard.
	clip = "x\ty\np\tq\n"
	if err := h.pasteClipboard(tb, tb.doc.Rows[0].ID, 0); err != nil {
		t.Fatal(err)
	}
	if tb.doc.Rows[0].Cells[0] != "x" || tb.doc.Rows[1].Cells[1] != "q" {
		t.Fatalf("paste did not apply: %#v", tb.doc.Rows)
	}
	// Paste beyond last row expands rows.
	clip = "z1\tz2\nw1\tw2"
	if err := h.pasteClipboard(tb, tb.doc.Rows[1].ID, 1); err != nil {
		t.Fatal(err)
	}
	if len(tb.doc.Rows) < 3 || len(tb.doc.Header) < 3 {
		t.Fatalf("paste did not expand shape: cols=%d rows=%d", len(tb.doc.Header), len(tb.doc.Rows))
	}
	// Clear and cut.
	tb.selRows.Clear()
	tb.selRows.Add(tb.doc.Rows[0].ID)
	tb.cells.Set(ui.ColumnRange{Cursor: colID(0), Anchor: colID(0)})
	h.clearSelectedCells(tb, 0, -1)
	if tb.doc.Rows[0].Cells[0] != "" {
		t.Fatalf("clear failed: %q", tb.doc.Rows[0].Cells[0])
	}
}

func TestTableExternalConflictReloadOverwriteAndSaveAs(t *testing.T) {
	_, h := tableTestApp(t)
	path := writeTempCSV(t, "conflict.csv", "a,b\norig,1\n")
	h.openTablePath(path)
	tb := h.activeTab()
	// External modification while open.
	external := "a,b\nEXTERNAL,9\n"
	if err := os.WriteFile(path, []byte(external), 0o644); err != nil {
		t.Fatal(err)
	}
	h.commitCellSignal(tb, tb.doc.Rows[0].ID, 1, "local-edit")
	if h.saveNow(tb) {
		t.Fatal("saveNow overwrote external modification")
	}
	if tb.conflict != "modified" || tb.conflictSig.Peek() != "modified" {
		t.Fatalf("conflict not flagged: %q", tb.conflict)
	}
	if got, _ := os.ReadFile(path); string(got) != external {
		t.Fatalf("external file was modified during refused save: %q", got)
	}
	// Reload adopts external bytes and clears dirty/conflict.
	if !h.reloadFromDisk(tb) {
		t.Fatal("reloadFromDisk failed")
	}
	if tb.dirty || tb.conflict != "" || tb.doc.Rows[0].Cells[0] != "EXTERNAL" {
		t.Fatalf("reload state wrong: dirty=%v conflict=%s val=%s", tb.dirty, tb.conflict, tb.doc.Rows[0].Cells[0])
	}
	// Conflict again, then explicit Overwrite.
	_ = os.WriteFile(path, []byte("a,b\nEXT2,5\n"), 0o644)
	h.commitCellSignal(tb, tb.doc.Rows[0].ID, 1, "mine")
	_ = h.saveNow(tb)
	if !h.saveTable(tb, true) {
		t.Fatal("force overwrite failed")
	}
	if got, _ := os.ReadFile(path); !bytes.Contains(got, []byte("mine")) {
		t.Fatalf("overwrite did not write local model: %q", got)
	}
	// External deletion -> conflict deleted, Save As writes a new file.
	_ = os.Remove(path)
	h.commitCellSignal(tb, tb.doc.Rows[0].ID, 0, "after-delete")
	if h.saveNow(tb) || tb.conflict != "deleted" {
		t.Fatalf("deleted file conflict not detected: %s", tb.conflict)
	}
	newPath := filepath.Join(t.TempDir(), "saved-copy.csv")
	if !h.saveAsPath(tb, newPath) {
		t.Fatal("saveAsPath failed")
	}
	if data, err := os.ReadFile(newPath); err != nil || !bytes.Contains(data, []byte("after-delete")) {
		t.Fatalf("saveAs file missing content: %v %q", err, data)
	}
	if tb.path != filepath.Clean(newPath) || tb.dirty {
		t.Fatalf("saveAs did not rebind path or clear dirty: %s %v", tb.path, tb.dirty)
	}
}

func TestTableCloseDiscardPromptAndQuitFlush(t *testing.T) {
	a, h := tableTestApp(t)
	// Case 1: dirty clean table is flushed by beforeQuit, quit proceeds.
	p1 := writeTempCSV(t, "q1.csv", "a,b\n1,2\n")
	h.openTablePath(p1)
	tb1 := h.activeTab()
	h.commitCellSignal(tb1, tb1.doc.Rows[0].ID, 0, "QUIT_SAVE")
	e1 := &mygo.QuitEvent{}
	a.beforeQuit(e1)
	if e1.DefaultPrevented() {
		t.Fatal("beforeQuit held quit even after tables flushed")
	}
	if data, _ := os.ReadFile(p1); !bytes.Contains(data, []byte("QUIT_SAVE")) {
		t.Fatalf("beforeQuit did not flush dirty table: %q", data)
	}
	// Close clean tab works directly.
	if !h.closeTab(tb1.id, false) || len(h.tabs.Peek()) != 0 {
		t.Fatal("clean closeTab failed")
	}

	// Case 2: conflicted dirty table blocks close (asks discard prompt) and quit.
	isolateProfile(t)
	a = newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "m", Theme: "dark"})
	h = a.tables
	tt2 := ui.NewTester(a.view, 1200, 760)
	defer tt2.Close()
	tt2.Frame()
	p2 := writeTempCSV(t, "q2.csv", "a,b\norig,1\n")
	h.openTablePath(p2)
	tb2 := h.activeTab()
	_ = os.WriteFile(p2, []byte("a,b\nEXT,9\n"), 0o644)
	h.commitCellSignal(tb2, tb2.doc.Rows[0].ID, 1, "unsaved")
	if h.closeTab(tb2.id, false) {
		t.Fatal("closeTab with conflicted dirty edits closed silently")
	}
	if h.promptKind.Peek() != "discard" {
		t.Fatalf("discard prompt not shown, kind=%q", h.promptKind.Peek())
	}
	e2 := &mygo.QuitEvent{}
	a.beforeQuit(e2)
	if !e2.DefaultPrevented() {
		t.Fatal("beforeQuit allowed quit with unsaved table conflict")
	}
	// Confirm discard prompt closes tab and leaves external disk bytes alone.
	h.applyPrompt()
	if len(h.tabs.Peek()) != 0 {
		t.Fatal("discard confirmation did not close tab")
	}
	if data, _ := os.ReadFile(p2); string(data) != "a,b\nEXT,9\n" {
		t.Fatalf("discard changed disk file: %q", data)
	}
}
