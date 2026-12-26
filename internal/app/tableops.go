package app

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"strings"

	"yy/internal/dsv"
)

func (h *tableHub) markEdited(t *tableTab) {
	if t.readOnly {
		return
	}
	t.setDirty(true)
	h.scheduleSave(t)
}

func (h *tableHub) afterStructuralChange(t *tableTab) {
	if t.readOnly {
		return
	}
	t.setDirty(true)
	t.syncSlots()
	refreshTableRows(t)
	t.rev.Set(t.rev.Peek() + 1)
	h.scheduleSave(t)
}

// commitCellSignal writes back an EditableText commit when it differs from
// the model. The equality guard also ignores Watch's initial and sync calls.
func (h *tableHub) commitCellSignal(t *tableTab, rowID uint64, col int, v string) {
	if t.readOnly {
		return
	}
	ri := t.doc.RowIndex(rowID)
	if ri < 0 || col < 0 || col >= len(t.doc.Header) {
		return
	}
	if t.doc.Rows[ri].Cells[col] == v {
		return
	}
	err := t.hist.Apply(t.doc, fmt.Sprintf("cell:%d:%d", rowID, col), func(c *dsv.Document) error {
		return c.SetCell(ri, col, v)
	})
	if err == nil {
		h.markEdited(t)
	}
}

func (h *tableHub) undoTable(t *tableTab) {
	if t.readOnly {
		return
	}
	if t.hist.Undo(t.doc) {
		t.setDirty(true)
		t.syncSlots()
		refreshTableRows(t)
		t.rev.Set(t.rev.Peek() + 1)
		h.scheduleSave(t)
	}
}

func (h *tableHub) redoTable(t *tableTab) {
	if t.readOnly {
		return
	}
	if t.hist.Redo(t.doc) {
		t.setDirty(true)
		t.syncSlots()
		refreshTableRows(t)
		t.rev.Set(t.rev.Peek() + 1)
		h.scheduleSave(t)
	}
}

func (t *tableTab) cursorCol() int {
	c := parseColID(t.cells.Peek().Cursor)
	if c < 0 || c >= len(t.doc.Header) {
		return 0
	}
	return c
}

func selectedRowIndices(t *tableTab, fallbackID uint64) []int {
	ids := t.selRows.PeekKeys()
	set := make(map[uint64]bool, len(ids))
	for _, id := range ids {
		set[id] = true
	}
	var out []int
	// Preserve current view order so copy matches what is on screen.
	for _, id := range t.rowsSig.Peek() {
		if set[id] {
			ri := t.doc.RowIndex(id)
			if ri >= 0 {
				out = append(out, ri)
			}
		}
	}
	if len(out) == 0 && fallbackID != 0 {
		if ri := t.doc.RowIndex(fallbackID); ri >= 0 {
			out = append(out, ri)
		}
	}
	if len(out) == 0 && len(t.doc.Rows) > 0 {
		out = []int{0}
	}
	return out
}

func (t *tableTab) colBounds() (int, int) {
	cCur := parseColID(t.cells.Peek().Cursor)
	cAnc := parseColID(t.cells.Peek().Anchor)
	if t.cells.Peek().All {
		return 0, len(t.doc.Header) - 1
	}
	if cCur < 0 || cCur >= len(t.doc.Header) {
		cCur = 0
	}
	if cAnc < 0 || cAnc >= len(t.doc.Header) {
		cAnc = cCur
	}
	return min(cCur, cAnc), max(cCur, cAnc)
}

func (h *tableHub) insertRow(t *tableTab, below bool) {
	if t.readOnly {
		return
	}
	anchor := 0
	if inds := selectedRowIndices(t, 0); len(inds) > 0 {
		anchor = inds[0]
	}
	pos := anchor
	if below {
		pos = anchor + 1
	}
	err := t.hist.Apply(t.doc, "", func(c *dsv.Document) error { return c.InsertRow(pos) })
	if err != nil {
		t.notice = err.Error()
		return
	}
	h.afterStructuralChange(t)
}

func (h *tableHub) deleteRows(t *tableTab, indices []int) {
	if t.readOnly {
		return
	}
	if len(indices) == 0 {
		indices = selectedRowIndices(t, 0)
	}
	if len(indices) == 0 {
		return
	}
	err := t.hist.Apply(t.doc, "", func(c *dsv.Document) error { return c.DeleteRows(indices) })
	if err != nil {
		t.notice = err.Error()
		return
	}
	t.selRows.Clear()
	h.afterStructuralChange(t)
}

func (h *tableHub) insertCol(t *tableTab, pos int) {
	if t.readOnly {
		return
	}
	err := t.hist.Apply(t.doc, "", func(c *dsv.Document) error { return c.InsertCol(pos) })
	if err != nil {
		t.notice = err.Error()
		return
	}
	h.afterStructuralChange(t)
}

func (h *tableHub) deleteCol(t *tableTab, col int) {
	if t.readOnly {
		return
	}
	err := t.hist.Apply(t.doc, "", func(c *dsv.Document) error { return c.DeleteCols([]int{col}) })
	if err != nil {
		t.notice = err.Error()
		h.toast(err.Error())
		return
	}
	h.afterStructuralChange(t)
}

func (h *tableHub) startRenameCol(t *tableTab, col int) {
	if t.readOnly || col < 0 || col >= len(t.doc.Header) {
		return
	}
	h.promptTarget = promptTarget{col: col, tabID: t.id}
	h.promptText.Set(t.doc.Header[col])
	h.promptTitle.Set(tr("Rename column", "重命名列"))
	h.promptKind.Set("rename")
}

