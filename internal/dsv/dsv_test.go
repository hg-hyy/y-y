package dsv

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
	"testing"
)

func TestParseFormatRoundTripPreservesDialectAndBOM(t *testing.T) {
	cases := []struct {
		name  string
		ext   string
		input string
		delim byte
		nl    string
		bom   bool
	}{
		{"csv CRLF with BOM quotes and multiline", ".csv", "\xEF\xBB\xBF\"a,1\",b\r\n\"line1\r\nline2\",\"q\"\"x\"\r\n", ',', "\r\n", true},
		{"tsv LF", ".tsv", "Name\tAge\nAlice\t30\nBob\t", '\t', "\n", false},
		{"semicolon sniffed", ".csv", "a;b\n1;2\n", ';', "\n", false},
		{"tab sniffed for csv", ".csv", "a\tb\n1\t2\n", '\t', "\n", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d, err := Parse([]byte(tc.input), tc.ext)
			if err != nil {
				t.Fatalf("Parse: %v", err)
			}
			if d.Delimiter != tc.delim || d.Newline != tc.nl || d.HasBOM != tc.bom {
				t.Fatalf("dialect got delim=%q nl=%q bom=%v", d.Delimiter, d.Newline, d.HasBOM)
			}
			got := Format(d)
			if !bytes.Equal(got, []byte(tc.input)) {
				t.Fatalf("round trip mismatch:\n got %q\nwant %q", got, tc.input)
			}
		})
	}
}

func TestParseRaggedEmptyLimitsAndBadInput(t *testing.T) {
	d, err := Parse([]byte("name\nx,extra\n"), ".csv")
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Header) != 2 || d.Header[1] != "B" || d.Rows[0].Cells[1] != "extra" {
		t.Fatalf("ragged expansion wrong: %#v", d)
	}
	empty, err := Parse(nil, ".csv")
	if err != nil || len(empty.Header) != 1 || len(empty.Rows) != 0 {
		t.Fatalf("empty file should be 1 col 0 rows: %v %#v", err, empty)
	}
	badInputs := [][]byte{
		[]byte("a,b\n\"unclosed,b\n"),
		append([]byte("a,b\n"), 0, 'x'),
		[]byte{0xff, 0xfe, 'a', 0}, // GBK/UTF-16 invalid UTF-8
	}
	for i, data := range badInputs {
		if _, err := Parse(data, ".csv"); err == nil {
			t.Fatalf("bad input %d accepted", i)
		}
	}
	big := []byte("a,b\n" + strings.Repeat("x,y\n", MaxRows+1))
	if _, err := Parse(big, ".csv"); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("row limit err = %v", err)
	}
	if _, err := Parse(bytes.Repeat([]byte{'x'}, MaxBytes+1), ".csv"); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("byte limit err = %v", err)
	}
}

func TestRowsAndColumnsOpsBoundsAndIdentity(t *testing.T) {
	d, _ := Parse([]byte("A,B\nr1c1,r1c2\nr2c1,r2c2\n"), ".csv")
	id1, id2 := d.Rows[0].ID, d.Rows[1].ID
	if err := d.InsertRow(1); err != nil {
		t.Fatal(err)
	}
	newID := d.Rows[1].ID
	if newID == id1 || newID == id2 || d.RowIndex(id2) != 2 {
		t.Fatalf("row IDs not stable: %#v", d.Rows)
	}
	if err := d.DeleteRows([]int{1, 0}); err != nil {
		t.Fatal(err)
	}
	if len(d.Rows) != 1 || d.Rows[0].ID != id2 {
		t.Fatalf("DeleteRows kept wrong rows: %#v", d.Rows)
	}
	if err := d.InsertCol(1); err != nil {
		t.Fatal(err)
	}
	if len(d.Header) != 3 || len(d.Rows[0].Cells) != 3 {
		t.Fatalf("InsertCol shape wrong")
	}
	if err := d.RenameCol(1, "Kind"); err != nil || d.Header[1] != "Kind" {
		t.Fatalf("RenameCol: %v", err)
	}
	if err := d.MoveCol(2, 0); err != nil {
		t.Fatal(err)
	}
	orig := append([]string(nil), d.Header...)
	if err := d.DeleteCols([]int{0, 1, 2}); !errors.Is(err, ErrOneColumn) {
		t.Fatalf("expected ErrOneColumn, got %v", err)
	}
	if strings.Join(d.Header, "|") != strings.Join(orig, "|") {
		t.Fatal("failed DeleteCols mutated header")
	}
	if err := d.SetCell(9, 0, "bad"); !errors.Is(err, ErrIndex) {
		t.Fatalf("SetCell out of range err = %v", err)
	}
}

