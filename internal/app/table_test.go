package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"yy/internal/dsv"
	"yy/internal/platform"
)

func tableTestApp(t *testing.T) (*app, *tableHub) {
	t.Helper()
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "m", Theme: "dark"})
	if a.tables == nil {
		t.Fatal("a.tables was not initialized in newApp")
	}
	return a, a.tables
}

func writeTempCSV(t *testing.T, name, content string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestTablePlatformTabRegistrationAndNarrowWindow(t *testing.T) {
	if platform.PanelTabNames[platform.TabTable] != "table" {
		t.Fatalf("panel tab names missing table: %v", platform.PanelTabNames)
	}
	if platform.TabSide != len(platform.PanelTabNames)-1 || platform.PanelTabNames[platform.TabSide] != "side" {
		t.Fatalf("side chat tab should be the last named tab: %d %v", platform.TabSide, platform.PanelTabNames)
	}
	w := platform.WindowConfig{PanelTab: "table"}
	w = w.Normalized()
	if w.PanelTabIndex() != platform.TabTable || w.PanelTab != "table" {
		t.Fatalf("tab persistence round trip failed: %+v", w)
	}
	unknown := platform.WindowConfig{PanelTab: "table-old-typo"}.PanelTabIndex()
	if unknown != platform.TabWeb {
		t.Fatalf("unknown tab should fall back to web, got %d", unknown)
	}
	// Narrow panel still renders and keeps composer buttons unobstructed.
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "m", Theme: "dark"})
	a.panel.Set(true)
	a.panelTab.Set(tabTable)
	tt := ui.NewTester(a.view, 1200, 760)
	defer tt.Close()
	tt.Frame()
	if _, ok := tt.Find("Table"); !ok {
		t.Fatalf("Table tab button not found: %v", tt.Texts())
	}
	if !tt.HasText("Open a local CSV, TSV or XLSX table") {
		t.Fatalf("empty state not visible: %v", tt.Texts())
	}
	if _, ok := tt.Find("Open table"); !ok {
		t.Fatalf("top bar Open button not found: %v", tt.Texts())
	}
}

func TestTableOpenCSVAndTSVFromOpenFileAndDocPaths(t *testing.T) {
	a, h := tableTestApp(t)
	tt := ui.NewTester(a.view, 1200, 760)
	defer tt.Close()
	tt.Frame()
	csvPath := writeTempCSV(t, "items.csv", "name,qty\napples,3\noranges,5\n")
	a.openFile(csvPath)
	if a.panelTab.Peek() != tabTable || a.panelTab.Peek() != platform.TabTable {
		t.Fatalf("openFile csv did not select table tab: %d", a.panelTab.Peek())
	}
	if !a.panel.Peek() {
		t.Fatal("openFile csv did not open panel")
	}
	tsvPath := writeTempCSV(t, "items.tsv", "col1\tcol2\na\tb\n")
	a.openFile(tsvPath)
	if h.activeTab() == nil || filepath.Clean(h.activeTab().path) != filepath.Clean(tsvPath) {
		t.Fatalf("tsv did not become active tab")
	}
	if len(h.tabs.Peek()) != 2 {
		t.Fatalf("expected 2 open table tabs, got %d", len(h.tabs.Peek()))
	}
	// Explicit text editor open still uses tabDoc.
	a.openTextFile(csvPath)
	if a.panelTab.Peek() != tabDoc {
		t.Fatalf("openTextFile csv should stay in text editor, got %d", a.panelTab.Peek())
	}
	// openDocPaths with only a table must not clobber tabTable back to tabDoc.
	other := writeTempCSV(t, "other.csv", "k,v\nx,1\n")
	a.openDocPaths([]string{other})
	waitDocsIdle(t, tt, a)
	if a.panelTab.Peek() != tabTable || h.activeTab().path != filepath.Clean(other) {
		t.Fatalf("openDocPaths table routing failed: tab=%d", a.panelTab.Peek())
	}
}

func TestTableOpenRejectsInvalidAndTooLargeThenFallsBackToText(t *testing.T) {
	a, h := tableTestApp(t)
	bad := writeTempCSV(t, "broken.csv", "a,b\n\"unclosed,b\n")
	if h.openTablePath(bad) {
		t.Fatal("broken CSV accepted by openTablePath")
	}
	if len(h.tabs.Peek()) != 0 {
		t.Fatal("broken CSV opened a table tab")
	}
	// openFile falls back to text editor on invalid CSV.
	a.openFile(bad)
	if a.panelTab.Peek() != tabDoc {
		t.Fatalf("invalid csv openFile should fall back to tabDoc, got %d", a.panelTab.Peek())
	}
	big := writeTempCSV(t, "big.csv", "a,b\n"+strings.Repeat("1,2\n", dsv.MaxRows+5))
	if h.openTablePath(big) || len(h.tabs.Peek()) != 0 {
		t.Fatal("over-limit CSV must be refused")
	}
}

func TestTableInlineTypeToEditAndSaveToDisk(t *testing.T) {
	a, h := tableTestApp(t)
	path := writeTempCSV(t, "edit.csv", "name,qty\nalpha-1,10\nbeta-2,20\n")
	a.openFile(path)
	tt := ui.NewTester(a.view, 1200, 760)
	defer tt.Close()
	tt.Frame()
	if !tt.HasText("alpha-1") || !tt.HasText("beta-2") {
		t.Fatalf("table cells not visible: %v", tt.Texts())
	}
	if err := tt.Click("beta-2"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyF2)
	tt.Type("X")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	tb := h.activeTab()
	val := tb.doc.Rows[1].Cells[0]
	if val != "X" {
		t.Fatalf("F2 inline edit did not commit to model: got %q", val)
	}
	if !tb.dirty || !tb.dirtySig.Peek() {
		t.Fatal("inline edit did not mark table dirty")
	}
	if !h.saveNow(tb) {
		t.Fatalf("saveNow failed: %s", tb.notice)
	}
	if tb.dirty || tb.dirtySig.Peek() {
		t.Fatal("saveNow did not clear dirty flag")
	}
	data, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(data), "X") {
		t.Fatalf("disk not updated after save: %v %s", err, string(data))
	}
	// Parse from disk round-trip keeps 2 rows and new value.
	d, err := dsv.Parse(data, ".csv")
	if err != nil || len(d.Rows) != 2 || d.Rows[1].Cells[0] != "X" || d.Rows[1].Cells[1] != "20" {
		t.Fatalf("disk round trip wrong: %v %#v", err, d)
	}
}
