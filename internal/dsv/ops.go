package dsv

import (
	"bytes"
	"errors"
	"fmt"
	"slices"
)

var (
	ErrIndex     = errors.New("table index out of range")
	ErrOneColumn = errors.New("a table must keep at least one column")
)

func (d *Document) checkCell(r, c int) error {
	if r < 0 || r >= len(d.Rows) || c < 0 || c >= len(d.Header) {
		return ErrIndex
	}
	return nil
}

// SetCell writes one cell by underlying row and column index.
func (d *Document) SetCell(r, c int, value string) error {
	if err := d.checkCell(r, c); err != nil {
		return err
	}
	d.Rows[r].Cells[c] = value
	return nil
}

// InsertRow inserts an empty row with a fresh ID at index (0..len(Rows)).
func (d *Document) InsertRow(index int) error {
	if index < 0 || index > len(d.Rows) {
		return ErrIndex
	}
	row := Row{ID: d.NextID(), Cells: make([]string, len(d.Header))}
	d.Rows = slices.Insert(d.Rows, index, row)
	return nil
}

// DeleteRows removes the rows at the given underlying indices in one op.
func (d *Document) DeleteRows(indices []int) error {
	if len(indices) == 0 {
		return nil
	}
	drop := make(map[int]bool, len(indices))
	for _, idx := range indices {
		if idx < 0 || idx >= len(d.Rows) {
			return ErrIndex
		}
		drop[idx] = true
	}
	kept := make([]Row, 0, len(d.Rows)-len(drop))
	for i, r := range d.Rows {
		if !drop[i] {
			kept = append(kept, r)
		}
	}
	d.Rows = kept
	return nil
}

// InsertCol inserts a column with a non-colliding default name.
func (d *Document) InsertCol(index int) error {
	if index < 0 || index > len(d.Header) {
		return ErrIndex
	}
	name := d.uniqueColName(index)
	d.Header = slices.Insert(d.Header, index, name)
	for i := range d.Rows {
		d.Rows[i].Cells = slices.Insert(d.Rows[i].Cells, index, "")
	}
	return nil
}

func (d *Document) uniqueColName(index int) string {
	base := ColLabel(index)
	name := base
	for suffix := 2; ; suffix++ {
		exists := false
		for _, h := range d.Header {
			if h == name {
				exists = true
				break
			}
		}
		if !exists {
			return name
		}
		name = fmt.Sprintf("%s_%d", base, suffix)
	}
}

// DeleteCols removes columns and refuses to leave zero columns.
func (d *Document) DeleteCols(indices []int) error {
	if len(indices) == 0 {
		return nil
	}
	drop := make(map[int]bool, len(indices))
	for _, idx := range indices {
		if idx < 0 || idx >= len(d.Header) {
			return ErrIndex
		}
		drop[idx] = true
	}
	if len(d.Header)-len(drop) < 1 {
		return ErrOneColumn
	}
	newHeader := make([]string, 0, len(d.Header)-len(drop))
	for i, h := range d.Header {
		if !drop[i] {
			newHeader = append(newHeader, h)
		}
	}
	d.Header = newHeader
	for r := range d.Rows {
		cells := make([]string, 0, len(newHeader))
		for i, v := range d.Rows[r].Cells {
			if !drop[i] {
				cells = append(cells, v)
			}
		}
		d.Rows[r].Cells = cells
	}
	return nil
}

// RenameCol renames a column header.
func (d *Document) RenameCol(index int, name string) error {
	if index < 0 || index >= len(d.Header) {
		return ErrIndex
	}
	d.Header[index] = name
	return nil
}

// MoveCol moves a column from one index to another (both clamped in range).
func (d *Document) MoveCol(from, to int) error {
	if from < 0 || from >= len(d.Header) || to < 0 || to >= len(d.Header) {
		return ErrIndex
	}
	if from == to {
		return nil
	}
	h := d.Header[from]
	d.Header = slices.Delete(d.Header, from, from+1)
	d.Header = slices.Insert(d.Header, to, h)
	for r := range d.Rows {
		v := d.Rows[r].Cells[from]
		row := slices.Delete(d.Rows[r].Cells, from, from+1)
		d.Rows[r].Cells = slices.Insert(row, to, v)
	}
	return nil
}