func (h *tableHub) startEditCell(t *tableTab, rowID uint64, col int) {
	if t.readOnly {
		return
	}
	ri := t.doc.RowIndex(rowID)
	if ri < 0 || col < 0 || col >= len(t.doc.Header) {
		return
	}
	h.promptTarget = promptTarget{col: col, rowID: rowID, tabID: t.id}
	h.promptText.Set(t.doc.Rows[ri].Cells[col])
	h.promptTitle.Set(tr("Edit cell (multiline supported)", "编辑单元格（支持多行）"))
	h.promptKind.Set("cell")
}

func (h *tableHub) cancelPrompt() { h.promptKind.Set("") }

func (h *tableHub) applyPrompt() {
	kind := h.promptKind.Peek()
	if kind == "discard" {
		id := h.closeTarget
		h.promptKind.Set("")
		h.closeTab(id, true)
		return
	}
	t := h.findTab(h.promptTarget.tabID)
	if t == nil || t.readOnly {
		h.promptKind.Set("")
		return
	}
	target := h.promptTarget
	text := h.promptText.Peek()
	var err error
	switch kind {
	case "rename":
		err = t.hist.Apply(t.doc, "", func(c *dsv.Document) error { return c.RenameCol(target.col, text) })
	case "cell":
		ri := t.doc.RowIndex(target.rowID)
		if ri >= 0 {
			err = t.hist.Apply(t.doc, "", func(c *dsv.Document) error { return c.SetCell(ri, target.col, text) })
		}
	}
	if err != nil {
		t.notice = err.Error()
		return
	}
	h.promptKind.Set("")
	h.afterStructuralChange(t)
}

// buildTSV serializes a rectangular block with tabs and CRLF row endings.
func buildTSV(d *dsv.Document, rowIdxs []int, c1, c2 int) string {
	if len(rowIdxs) == 0 || c2 < c1 {
		return ""
	}
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	w.Comma = '\t'
	w.UseCRLF = true
	for _, ri := range rowIdxs {
		if ri < 0 || ri >= len(d.Rows) {
			continue
		}
		row := make([]string, 0, c2-c1+1)
		for c := c1; c <= c2; c++ {
			row = append(row, d.Rows[ri].Cells[c])
		}
		_ = w.Write(row)
	}
	w.Flush()
	return buf.String()
}

func parseClipboardBlock(text string) ([][]string, error) {
	trimmed := strings.TrimSuffix(text, "\n")
	trimmed = strings.TrimSuffix(trimmed, "\r")
	if trimmed == "" {
		return nil, errors.New("clipboard has no text")
	}
	readWith := func(delim rune) ([][]string, error) {
		r := csv.NewReader(strings.NewReader(trimmed))
		r.Comma = delim
		r.FieldsPerRecord = -1
		return r.ReadAll()
	}
	if strings.Contains(trimmed, "\t") {
		if rows, err := readWith('\t'); err == nil && len(rows) > 0 {
			return rows, nil
		}
	}
	if strings.Contains(trimmed, ",") {
		if rows, err := readWith(','); err == nil && len(rows) > 0 {
			return rows, nil
		}
	}
	return [][]string{{trimmed}}, nil
}

func (h *tableHub) copySelection(t *tableTab) string {
	rows := selectedRowIndices(t, h.promptTarget.rowID)
	c1, c2 := t.colBounds()
	out := buildTSV(t.doc, rows, c1, c2)
	if out != "" {
		if err := h.writeClipboard(out); err != nil {
			h.toast(tr("Could not write clipboard", "无法写入剪贴板"))
			return ""
		}
		h.toast(fmt.Sprintf(tr("Copied %d x %d cells", "已复制 %d × %d 个单元格"), len(rows), c2-c1+1))
	}
	return out
}

func (h *tableHub) clearSelectedCells(t *tableTab, rowID uint64, col int) {
	if t.readOnly {
		return
	}
	rows := selectedRowIndices(t, rowID)
	c1, c2 := t.colBounds()
	if col >= 0 {
		c1, c2 = col, col
	}
	var coords [][2]int
	for _, ri := range rows {
		for c := c1; c <= c2; c++ {
			coords = append(coords, [2]int{ri, c})
		}
	}
	err := t.hist.Apply(t.doc, "", func(c *dsv.Document) error { return c.ClearCells(coords) })
	if err == nil {
		h.afterStructuralChange(t)
	}
}

func (h *tableHub) cutSelection(t *tableTab) {
	if t.readOnly {
		return
	}
	out := h.copySelection(t)
	if out == "" {
		return
	}
	h.clearSelectedCells(t, 0, -1)
}

func (h *tableHub) pasteClipboard(t *tableTab, anchorRowID uint64, col int) error {
	if t.readOnly {
		return errReadOnlyTable
	}
	text := h.readClipboard()
	block, err := parseClipboardBlock(text)
	if err != nil {
		h.toast(err.Error())
		return err
	}
	ri := -1
	if anchorRowID != 0 {
		ri = t.doc.RowIndex(anchorRowID)
	}
	if ri < 0 {
		if inds := selectedRowIndices(t, 0); len(inds) > 0 {
			ri = inds[0]
		} else {
			ri = 0
		}
	}
	if col < 0 || col >= len(t.doc.Header) {
		col = t.cursorCol()
	}
	err = t.hist.Apply(t.doc, "", func(c *dsv.Document) error {
		return c.PasteBlock(ri, col, block)
	})
	if err != nil {
		return err
	}
	h.afterStructuralChange(t)
	return nil
}
