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

// xlsxFailure says why reading a workbook did not open a tab.
type xlsxFailure int

const (
	xlsxOK xlsxFailure = iota
	xlsxUnreadable
	xlsxTooLarge
	xlsxReadFailed
	xlsxNotWorkbook
)

// xlsxParseResult is one workbook read off the window's thread: the bytes,
// the parsed book, or which failure message to show on landing.
type xlsxParseResult struct {
	path    string
	data    []byte
	info    os.FileInfo
	book    *xlsx.Book
	failure xlsxFailure
	err     error
}

// parseXlsxPath reads and parses a workbook without touching the window's
// thread: stat, size limit, read and the zip/xml parse all happen here, so
// opening a large workbook never holds a frame. It uses the readFile and
// statFile hooks so tests can make the read slow.
func parseXlsxPath(path string) xlsxParseResult {
	res := xlsxParseResult{path: path}
	info, err := statFile(path)
	if err != nil || info.IsDir() {
		res.failure = xlsxUnreadable
		return res
	}
	if info.Size() > xlsx.MaxBytes {
		res.failure = xlsxTooLarge
		return res
	}
	res.info = info
	data, err := readFile(path)
	if err != nil {
		res.failure = xlsxReadFailed
		res.err = err
		return res
	}
	res.data = data
	book, err := xlsx.Open(data)
	if err != nil {
		if errors.Is(err, xlsx.ErrTooLarge) {
			res.failure = xlsxTooLarge
		} else {
			res.failure = xlsxNotWorkbook
		}
		return res
	}
	res.book = book
	return res
}

// landXlsx shows a parsed workbook's read-only tab, or its failure toast, on
// the window's thread. It returns whether a workbook is open for the path
// (newly opened or already on show).
func (h *tableHub) landXlsx(res xlsxParseResult) bool {
	switch res.failure {
	case xlsxUnreadable:
		h.toast(tr("Could not read workbook", "无法读取工作簿"))
		return false
	case xlsxTooLarge:
		h.toastXlsxTooLarge(filepath.Base(res.path))
		return false
	case xlsxReadFailed:
		h.toast(tr("Could not read file: ", "无法读取文件：") + res.err.Error())
		return false
	case xlsxNotWorkbook:
		h.toast(filepath.Base(res.path) + tr(" is not a readable Excel workbook; open it in a desktop spreadsheet app", " 不是可读取的 Excel 工作簿；请用系统表格程序打开"))
		return false
	}
	if idx := h.samePathIndex(res.path); idx >= 0 {
		h.focusTab(h.tabs.Peek()[idx])
		return true
	}
	h.nextID++
	t := &tableTab{
		id: h.nextID, path: filepath.Clean(res.path), readOnly: true, book: res.book,
		hist: newTableHistory(),
		rev:  ui.NewSignal(0), layout: ui.NewSignalFunc(ui.TableLayout{}, ui.TableLayout.Equal),
		selRows:   ui.NewSet[uint64](),
		cells:     ui.NewSignal(ui.ColumnRange{Cursor: colID(0), Anchor: colID(0)}),
		cellSlots: map[cellKey]*cellSlot{},
	}
	t.dirtySig = ui.NewSignal(false)
	t.conflictSig = ui.NewSignal("")
	t.doc = sheetDoc(res.book.Sheets[0])
	t.rowsSig = ui.NewSignalFunc(gridRowIDs(t), func(a, b []uint64) bool { return slices.Equal(a, b) })
	t.stamp = makeStamp(res.data, res.info)
	h.publishTabs(append(append([]*tableTab(nil), h.tabs.Peek()...), t))
	h.focusTab(t)
	return true
}

// openXlsxBytes parses workbook bytes already in memory on the calling
// thread and opens (or focuses) its read-only tab; it is the synchronous
// companion of landXlsx for openTableBytes.
func (h *tableHub) openXlsxBytes(path string, data []byte, info os.FileInfo) bool {
	res := xlsxParseResult{path: path, data: data, info: info}
	book, err := xlsx.Open(data)
	if err != nil {
		if errors.Is(err, xlsx.ErrTooLarge) {
			res.failure = xlsxTooLarge
		} else {
			res.failure = xlsxNotWorkbook
		}
	} else {
		res.book = book
	}
	return h.landXlsx(res)
}

// openXlsxPath reads an .xlsx workbook on the calling thread and opens (or
// focuses) its read-only tab. It is the synchronous form for the headless
// smoke command and tests; the window opens workbooks through
// requestXlsxPath instead. It returns false without touching existing state
// when the file is not a readable workbook or exceeds the preview limits.
func (h *tableHub) openXlsxPath(path string) bool {
	return h.landXlsx(parseXlsxPath(path))
}

// requestXlsxPath reads and parses a workbook off the window's thread and
// opens (or focuses) its read-only tab once the read lands. A workbook
// already on show is focused at once; a newer request drops an older one
// still reading.
func (h *tableHub) requestXlsxPath(path string) {
	if idx := h.samePathIndex(path); idx >= 0 {
		h.focusTab(h.tabs.Peek()[idx])
		return
	}
	h.xlsxSeq++
	seq := h.xlsxSeq
	h.pending++
	go func() {
		res := parseXlsxPath(path)
		h.app.post(func() {
			if seq == h.xlsxSeq {
				h.landXlsx(res)
			}
			h.pending--
		})
	}()
}

// requestTablePath reads a CSV/TSV or xlsx picked in the table panel off the
// window's thread and opens its tab when the read lands. The synchronous
// openTablePath stays for the headless smoke command and tests.
func (h *tableHub) requestTablePath(path string) {
	if xlsx.IsSheetFile(path) {
		h.requestXlsxPath(path)
		return
	}
	h.pending++
	go func() {
		info, err := statFile(path)
		var data []byte
		failure := ""
		switch {
		case err != nil || info.IsDir():
			failure = tr("Could not read table file", "无法读取表格文件")
		case info.Size() > dsv.MaxBytes:
			failure = filepath.Base(path) + tr(" exceeds the 2 MiB table limit", " 超过 2 MiB 表格上限")
		default:
			data, err = readFile(path)
			if err != nil {
				failure = tr("Could not read file: ", "无法读取文件：") + err.Error()
			}
		}
		h.app.post(func() {
			if failure != "" {
				h.toast(failure)
			} else {
				h.openTableBytes(path, data, info)
			}
			h.pending--
		})
	}()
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
