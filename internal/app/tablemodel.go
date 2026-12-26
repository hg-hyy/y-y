package app

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"yy/internal/dsv"
	"yy/internal/xlsx"
)

type cellKey struct {
	rowID uint64
	col   int
}

type cellSlot struct {
	sig   *ui.Signal[string]
	rowID uint64
	col   int
}

type tableTab struct {
	id          uint64
	path        string
	readOnly    bool
	book        *xlsx.Book // read-only .xlsx workbook; nil for CSV/TSV
	sheet       int        // sheet on show of book
	doc         *dsv.Document
	hist        *dsv.History
	stamp       diskStamp
	dirty       bool
	conflict    string // "", "modified", "deleted"
	dirtySig    *ui.Signal[bool]
	conflictSig *ui.Signal[string]
	notice      string
	saving      bool
	timer       *time.Timer
	saveGen     uint64
	sort        *ui.Signal[ui.SortOrder]
	rowsSig     *ui.Signal[[]uint64]
	rev         *ui.Signal[int]
	layout      *ui.Signal[ui.TableLayout]
	selRows     *ui.Set[uint64]
	cells       *ui.Signal[ui.ColumnRange]
	cellSlots   map[cellKey]*cellSlot
}

type promptTarget struct {
	col   int
	rowID uint64
	tabID uint64
}

type tableHub struct {
	app            *app
	tabs           *ui.Signal[[]*tableTab]
	active         *ui.Signal[uint64]
	nextID         uint64
	promptKind     *ui.Signal[string] // "", "rename", "cell", "discard"
	promptText     *ui.Signal[string]
	promptTitle    *ui.Signal[string]
	promptTarget   promptTarget
	closeTarget    uint64
	hoverTab       *ui.Signal[uint64]
	readClipboard  func() string
	writeClipboard func(string) error
}

func newTableHub(a *app) *tableHub {
	h := &tableHub{
		app:         a,
		tabs:        ui.NewSignalFunc[[]*tableTab](nil, nil),
		active:      ui.NewSignal(uint64(0)),
		hoverTab:    ui.NewSignal(uint64(0)),
		promptKind:  ui.NewSignal(""),
		promptText:  ui.NewSignal(""),
		promptTitle: ui.NewSignal(""),
	}
	h.readClipboard = func() string { return mygo.Clipboard.ReadText() }
	h.writeClipboard = func(s string) error {
		if a.c != nil {
			a.c.WriteClipboard(s)
			return nil
		}
		mygo.Clipboard.WriteText(s)
		return nil
	}
	return h
}

func (h *tableHub) findTab(id uint64) *tableTab {
	for _, t := range h.tabs.Peek() {
		if t.id == id {
			return t
		}
	}
	return nil
}

func (h *tableHub) activeTab() *tableTab {
	id := h.active.Peek()
	if id == 0 {
		return nil
	}
	return h.findTab(id)
}

// activeTabTracked is activeTab reading the signals with Get, so a Show or
// For built around it runs again when the active table or the tab list
// changes: without the reads tracked, a table opened into the showing panel
// left the empty state in place until a tab switch rebuilt the panel.
func (h *tableHub) activeTabTracked() *tableTab {
	id := h.active.Get()
	if id == 0 {
		return nil
	}
	for _, t := range h.tabs.Get() {
		if t.id == id {
			return t
		}
	}
	return nil
}

func (h *tableHub) samePathIndex(path string) int {
	clean := filepath.Clean(path)
	for i, t := range h.tabs.Peek() {
		p := filepath.Clean(t.path)
		if p == clean || (runtime.GOOS == "windows" && strings.EqualFold(p, clean)) {
			return i
		}
	}
	return -1
}

func (h *tableHub) publishTabs(list []*tableTab) {
	h.tabs.Set(list)
}

func (h *tableHub) focusTab(t *tableTab) {
	h.active.Set(t.id)
	if h.app.panel != nil {
		h.app.panel.Set(true)
	}
	if h.app.panelTab != nil {
		h.app.panelTab.Set(tabTable)
	}
}

