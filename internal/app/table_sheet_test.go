package app

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"yy/internal/dsv"
	"yy/internal/xlsx"
)

func writeTempXLSX(t *testing.T, name string, files map[string]string) string {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for entry, body := range files {
		w, err := zw.Create(entry)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func testBookFiles(salesRows, notesRows string) map[string]string {
	return map[string]string{
		"xl/workbook.xml": `<workbook xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><sheets>` +
			`<sheet name="Sales" sheetId="1" r:id="rId1"/><sheet name="Notes" sheetId="2" r:id="rId2"/></sheets></workbook>`,
		"xl/_rels/workbook.xml.rels": `<Relationships>` +
			`<Relationship Id="rId1" Target="worksheets/sheet1.xml"/>` +
			`<Relationship Id="rId2" Target="worksheets/sheet2.xml"/></Relationships>`,
		"xl/worksheets/sheet1.xml": `<worksheet><sheetData>` + salesRows + `</sheetData></worksheet>`,
		"xl/worksheets/sheet2.xml": `<worksheet><sheetData>` + notesRows + `</sheetData></worksheet>`,
	}
}

const (
	testSalesRows = `<row r="1"><c r="A1" t="inlineStr"><is><t>Item</t></is></c><c r="B1" t="inlineStr"><is><t>Qty</t></is></c></row>` +
		`<row r="2"><c r="A2" t="inlineStr"><is><t>apples</t></is></c><c r="B2"><v>3</v></c></row>` +
		`<row r="3"><c r="A3" t="inlineStr"><is><t>oranges</t></is></c><c r="B3"><v>5</v></c></row>`
	testNotesRows = `<row r="1"><c r="A1" t="inlineStr"><is><t>Note</t></is></c></row>` +
		`<row r="2"><c r="A2" t="inlineStr"><is><t>hello</t></is></c></row>`
)

func hasTextIn(texts []string, sub string) bool {
	for _, s := range texts {
		if strings.Contains(s, sub) {
			return true
		}
	}
	return false
}

func TestTableOpenXlsxReadOnlySheetsAndNoEdit(t *testing.T) {
	a, h := tableTestApp(t)
	tt := ui.NewTester(a.view, 1200, 760)
	defer tt.Close()
	tt.Frame()
	path := writeTempXLSX(t, "report.xlsx", testBookFiles(testSalesRows, testNotesRows))
	a.openFile(path)
	waitTableIdle(t, tt, h)
	if a.panelTab.Peek() != tabTable || !a.panel.Peek() {
		t.Fatalf("openFile xlsx did not show the table tab: tab=%d panel=%v", a.panelTab.Peek(), a.panel.Peek())
	}
	tb := h.activeTab()
	if tb == nil || !tb.readOnly || tb.book == nil || len(tb.book.Sheets) != 2 {
		t.Fatalf("xlsx tab is not a read-only 2-sheet book: %+v", tb)
	}
	if !tt.HasText("apples") || !tt.HasText("oranges") {
		t.Fatalf("workbook cells not shown: %v", tt.Texts())
	}
	if len(tb.cellSlots) != 0 {
		t.Fatalf("read-only grid made editable cell slots: %d", len(tb.cellSlots))
	}
	// The sheet keeps its own row numbers: the first row is row 1, and the
	// columns are named as a spreadsheet names them (A, B, ...), with blank
	// columns and rows out to A-Z and 1000 rows.
	if got := tb.doc.Header; len(got) != 2 || got[0] != "A" || got[1] != "B" {
		t.Fatalf("read-only sheet columns = %v, want A and B", got)
	}
	if rows := tb.doc.Rows; len(rows) != 3 || rows[0].Cells[0] != "Item" || rows[0].Cells[1] != "Qty" || rows[2].Cells[0] != "oranges" {
		t.Fatalf("read-only sheet rows = %v, want every row from row 1", rows)
	}
	if ids := tb.rowsSig.Peek(); len(ids) != gridMinRows || !isFillerRow(ids[len(ids)-1]) || tb.gridRowNumber(ids[len(ids)-1]) != gridMinRows {
		t.Fatalf("read-only grid rows = %d (last %d), want %d with blank rows to the bottom", len(ids), tb.gridRowNumber(ids[len(ids)-1]), gridMinRows)
	}
	if _, ok := tt.Find("Z"); !ok {
		t.Fatalf("read-only grid does not show column Z: %v", tt.Texts())
	}
	if _, ok := tt.Find("Save"); ok {
		t.Fatal("Save button shown for a read-only workbook")
	}
	if !hasTextIn(tt.Texts(), "Read-only (raw values)") || !hasTextIn(tt.Texts(), `Sheet 1/2 "Sales"`) {
		t.Fatalf("status line missing read-only note: %v", tt.Texts())
	}
	// Sheet tabs switch the grid and the status line.
	if err := tt.Click("Notes"); err != nil {
		t.Fatalf("sheet tab Notes: %v", err)
	}
	tt.Frame()
	if tb.sheet != 1 || !tt.HasText("hello") || tt.HasText("apples") {
		t.Fatalf("sheet switch failed: sheet=%d texts=%v", tb.sheet, tt.Texts())
	}
	if !hasTextIn(tt.Texts(), `Sheet 2/2 "Notes"`) {
		t.Fatalf("status line did not follow the sheet: %v", tt.Texts())
	}
	// Typing and every model edit are refused on a read-only tab.
	if err := tt.Click("hello"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyF2)
	tt.Type("X")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	h.insertRow(tb, true)
	h.insertCol(tb, 1)
	h.clearSelectedCells(tb, tb.doc.Rows[0].ID, 0)
	h.undoTable(tb)
	if err := h.pasteClipboard(tb, tb.doc.Rows[0].ID, 0); err == nil {
		t.Fatal("paste into a read-only tab succeeded")
	}
	if len(tb.doc.Rows) != 2 || len(tb.doc.Header) != 1 || tb.doc.Rows[0].Cells[0] != "Note" || tb.doc.Rows[1].Cells[0] != "hello" {
		t.Fatalf("read-only sheet was edited: header=%v rows=%v", tb.doc.Header, tb.doc.Rows)
	}
	if tb.dirty || h.hasUnsaved() || h.saveNow(tb) {
		t.Fatal("read-only tab reported changes or saved")
	}
	// Its cell menu offers copying only.
	if err := tt.RightClick("hello"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if items := tt.Menu(); len(items) != 1 || items[0] != "Copy cell" {
		t.Fatalf("read-only cell menu = %v, want [Copy cell]", items)
	}
}

func TestTableXlsxRoutingFromDocPathsAndCSVStillEditable(t *testing.T) {
	a, h := tableTestApp(t)
	tt := ui.NewTester(a.view, 1200, 760)
	defer tt.Close()
	tt.Frame()
	xlsxPath := writeTempXLSX(t, "book.xlsx", testBookFiles(testSalesRows, testNotesRows))
	a.openDocPaths([]string{xlsxPath})
	waitDocsIdle(t, tt, a)
	if a.panelTab.Peek() != tabTable || !a.panel.Peek() {
		t.Fatalf("openDocPaths xlsx did not show the table tab: tab=%d", a.panelTab.Peek())
	}
	if len(h.tabs.Peek()) != 1 || !h.tabs.Peek()[0].readOnly {
		t.Fatalf("openDocPaths xlsx did not open a read-only tab")
	}
	before, err := os.ReadFile(xlsxPath)
	if err != nil {
		t.Fatal(err)
	}
	// Opening the same path again focuses the existing tab.
	a.openFile(xlsxPath)
	if len(h.tabs.Peek()) != 1 {
		t.Fatalf("reopening the workbook duplicated the tab: %d", len(h.tabs.Peek()))
	}
	// A CSV opened beside it stays editable and saves.
	csvPath := writeTempCSV(t, "items.csv", "name,qty\nalpha,1\n")
	a.openFile(csvPath)
	csvTab := h.activeTab()
	if csvTab == nil || csvTab.readOnly || len(h.tabs.Peek()) != 2 {
		t.Fatalf("csv tab beside the workbook is wrong: %+v tabs=%d", csvTab, len(h.tabs.Peek()))
	}
	tt.Frame()
	if _, ok := tt.Find("Save"); !ok {
		t.Fatal("Save button missing for an editable CSV tab")
	}
	if err := tt.Click("alpha"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyF2)
	tt.Type("beta")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if csvTab.doc.Rows[0].Cells[0] != "beta" || !csvTab.dirty {
		t.Fatalf("csv inline edit failed beside a workbook: %v dirty=%v", csvTab.doc.Rows[0].Cells, csvTab.dirty)
	}
	if !h.saveNow(csvTab) {
		t.Fatalf("csv save failed: %s", csvTab.notice)
	}
	// Closing the read-only tab needs no discard prompt and leaves the csv open.
	roTab := h.findTab(1)
	if roTab == nil || !h.closeTab(roTab.id, false) {
		t.Fatal("closing the read-only tab failed")
	}
	if h.promptKind.Peek() != "" || len(h.tabs.Peek()) != 1 || h.activeTab() != csvTab {
		t.Fatalf("read-only close changed state wrongly: prompt=%q tabs=%d", h.promptKind.Peek(), len(h.tabs.Peek()))
	}
	// Flushing never rewrites the workbook.
	h.flushAll()
	after, err := os.ReadFile(xlsxPath)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("workbook bytes changed after flushAll")
	}
}

func TestTableXlsxRejectsBadAndOversizedWithoutChangingTab(t *testing.T) {
	a, h := tableTestApp(t)
	tt := ui.NewTester(a.view, 1200, 760)
	defer tt.Close()
	tt.Frame()
	a.panel.Set(true)
	a.panelTab.Set(tabDoc)
	bad := filepath.Join(t.TempDir(), "bad.xlsx")
	if err := os.WriteFile(bad, []byte("not a zip"), 0o644); err != nil {
		t.Fatal(err)
	}
	a.openFile(bad)
	waitTableIdle(t, tt, h)
	if len(h.tabs.Peek()) != 0 || a.panelTab.Peek() != tabDoc {
		t.Fatalf("bad xlsx changed state: tabs=%d tab=%d", len(h.tabs.Peek()), a.panelTab.Peek())
	}
	huge := writeTempXLSX(t, "huge.xlsx", map[string]string{
		"xl/workbook.xml":          `<workbook><sheets><sheet name="S" sheetId="1"/></sheets></workbook>`,
		"xl/worksheets/sheet1.xml": `<worksheet><dimension ref="A1:XFD1048576"/><sheetData/></worksheet>`,
	})
	if h.openXlsxPath(huge) || len(h.tabs.Peek()) != 0 {
		t.Fatal("oversized workbook was accepted")
	}
	a.openDocPaths([]string{huge})
	waitDocsIdle(t, tt, a)
	if len(h.tabs.Peek()) != 0 || a.panelTab.Peek() != tabDoc {
		t.Fatalf("openDocPaths oversized workbook changed state: tabs=%d tab=%d", len(h.tabs.Peek()), a.panelTab.Peek())
	}
}

func TestTableOpenCSVShowsCellsWithoutTabSwitch(t *testing.T) {
	a, h := tableTestApp(t)
	a.panel.Set(true)
	a.panelTab.Set(tabTable)
	tt := ui.NewTester(a.view, 1200, 760)
	defer tt.Close()
	tt.Frame()
	if !tt.HasText("Open a local CSV, TSV or XLSX table") {
		t.Fatalf("empty state not shown: %v", tt.Texts())
	}
	// Opening into the table panel already on show changes only the active
	// tab: the grid must appear without switching tabs away and back.
	path := writeTempCSV(t, "late.csv", "name,qty\napples,3\noranges,5\n")
	a.openFile(path)
	tt.Frame()
	if h.activeTab() == nil || h.activeTab().path != filepath.Clean(path) {
		t.Fatal("csv did not become the active table tab")
	}
	if !tt.HasText("apples") || !tt.HasText("oranges") {
		t.Fatalf("cells not shown after opening into the showing table panel: %v", tt.Texts())
	}
}

func TestTableCSVGridShowsDefaultExtentLikeExcel(t *testing.T) {
	a, h := tableTestApp(t)
	path := writeTempCSV(t, "small.csv", "name,qty\napples,3\noranges,5\n")
	a.openFile(path)
	tb := h.activeTab()
	if tb == nil || tb.readOnly {
		t.Fatalf("csv tab is not editable: %+v", tb)
	}
	ids := tb.rowsSig.Peek()
	if len(ids) != gridMinRows || !isFillerRow(ids[len(ids)-1]) || tb.gridRowNumber(ids[len(ids)-1]) != gridMinRows {
		t.Fatalf("csv grid rows = %d (last %d), want %d with blank rows to the bottom", len(ids), tb.gridRowNumber(ids[len(ids)-1]), gridMinRows)
	}
	tt := ui.NewTester(a.view, 1200, 760)
	defer tt.Close()
	tt.Frame()
	if _, ok := tt.Find("Z"); !ok {
		t.Fatalf("csv grid does not show column Z: %v", tt.Texts())
	}
	if _, ok := tt.Find("Save"); !ok {
		t.Fatal("Save button missing for an editable CSV tab")
	}
	if !tt.HasText("apples") || !tt.HasText("oranges") {
		t.Fatalf("csv cells not shown: %v", tt.Texts())
	}
}

func TestTableOpenDialogPathRoutesXlsxReadOnly(t *testing.T) {
	a, h := tableTestApp(t)
	path := writeTempXLSX(t, "words.xlsx", testBookFiles(testSalesRows, testNotesRows))
	// The table panel's Open dialog hands the chosen path to openTablePath;
	// an .xlsx must take the read-only workbook route, not the CSV parser.
	if !h.openTablePath(path) {
		t.Fatal("openTablePath refused an xlsx workbook")
	}
	tb := h.activeTab()
	if tb == nil || !tb.readOnly || tb.book == nil || len(tb.book.Sheets) != 2 {
		t.Fatalf("openTablePath xlsx did not open a read-only tab: %+v", tb)
	}
	if a.panelTab.Peek() != tabTable || !a.panel.Peek() {
		t.Fatalf("openTablePath xlsx did not show the table tab: tab=%d panel=%v", a.panelTab.Peek(), a.panel.Peek())
	}
	// openTableBytes routes by extension too, so no caller can feed workbook
	// bytes to the CSV parser.
	second := writeTempXLSX(t, "second.xlsx", testBookFiles(testSalesRows, testNotesRows))
	data, err := os.ReadFile(second)
	if err != nil {
		t.Fatal(err)
	}
	if !h.openTableBytes(second, data, nil) {
		t.Fatal("openTableBytes refused an xlsx workbook")
	}
	if len(h.tabs.Peek()) != 2 || !h.activeTab().readOnly || h.activeTab().path != filepath.Clean(second) {
		t.Fatalf("openTableBytes xlsx did not open a read-only tab: tabs=%d active=%+v", len(h.tabs.Peek()), h.activeTab())
	}
}

func gridRows(tb *tableTab) [][]string {
	out := [][]string{append([]string(nil), tb.doc.Header...)}
	for _, r := range tb.doc.Rows {
		out = append(out, append([]string(nil), r.Cells...))
	}
	return out
}

func TestTableReadOnlyXlsxSaveAsCSVAndTSV(t *testing.T) {
	a, h := tableTestApp(t)
	tt := ui.NewTester(a.view, 1200, 760)
	defer tt.Close()
	tt.Frame()
	rows := `<row r="1"><c r="A1" t="inlineStr"><is><t>名称</t></is></c><c r="B1" t="inlineStr"><is><t>备注</t></is></c></row>` +
		`<row r="2"><c r="A2" t="inlineStr"><is><t>苹果</t></is></c><c r="B2" t="inlineStr"><is><t>line1&#10;line2</t></is></c></row>` +
		`<row r="3"><c r="A3" t="inlineStr"><is><t>带"引号"</t></is></c><c r="B3" t="inlineStr"><is><t>ok</t></is></c></row>`
	path := writeTempXLSX(t, "book.xlsx", testBookFiles(rows, testNotesRows))
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	a.openFile(path)
	waitTableIdle(t, tt, h)
	tb := h.activeTab()
	if tb == nil || !tb.readOnly {
		t.Fatalf("xlsx tab is not read-only: %+v", tb)
	}
	if _, ok := tt.Find("Save as"); !ok {
		t.Fatalf("Save as button missing for a read-only workbook: %v", tt.Texts())
	}
	if _, ok := tt.Find("Export Excel"); !ok {
		t.Fatalf("Export Excel button missing for a read-only workbook: %v", tt.Texts())
	}
	if _, ok := tt.Find("Save"); ok {
		t.Fatal("Save button shown for a read-only workbook")
	}
	want := gridRows(tb)
	dir := t.TempDir()
	for _, tc := range []struct{ name, ext string }{{"copy.csv", ".csv"}, {"copy.tsv", ".tsv"}} {
		dst := filepath.Join(dir, tc.name)
		if !h.saveAsPath(tb, dst) {
			t.Fatalf("saveAsPath(%s) failed: %s", tc.name, tb.notice)
		}
		data, err := os.ReadFile(dst)
		if err != nil {
			t.Fatal(err)
		}
		doc, err := dsv.Parse(data, tc.ext)
		if err != nil {
			t.Fatalf("parse %s: %v", tc.name, err)
		}
		got := [][]string{doc.Header}
		for _, r := range doc.Rows {
			got = append(got, r.Cells)
		}
		if len(got) != len(want) {
			t.Fatalf("%s rows = %d, want %d: %q", tc.name, len(got), len(want), got)
		}
		for i := range want {
			if !slices.Equal(got[i], want[i]) {
				t.Fatalf("%s row %d = %q, want %q", tc.name, i, got[i], want[i])
			}
		}
	}
	// The workbook is never a Save As target, and the open file stays untouched.
	outXlsx := filepath.Join(dir, "out.xlsx")
	if h.saveAsPath(tb, outXlsx) {
		t.Fatal("read-only Save As wrote an .xlsx file")
	}
	if _, err := os.Stat(outXlsx); !os.IsNotExist(err) {
		t.Fatalf("rejected Save As left a file behind: %v", err)
	}
	if h.saveAsPath(tb, path) {
		t.Fatal("read-only Save As wrote over the workbook")
	}
	after, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("workbook bytes changed after Save As")
	}
	if !tb.readOnly || tb.dirty || tb.timer != nil || h.hasUnsaved() || tb.path != filepath.Clean(path) || len(tb.cellSlots) != 0 {
		t.Fatalf("read-only tab state changed after Save As: readOnly=%v dirty=%v timer=%v path=%q", tb.readOnly, tb.dirty, tb.timer, tb.path)
	}
}

func TestTableExportXlsxRoundTrip(t *testing.T) {
	a, h := tableTestApp(t)
	tt := ui.NewTester(a.view, 1200, 760)
	defer tt.Close()
	tt.Frame()
	csvPath := writeTempCSV(t, "items.csv", "名称,备注\n苹果,\"line1\nline2\"\n\"带\"\"引号\"\"\",ok\n")
	a.openFile(csvPath)
	tb := h.activeTab()
	if tb == nil || tb.readOnly {
		t.Fatalf("csv tab is not editable: %+v", tb)
	}
	out := filepath.Join(t.TempDir(), "exported.xlsx")
	if !h.exportExcelPath(tb, out) {
		t.Fatalf("export csv failed: %s", tb.notice)
	}
	if tb.path != filepath.Clean(csvPath) || tb.readOnly {
		t.Fatalf("export changed the csv tab: path=%q readOnly=%v", tb.path, tb.readOnly)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	book, err := xlsx.Open(data)
	if err != nil {
		t.Fatalf("Open exported workbook: %v", err)
	}
	if len(book.Sheets) != 1 || book.Sheets[0].Name != "items" {
		t.Fatalf("exported sheets = %+v, want one named items", book.Sheets)
	}
	want := gridRows(tb)
	got := book.Sheets[0].Rows
	if len(got) != len(want) {
		t.Fatalf("exported rows = %d, want %d: %q", len(got), len(want), got)
	}
	for i := range want {
		if !slices.Equal(got[i], want[i]) {
			t.Fatalf("exported row %d = %q, want %q", i, got[i], want[i])
		}
	}
	// A read-only workbook exports its current sheet, and exporting never
	// overwrites the open workbook.
	xlsxPath := writeTempXLSX(t, "book.xlsx", testBookFiles(testSalesRows, testNotesRows))
	before, err := os.ReadFile(xlsxPath)
	if err != nil {
		t.Fatal(err)
	}
	a.openFile(xlsxPath)
	waitTableIdle(t, tt, h)
	ro := h.activeTab()
	if ro == nil || !ro.readOnly {
		t.Fatalf("xlsx tab is not read-only: %+v", ro)
	}
	roOut := filepath.Join(t.TempDir(), "book-copy.xlsx")
	if !h.exportExcelPath(ro, roOut) {
		t.Fatalf("export xlsx failed: %s", ro.notice)
	}
	roData, err := os.ReadFile(roOut)
	if err != nil {
		t.Fatal(err)
	}
	roBook, err := xlsx.Open(roData)
	if err != nil {
		t.Fatalf("Open exported xlsx: %v", err)
	}
	if len(roBook.Sheets) != 1 || roBook.Sheets[0].Name != "Sales" {
		t.Fatalf("exported xlsx sheets = %+v, want one named Sales", roBook.Sheets)
	}
	roWant := gridRows(ro)
	roGot := roBook.Sheets[0].Rows
	if len(roGot) != len(roWant) || !slices.Equal(roGot[1], roWant[1]) || !slices.Equal(roGot[3], roWant[3]) {
		t.Fatalf("exported xlsx rows = %q, want %q", roGot, roWant)
	}
	if h.exportExcelPath(ro, xlsxPath) {
		t.Fatal("export overwrote the open workbook")
	}
	after, err := os.ReadFile(xlsxPath)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("workbook bytes changed after refused export")
	}
	// The exported workbook opens as a read-only tab with the same cells.
	a.openFile(out)
	waitTableIdle(t, tt, h)
	reopened := h.activeTab()
	if reopened == nil || !reopened.readOnly || reopened.path != filepath.Clean(out) {
		t.Fatalf("exported workbook did not reopen read-only: %+v", reopened)
	}
	reopenedRows := make([][]string, 0, len(reopened.doc.Rows))
	for _, r := range reopened.doc.Rows {
		reopenedRows = append(reopenedRows, r.Cells)
	}
	if len(reopenedRows) != len(want) {
		t.Fatalf("reopened exported rows = %q, want %q", reopenedRows, want)
	}
	for i := range want {
		if !slices.Equal(reopenedRows[i], want[i]) {
			t.Fatalf("reopened exported row %d = %q, want %q", i, reopenedRows[i], want[i])
		}
	}
}
