package app

import (
	"image"
	"image/color"
	"math"
	"testing"

	"github.com/egoist/mygo/ui"
)

// gridView is a rendered table panel frame and the scale from the window's
// DIPs to its pixels.
type gridView struct {
	img   *image.RGBA
	scale float32
}

func newGridView(t *testing.T, tt *ui.Tester, dipWidth int) gridView {
	t.Helper()
	img := tt.Image()
	if img.Rect.Dx() == 0 {
		t.Fatal("the window has not rendered a frame")
	}
	return gridView{img: img, scale: float32(img.Rect.Dx()) / float32(dipWidth)}
}

func (g gridView) at(x, y float32) color.RGBA {
	return g.img.RGBAAt(int(x*g.scale), int(y*g.scale))
}

func sameRGB(a, b color.RGBA) bool { return a.R == b.R && a.G == b.G && a.B == b.B }

// TestTableGridLinesAlignWithHeadersAndCenterContent locks the table grid's
// geometry against the rendering: the body's column borders sit on the same
// vertical line as the header separators (the column's right edge, not ten
// pixels inside its left edge), the cursor cell's highlight covers exactly
// its own cell box, row numbers and cell text are centred vertically in
// their rows, and the file tab's title is centred in the top bar.
func TestTableGridLinesAlignWithHeadersAndCenterContent(t *testing.T) {
	a, h := tableTestApp(t)
	csvPath := writeTempCSV(t, "数字示例.csv", "name,qty,note\napples,3,ok\noranges,5,ok\n")
	a.openFile(csvPath)
	blank := `<row r="1"><c r="A1"/><c r="B1"/><c r="C1"/></row>` +
		`<row r="2"><c r="A2"/><c r="B2"/><c r="C2"/></row>` +
		`<row r="3"><c r="A3"/><c r="B3"/><c r="C3"/></row>`
	xp := writeTempXLSX(t, "新建 Microsoft Excel 工作表.xlsx", map[string]string{
		"xl/workbook.xml":            `<workbook xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><sheets><sheet name="Sheet1" sheetId="1" r:id="rId1"/></sheets></workbook>`,
		"xl/_rels/workbook.xml.rels": `<Relationships><Relationship Id="rId1" Target="worksheets/sheet1.xml"/></Relationships>`,
		"xl/worksheets/sheet1.xml":   `<worksheet><sheetData>` + blank + `</sheetData></worksheet>`,
	})
	a.openFile(xp)
	tt := ui.NewTester(a.view, 1200, 760)
	defer tt.Close()
	tt.Frame()

	rowHdr, ok := tt.Find("#")
	if !ok {
		t.Fatalf("row header column not found: %v", tt.Texts())
	}
	hdrA, ok := tt.Find("A")
	if !ok {
		t.Fatalf("column A header not found: %v", tt.Texts())
	}
	hdrB, ok := tt.Find("B")
	if !ok {
		t.Fatalf("column B header not found: %v", tt.Texts())
	}
	if hdrA.W <= 0 || hdrA.W != hdrB.W {
		t.Fatalf("column headers A=%+v B=%+v, want equal widths", hdrA, hdrB)
	}
	const rowH float32 = 32
	bodyTop := hdrA.Y + hdrA.H + 1

	// Click the middle of cell B2.
	tt.ClickAt(ui.Point{X: hdrB.X + hdrB.W/2, Y: bodyTop + rowH + rowH/2})
	tt.Frame()
	tt.Frame()
	tb := h.activeTab()
	if tb == nil {
		t.Fatal("no active table tab")
	}
	if got := tb.cells.Peek(); got.Cursor != colID(1) || got.Anchor != colID(1) {
		t.Fatalf("cursor after clicking B2 = %+v, want column %s", got, colID(1))
	}
	ids := tb.rowsSig.Peek()
	if len(ids) < 2 || !tb.selRows.PeekHas(ids[1]) {
		t.Fatalf("row 2 is not selected after clicking B2: %v", ids)
	}

	g := newGridView(t, tt, 1200)
	// Blank filler row 6, away from the chosen block and the header.
	blankTop := bodyTop + 5*rowH
	blankMid := blankTop + rowH/2
	lineX := hdrA.X + 30
	if sameRGB(g.at(lineX, blankTop), g.at(lineX, blankTop+3)) {
		t.Errorf("row 6 has no top grid line at y=%v", blankTop)
	}
	for _, hdr := range []ui.Rect{hdrA, hdrB} {
		sepX := hdr.X + hdr.W - 1
		headerSep := false
		for y := hdr.Y + 2; y < hdr.Y+hdr.H-2; y++ {
			if !sameRGB(g.at(sepX, y), g.at(sepX-4, y)) {
				headerSep = true
				break
			}
		}
		if !headerSep {
			t.Errorf("header %+v draws no separator at x=%v", hdr, sepX)
		}
		if sameRGB(g.at(sepX, blankMid), g.at(sepX+3, blankMid)) {
			t.Errorf("no body border at x=%v, the header separator's vertical line (header %+v)", sepX, hdr)
		}
		if left := hdr.X + 10; !sameRGB(g.at(left, blankMid), g.at(left+3, blankMid)) {
			t.Errorf("body border at x=%v sits inside the column instead of on its edge (header %+v)", left, hdr)
		}
	}

	// The cursor's cell B2 fills and borders exactly the cell's own box.
	row2Top := bodyTop + rowH
	row2Mid := row2Top + rowH/2
	fill := g.at(hdrB.X+20, row2Mid)
	if sameRGB(g.at(hdrB.X, row2Mid), fill) || sameRGB(g.at(hdrB.X+hdrB.W-1, row2Mid), fill) {
		t.Errorf("cursor cell B2 has no side borders: left=%v right=%v fill=%v",
			g.at(hdrB.X, row2Mid), g.at(hdrB.X+hdrB.W-1, row2Mid), fill)
	}
	if sameRGB(g.at(hdrB.X+20, row2Top), fill) || sameRGB(g.at(hdrB.X+20, row2Top+rowH-1), fill) {
		t.Errorf("cursor cell B2 has no top or bottom border: top=%v bottom=%v fill=%v",
			g.at(hdrB.X+20, row2Top), g.at(hdrB.X+20, row2Top+rowH-1), fill)
	}
	if !sameRGB(g.at(hdrB.X-2, row2Mid), g.at(hdrB.X-20, row2Mid)) {
		t.Errorf("selection fill spills left of B2 into column A")
	}
	if !sameRGB(g.at(hdrB.X+hdrB.W, row2Mid), g.at(hdrB.X+hdrB.W+20, row2Mid)) {
		t.Errorf("selection fill spills right of B2 into column C")
	}

	// Row numbers sit in the middle of their row.
	rowNo, ok := tt.Find("1")
	if !ok {
		t.Fatalf("row number 1 not found: %v", tt.Texts())
	}
	if rowNo.X < rowHdr.X || rowNo.X+rowNo.W > rowHdr.X+rowHdr.W {
		t.Fatalf("row number 1 box %+v is not in the row header column %+v", rowNo, rowHdr)
	}
	if c := rowNo.Y + rowNo.H/2; math.Abs(float64(c-(bodyTop+rowH/2))) > 0.75 {
		t.Errorf("row number 1 centre y=%v, want the row's centre %v", c, bodyTop+rowH/2)
	}

	// The file tab's title is centred in the top bar, level with the Open
	// table button at the bar's right.
	tab, ok := tt.Find("数字示例.csv")
	if !ok {
		t.Fatalf("table tab title not found: %v", tt.Texts())
	}
	openBtn, ok := tt.Find("Open table")
	if !ok {
		t.Fatalf("Open table button not found: %v", tt.Texts())
	}
	tabMid := tab.Y + tab.H/2
	btnMid := openBtn.Y + openBtn.H/2
	if d := float32(math.Abs(float64(tabMid - btnMid))); d > 1.5 {
		t.Errorf("table tab title centre y=%v, top bar button centre y=%v (diff %v, want <= 1.5)", tabMid, btnMid, d)
	}

	// The editable CSV grid centres its cell text in the row too.
	if err := tt.Click("数字示例.csv"); err != nil {
		t.Fatalf("switch to the CSV tab: %v", err)
	}
	tt.Frame()
	tt.Frame()
	apples, ok := tt.Find("apples")
	if !ok {
		t.Fatalf("CSV cell apples not found: %v", tt.Texts())
	}
	// The CSV's header row is the table header, so apples is the first body
	// row.
	csvRow1Mid := bodyTop + rowH/2
	if c := apples.Y + apples.H/2; math.Abs(float64(c-csvRow1Mid)) > 1 {
		t.Errorf("CSV cell text centre y=%v, want the row's centre %v", c, csvRow1Mid)
	}
}