// openTablePath reads a CSV/TSV file from disk and opens (or focuses) its tab.
// An .xlsx path goes to the read-only workbook opener instead.
// It returns false without touching existing state when the file is invalid.
func (h *tableHub) openTablePath(path string) bool {
	if xlsx.IsSheetFile(path) {
		return h.openXlsxPath(path)
	}
	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		h.toast(tr("Could not read table file", "无法读取表格文件"))
		return false
	}
	if info.Size() > dsv.MaxBytes {
		h.toast(filepath.Base(path) + tr(" exceeds the 2 MiB table limit", " 超过 2 MiB 表格上限"))
		return false
	}
	data, err := os.ReadFile(path)
	if err != nil {
		h.toast(tr("Could not read file: ", "无法读取文件：") + err.Error())
		return false
	}
	return h.openTableBytes(path, data, info)
}

func (h *tableHub) openTableBytes(path string, data []byte, info os.FileInfo) bool {
	if xlsx.IsSheetFile(path) {
		return h.openXlsxBytes(path, data, info)
	}
	if idx := h.samePathIndex(path); idx >= 0 {
		t := h.tabs.Peek()[idx]
		h.focusTab(t)
		return true
	}
	doc, err := dsv.Parse(data, strings.ToLower(filepath.Ext(path)))
	if err != nil {
		h.toast(filepath.Base(path) + tr(": ", "：") + err.Error() + tr("; opening as text instead", "；改用文本编辑器打开"))
		return false
	}
	h.nextID++
	t := &tableTab{
		id: h.nextID, path: filepath.Clean(path), doc: doc,
		hist: newTableHistory(), sort: ui.NewSignal(ui.SortOrder{}),
		rev: ui.NewSignal(0), layout: ui.NewSignalFunc(ui.TableLayout{}, ui.TableLayout.Equal), selRows: ui.NewSet[uint64](),
		cells:     ui.NewSignal(ui.ColumnRange{Cursor: colID(0), Anchor: colID(0)}),
		cellSlots: map[cellKey]*cellSlot{},
	}
	t.dirtySig = ui.NewSignal(false)
	t.conflictSig = ui.NewSignal("")
	t.rowsSig = ui.NewSignalFunc(sortedRowIDs(t, ui.SortOrder{}), func(a, b []uint64) bool { return slices.Equal(a, b) })
	if info != nil {
		t.stamp = makeStamp(data, info)
	} else {
		t.stamp = makeStamp(data, nil)
	}
	list := append(append([]*tableTab(nil), h.tabs.Peek()...), t)
	h.publishTabs(list)
	h.focusTab(t)
	return true
}

func (h *tableHub) toast(msg string) {
	if h.app.c != nil {
		h.app.c.Toast(msg)
	}
}

func (h *tableHub) openDialog() {
	win := h.app.win
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Title: tr("Open table", "打开表格"), Parent: win,
			Filters: []mygo.FileFilter{{Name: "CSV/TSV/XLSX", Extensions: []string{"csv", "tsv", "xlsx"}}},
		})
		if err != nil || len(paths) == 0 {
			return
		}
		h.app.post(func() { h.openTablePath(paths[0]) })
	}()
}

// closeTab closes a table tab. Unsaved tabs must first be saved or discarded.
func (h *tableHub) closeTab(id uint64, discard bool) bool {
	idx := -1
	var target *tableTab
	for i, t := range h.tabs.Peek() {
		if t.id == id {
			idx, target = i, t
			break
		}
	}
	if idx < 0 {
		return false
	}
	if target.timer != nil {
		target.timer.Stop()
	}
	if !target.readOnly && target.dirty && !discard {
		if target.conflict != "" || !h.saveNow(target) {
			h.promptTarget = promptTarget{tabID: id}
			h.closeTarget = id
			h.promptKind.Set("discard")
			h.promptTitle.Set(tr("Unsaved changes — close without saving?", "有未保存改动，放弃并关闭？"))
			return false
		}
	}
	list := append([]*tableTab(nil), h.tabs.Peek()[:idx]...)
	list = append(list, h.tabs.Peek()[idx+1:]...)
	h.publishTabs(list)
	if target.timer != nil {
		target.timer.Stop()
	}
	if h.hoverTab.Peek() == id {
		h.hoverTab.Set(0)
	}
	if h.active.Peek() == id {
		if len(list) > 0 {
			next := list[min(idx, len(list)-1)]
			h.active.Set(next.id)
		} else {
			h.active.Set(0)
		}
	}
	if h.promptTarget.tabID == id {
		h.promptKind.Set("")
	}
	return true
}

