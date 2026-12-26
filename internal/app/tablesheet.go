// Read-only .xlsx sheets in the table panel: a workbook parsed by
// internal/xlsx becomes a table tab whose cells are shown and never saved.
package app

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"

	"yy/internal/dsv"
	"yy/internal/xlsx"
)

// errReadOnlyTable refuses an edit that reached the model of a read-only tab.
var errReadOnlyTable = errors.New("the table is read-only")

// sheetDoc turns one worksheet into the table model the panel shows: the
// columns are named as a spreadsheet names them (A, B, ... Z, AA, ...), and
// every sheet row is a row, the first one included, so row numbers match the
// workbook's own. The grid adds blank columns and rows out to the sheet's
// default extent for display.
func sheetDoc(sheet xlsx.Sheet) *dsv.Document {
	doc := &dsv.Document{Delimiter: ',', Newline: "\n"}
	cols := 0
	for _, r := range sheet.Rows {
		if len(r) > cols {
			cols = len(r)
		}
	}
	if cols == 0 {
		cols = 1
	}
	doc.Header = make([]string, cols)
	for i := range doc.Header {
		doc.Header[i] = sheetColName(i)
	}
	for i, r := range sheet.Rows {
		cells := make([]string, cols)
		copy(cells, r)
		doc.Rows = append(doc.Rows, dsv.Row{ID: uint64(i + 1), Cells: cells})
	}
	return doc
}

// sheetColName is the name of the spreadsheet column at index i: A to Z,
// then AA, AB, and so on.
func sheetColName(i int) string {
	name := ""
	for n := i + 1; n > 0; n = (n - 1) / 26 {
		name = string(rune('A'+(n-1)%26)) + name
	}
	return name
}

// openXlsxPath reads an .xlsx workbook and opens (or focuses) its read-only
// tab. It returns false without touching existing state when the file is not
// a readable workbook or exceeds the preview limits.
func (h *tableHub) openXlsxPath(path string) bool {
	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		h.toast(tr("Could not read workbook", "无法读取工作簿"))
		return false
	}
	if info.Size() > xlsx.MaxBytes {
		h.toastXlsxTooLarge(filepath.Base(path))
		return false
	}
	data, err := os.ReadFile(path)
	if err != nil {
		h.toast(tr("Could not read file: ", "无法读取文件：") + err.Error())
		return false
	}
	return h.openXlsxBytes(path, data, info)
}

func (h *tableHub) openXlsxBytes(path string, data []byte, info os.FileInfo) bool {
	if idx := h.samePathIndex(path); idx >= 0 {
		h.focusTab(h.tabs.Peek()[idx])
		return true
	}
	book, err := xlsx.Open(data)
	if err != nil {
		if errors.Is(err, xlsx.ErrTooLarge) {
			h.toastXlsxTooLarge(filepath.Base(path))
		} else {
			h.toast(filepath.Base(path) + tr(" is not a readable Excel workbook; open it in a desktop spreadsheet app", " 不是可读取的 Excel 工作簿；请用系统表格程序打开"))
		}
		return false
	}
	h.nextID++
	t := &tableTab{
		id: h.nextID, path: filepath.Clean(path), readOnly: true, book: book,
		hist: newTableHistory(), sort: ui.NewSignal(ui.SortOrder{}),
		rev: ui.NewSignal(0), layout: ui.NewSignalFunc(ui.TableLayout{}, ui.TableLayout.Equal),
		selRows:   ui.NewSet[uint64](),
		cells:     ui.NewSignal(ui.ColumnRange{Cursor: colID(0), Anchor: colID(0)}),
		cellSlots: map[cellKey]*cellSlot{},
	}
	t.dirtySig = ui.NewSignal(false)
	t.conflictSig = ui.NewSignal("")
	t.doc = sheetDoc(book.Sheets[0])
	t.rowsSig = ui.NewSignalFunc(sortedRowIDs(t, ui.SortOrder{}), func(a, b []uint64) bool { return slices.Equal(a, b) })
	t.stamp = makeStamp(data, info)
	h.publishTabs(append(append([]*tableTab(nil), h.tabs.Peek()...), t))
	h.focusTab(t)
	return true
}

func (h *tableHub) toastXlsxTooLarge(name string) {
	h.toast(name + tr(" exceeds the workbook preview limit (32 MiB or too many cells); open it in a desktop spreadsheet app",
		" 超过工作簿预览上限（32 MiB 或单元格过多）；请用系统表格程序打开"))
}

// switchSheet shows sheet i of a read-only workbook tab.
func (h *tableHub) switchSheet(t *tableTab, i int) bool {
	if t == nil || !t.readOnly || t.book == nil || i < 0 || i >= len(t.book.Sheets) || i == t.sheet {
		return false
	}
	t.sheet = i
	t.doc = sheetDoc(t.book.Sheets[i])
	t.cellSlots = map[cellKey]*cellSlot{}
	t.selRows.Clear()
	t.sort.Set(ui.SortOrder{})
	t.cells.Set(ui.ColumnRange{Cursor: colID(0), Anchor: colID(0)})
	refreshTableRows(t)
	t.rev.Set(t.rev.Peek() + 1)
	return true
}

// copyColumn writes every value of column c to the clipboard, one per line,
// for the read-only grid's header menu.
func (h *tableHub) copyColumn(t *tableTab, c int) {
	if c < 0 || c >= len(t.doc.Header) {
		return
	}
	var b strings.Builder
	for i, r := range t.doc.Rows {
		if i > 0 {
			b.WriteString("\r\n")
		}
		if c < len(r.Cells) {
			b.WriteString(r.Cells[c])
		}
	}
	if err := h.writeClipboard(b.String()); err != nil {
		h.toast(tr("Could not write clipboard", "无法写入剪贴板"))
	}
}