// PasteBlock writes a rectangular block anchored at (r0, c0), expanding rows
// and columns as needed. Block must be non-empty with at least one column.
func (d *Document) PasteBlock(r0, c0 int, block [][]string) error {
	if len(block) == 0 || r0 < 0 || c0 < 0 {
		return ErrIndex
	}
	cols := 0
	for _, row := range block {
		if len(row) > cols {
			cols = len(row)
		}
	}
	if cols == 0 {
		return ErrIndex
	}
	for len(d.Header) < c0+cols {
		if err := d.InsertCol(len(d.Header)); err != nil {
			return err
		}
	}
	for len(d.Rows) < r0+len(block) {
		if err := d.InsertRow(len(d.Rows)); err != nil {
			return err
		}
	}
	for i, row := range block {
		for j := 0; j < cols; j++ {
			val := ""
			if j < len(row) {
				val = row[j]
			}
			d.Rows[r0+i].Cells[c0+j] = val
		}
	}
	return nil
}

// ClearCells empties the given (row, col) coordinates in one operation.
func (d *Document) ClearCells(cells [][2]int) error {
	for _, rc := range cells {
		if err := d.checkCell(rc[0], rc[1]); err != nil {
			return err
		}
	}
	for _, rc := range cells {
		d.Rows[rc[0]].Cells[rc[1]] = ""
	}
	return nil
}

type snap struct {
	header []string
	rows   []Row
	nextID uint64
}

func takeSnap(d *Document) snap {
	c := d.Clone()
	return snap{header: c.Header, rows: c.Rows, nextID: c.nextID}
}

func restoreSnap(d *Document, s snap) {
	d.Header = append([]string(nil), s.header...)
	d.Rows = make([]Row, len(s.rows))
	for i, r := range s.rows {
		d.Rows[i] = Row{ID: r.ID, Cells: append([]string(nil), r.Cells...)}
	}
	d.nextID = s.nextID
}

// History is a bounded snapshot undo/redo stack for one Document.
type History struct {
	undo    []snap
	redo    []snap
	limit   int
	lastTag string
}

// NewHistory creates an undo stack holding up to limit steps (default 100).
func NewHistory(limit int) *History {
	if limit <= 0 {
		limit = 100
	}
	return &History{limit: limit}
}

// CanUndo and CanRedo report stack availability.
func (h *History) CanUndo() bool { return len(h.undo) > 0 }
func (h *History) CanRedo() bool { return len(h.redo) > 0 }

// Apply clones doc, runs fn, and commits only a real change. Non-empty tag
// merges consecutive edits carrying the same tag into one undo step.
func (h *History) Apply(d *Document, tag string, fn func(*Document) error) error {
	candidate := d.Clone()
	if err := fn(candidate); err != nil {
		return err
	}
	if bytes.Equal(Format(d), Format(candidate)) {
		return nil
	}
	if tag == "" || tag != h.lastTag || len(h.undo) == 0 {
		h.undo = append(h.undo, takeSnap(d))
		if len(h.undo) > h.limit {
			h.undo = h.undo[1:]
		}
	}
	h.redo = nil
	h.lastTag = tag
	nextID := candidate.nextID
	docParts := *candidate
	*d = docParts
	d.nextID = nextID
	return nil
}

// Undo restores the previous snapshot; reports whether anything changed.
func (h *History) Undo(d *Document) bool {
	if len(h.undo) == 0 {
		return false
	}
	cur := takeSnap(d)
	prev := h.undo[len(h.undo)-1]
	h.undo = h.undo[:len(h.undo)-1]
	h.redo = append(h.redo, cur)
	restoreSnap(d, prev)
	h.lastTag = ""
	return true
}

// Redo re-applies the next redo snapshot.
func (h *History) Redo(d *Document) bool {
	if len(h.redo) == 0 {
		return false
	}
	cur := takeSnap(d)
	next := h.redo[len(h.redo)-1]
	h.redo = h.redo[:len(h.redo)-1]
	h.undo = append(h.undo, cur)
	restoreSnap(d, next)
	h.lastTag = ""
	return true
}