func colID(col int) string { return "col-" + strconv.Itoa(col) }

func parseColID(id string) int {
	if !strings.HasPrefix(id, "col-") {
		return -1
	}
	n, err := strconv.Atoi(strings.TrimPrefix(id, "col-"))
	if err != nil || n < 0 {
		return -1
	}
	return n
}

// sortedRowIDs returns row IDs in view order for the current sort setting.
// A read-only sheet gets blank filler rows out to the grid's default height
// after its own rows, so the grid reads as a full sheet; filler IDs sit far
// above any row ID a document hands out.
func sortedRowIDs(t *tableTab, s ui.SortOrder) []uint64 {
	ids := make([]uint64, len(t.doc.Rows))
	for i, r := range t.doc.Rows {
		ids[i] = r.ID
	}
	c := parseColID(s.Column)
	if c >= 0 && c < len(t.doc.Header) {
		idxs := make([]int, len(t.doc.Rows))
		for i := range t.doc.Rows {
			idxs[i] = i
		}
		sort.SliceStable(idxs, func(i, j int) bool {
			a := t.doc.Rows[idxs[i]].Cells[c]
			b := t.doc.Rows[idxs[j]].Cells[c]
			if s.Descending {
				return a > b
			}
			return a < b
		})
		for i, idx := range idxs {
			ids[i] = t.doc.Rows[idx].ID
		}
	}
	if t.readOnly && len(ids) < gridMinRows {
		real := len(t.doc.Rows)
		for k := len(ids); k < gridMinRows; k++ {
			ids = append(ids, fillerRowBase+uint64(k-real))
		}
	}
	return ids
}

func (t *tableTab) slot(rowID uint64, col int) *cellSlot {
	key := cellKey{rowID: rowID, col: col}
	if s, ok := t.cellSlots[key]; ok {
		return s
	}
	ri := t.doc.RowIndex(rowID)
	val := ""
	if ri >= 0 && col >= 0 && col < len(t.doc.Rows[ri].Cells) {
		val = t.doc.Rows[ri].Cells[col]
	}
	s := &cellSlot{sig: ui.NewSignal(val), rowID: rowID, col: col}
	t.cellSlots[key] = s
	return s
}

// syncSlots aligns cached signals with model state (used after undo/redo/load).
func (t *tableTab) syncSlots() {
	for key, slot := range t.cellSlots {
		ri := t.doc.RowIndex(key.rowID)
		if ri < 0 || key.col >= len(t.doc.Header) {
			delete(t.cellSlots, key)
			continue
		}
		v := t.doc.Rows[ri].Cells[key.col]
		if slot.sig.Peek() != v {
			slot.sig.Set(v)
		}
	}
	if c := t.cells.Peek().Cursor; parseColID(c) >= len(t.doc.Header) {
		last := colID(max(0, len(t.doc.Header)-1))
		t.cells.Set(ui.ColumnRange{Cursor: last, Anchor: last})
	}
}

func formatTable(t *tableTab) []byte { return dsv.Format(t.doc) }

func refreshTableRows(t *tableTab) {
	t.rowsSig.Set(sortedRowIDs(t, t.sort.Peek()))
}

func isTableFilePath(p string) bool { return dsv.IsTableFile(p) }

func newTableHistory() *dsv.History { return dsv.NewHistory(100) }

func (t *tableTab) setDirty(v bool) {
	t.dirty = v
	if t.dirtySig != nil {
		t.dirtySig.Set(v)
	}
}

func (t *tableTab) setConflict(c string) {
	t.conflict = c
	if t.conflictSig != nil {
		t.conflictSig.Set(c)
	}
}

func parseTableBytes(data []byte, path string) (*dsv.Document, error) {
	return dsv.Parse(data, strings.ToLower(filepath.Ext(path)))
}
