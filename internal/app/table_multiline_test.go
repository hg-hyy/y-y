package app

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestTableMultilineProtectionAndDelayedClickEdit(t *testing.T) {
	a, h := tableTestApp(t)
	p := filepath.Join(t.TempDir(), "multi.csv")
	if err := os.WriteFile(p, []byte("a,b\n\"one\ntwo\",plain-1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	a.openFile(p)
	tt := ui.NewTester(a.view, 1200, 760)
	defer tt.Close()
	tt.Frame()
	if !tt.HasText("one ⏎ two") {
		t.Fatalf("multiline cell not shown with safe separator: %v", tt.Texts())
	}
	if err := tt.Click("plain-1"); err != nil {
		t.Fatal(err)
	}
	tb := h.activeTab()
	// Delayed click-to-rename path: advancing past renameDelay opens editor.
	tt.Advance(600 * time.Millisecond)
	tt.Frame()
	// Second click on already chosen cell after delay, or F2 directly edits cursor cell.
	tt.Key(0, ui.KeyF2)
	tt.Type("changed-b")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if tb.doc.Rows[0].Cells[1] != "changed-b" || tb.doc.Rows[0].Cells[0] != "one\ntwo" {
		t.Fatalf("edit corrupted adjacent multiline cell: %#v", tb.doc.Rows[0].Cells)
	}
}

func TestTableTopBarSaveAndHoverClose(t *testing.T) {
	a, h := tableTestApp(t)
	p := filepath.Join(t.TempDir(), "bar.csv")
	if err := os.WriteFile(p, []byte("H1,H2\nv1,v2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	a.openFile(p)
	tt := ui.NewTester(a.view, 1200, 760)
	defer tt.Close()
	tt.Frame()
	// The old toolbars are gone; Save sits in the top bar.
	if _, ok := tt.Find("+Row"); ok {
		t.Fatal("old +Row toolbar button is still shown")
	}
	if _, ok := tt.Find("Undo"); ok {
		t.Fatal("old Undo toolbar button is still shown")
	}
	tb := h.activeTab()
	h.insertRow(tb, true)
	tt.Frame()
	if len(tb.doc.Rows) != 2 {
		t.Fatalf("insertRow did not add a row: %d", len(tb.doc.Rows))
	}
	h.undoTable(tb)
	tt.Frame()
	if len(tb.doc.Rows) != 1 {
		t.Fatalf("undoTable did not undo row insert: %d", len(tb.doc.Rows))
	}
	h.commitCellSignal(tb, tb.doc.Rows[0].ID, 0, "saved-via-btn")
	if err := tt.Click("Save"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if tb.dirty {
		t.Fatal("top bar Save left table dirty")
	}
	data, err := os.ReadFile(p)
	if err != nil || string(data) != "H1,H2\nsaved-via-btn,v2\n" {
		t.Fatalf("saved file mismatch: %q err=%v", data, err)
	}
	// The close button shows while the pointer is over the tab.
	if _, ok := tt.Find("Close bar.csv"); ok {
		t.Fatal("close button visible before hovering the tab")
	}
	if err := tt.Hover("bar.csv"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("Close bar.csv"); err != nil {
		t.Fatalf("hover close button missing: %v", err)
	}
	tt.Frame()
	if len(h.tabs.Peek()) != 0 {
		t.Fatalf("close button did not close the tab: %d tabs", len(h.tabs.Peek()))
	}
}