func TestPasteBlockExpandsRowsAndColumns(t *testing.T) {
	d, _ := Parse([]byte("A,B\n1,2\n"), ".csv")
	err := d.PasteBlock(1, 1, [][]string{{"x", "y", "z"}, {"p"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Header) != 4 || len(d.Rows) != 3 {
		t.Fatalf("paste expansion shape: header=%d rows=%d", len(d.Header), len(d.Rows))
	}
	if d.Rows[1].Cells[1] != "x" || d.Rows[1].Cells[3] != "z" || d.Rows[2].Cells[2] != "" {
		t.Fatalf("paste content wrong: %#v", d.Rows)
	}
}

func TestHistoryUndoRedoMergingAndFailedOps(t *testing.T) {
	d, _ := Parse([]byte("A,B\none,two\nthree,four\n"), ".csv")
	h := NewHistory(100)
	// Two consecutive edits to same cell with same tag merge to one step.
	_ = h.Apply(d, "cell:1:0", func(c *Document) error { return c.SetCell(0, 0, "ONE") })
	_ = h.Apply(d, "cell:1:0", func(c *Document) error { return c.SetCell(0, 0, "ONE!") })
	if d.Rows[0].Cells[0] != "ONE!" {
		t.Fatal("edit missing")
	}
	if !h.Undo(d) || d.Rows[0].Cells[0] != "one" || h.CanUndo() {
		t.Fatalf("merged undo failed: got %q canUndo=%v", d.Rows[0].Cells[0], h.CanUndo())
	}
	if !h.Redo(d) || d.Rows[0].Cells[0] != "ONE!" {
		t.Fatalf("redo failed: %q", d.Rows[0].Cells[0])
	}
	// Different tag creates separate undo step.
	_ = h.Apply(d, "insert-col", func(c *Document) error { return c.InsertCol(0) })
	if !h.Undo(d) || len(d.Header) != 2 || d.Rows[0].Cells[0] != "ONE!" {
		t.Fatalf("second undo failed: header=%v row=%v", d.Header, d.Rows[0])
	}
	// Failed op leaves document and stack untouched.
	undoBefore, redoBefore := len(h.undo), len(h.redo)
	err := h.Apply(d, "bad", func(c *Document) error { _ = c.SetCell(0, 0, "MUT"); return errors.New("no") })
	if err == nil || d.Rows[0].Cells[0] != "ONE!" || len(h.undo) != undoBefore || len(h.redo) != redoBefore {
		t.Fatalf("failed op leaked changes")
	}
	// No-op does not push history.
	undoLen := len(h.undo)
	_ = h.Apply(d, "noop", func(c *Document) error { return c.SetCell(0, 0, "ONE!") })
	if len(h.undo) != undoLen {
		t.Fatal("no-op pushed undo")
	}
	// 120 changes capped at 100 undo steps, row IDs preserved through undo.
	baseID := d.Rows[0].ID
	for i := 0; i < 120; i++ {
		val := fmt.Sprintf("v%d", i)
		_ = h.Apply(d, "", func(c *Document) error { return c.SetCell(0, 0, val) })
	}
	for h.Undo(d) {
	}
	if d.Rows[0].ID != baseID || d.Rows[0].Cells[0] != "v19" || h.CanUndo() {
		t.Fatalf("120 edits with 100-step cap should undo down to v19 with row ID intact, got %q (canUndo=%v)", d.Rows[0].Cells[0], h.CanUndo())
	}
}
