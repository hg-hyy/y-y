package app

import (
	"image"
	"image/color"
	"math"
	"testing"

	"github.com/egoist/mygo/ui"

	"yy/internal/ui/kit"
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

// hasInk reports whether any pixel inside the DIP rect differs from bg, as
// antialiased text on a flat background does.
func (g gridView) hasInk(r ui.Rect, bg color.RGBA) bool {
	x0, y0 := int(r.X*g.scale), int(r.Y*g.scale)
	x1, y1 := int((r.X+r.W)*g.scale), int((r.Y+r.H)*g.scale)
	if x1 <= x0 || y1 <= y0 {
		return false
	}
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			if !sameRGB(g.img.RGBAAt(x, y), bg) {
				return true
			}
		}
	}
	return false
}

// TestTableGridLinesAlignWithHeadersAndCenterContent locks the table grid's
// geometry and selection look against the rendering: the body's column
// borders sit on the same vertical line as the header separators (the
// column's right edge, not ten pixels inside its left edge), the chosen
// cell block fills exactly its own cell boxes in the sidebar's chosen-chat
// background with no cursor border on its last cell, its text stays
// readable, row numbers and cell text are centred vertically in their rows,
// and the file tab's title is centred in the top bar.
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

	// The chosen cell B2 wears the sidebar's chosen-chat background and has
	// no cursor border: every pixel of its box, its edges included, is the
	// selection fill.
	sel := kit.DarkTheme().Resolve(bgFieldHover)
	wantSel := color.RGBA{R: sel.R, G: sel.G, B: sel.B, A: 255}
	row2Top := bodyTop + rowH
	row2Mid := row2Top + rowH/2
	fill := g.at(hdrB.X+20, row2Mid)
	if !sameRGB(fill, wantSel) {
		t.Errorf("chosen cell B2 fill = %v, want the sidebar's chosen background %v", fill, wantSel)
	}
	for _, p := range []ui.Point{
		{X: hdrB.X, Y: row2Mid}, {X: hdrB.X + hdrB.W - 1, Y: row2Mid},
		{X: hdrB.X + 20, Y: row2Top}, {X: hdrB.X + 20, Y: row2Top + rowH - 1},
	} {
		if got := g.at(p.X, p.Y); !sameRGB(got, fill) {
			t.Errorf("chosen cell B2 edge at (%v,%v) = %v, want the fill %v (no cursor border)", p.X, p.Y, got, fill)
		}
	}
	if !sameRGB(g.at(hdrB.X-2, row2Mid), g.at(hdrB.X-20, row2Mid)) {
		t.Errorf("selection fill spills left of B2 into column A")
	}
	if !sameRGB(g.at(hdrB.X+hdrB.W, row2Mid), g.at(hdrB.X+hdrB.W+20, row2Mid)) {
		t.Errorf("selection fill spills right of B2 into column C")
	}

	// A block chosen across two columns and two rows fills every cell with
	// the same background, and its last cell (the cursor's, bottom right)
	// has no border either.
	tb.selRows.Clear()
	tb.selRows.Add(ids[0])
	tb.selRows.Add(ids[1])
	tb.cells.Set(ui.ColumnRange{Cursor: colID(1), Anchor: colID(0)})
	ui.Flush()
	tt.Frame()
	tt.Frame()
	g = newGridView(t, tt, 1200)
	row1Mid := bodyTop + rowH/2
	for _, cell := range []struct{ x, y float32 }{
		{hdrA.X + hdrA.W - 15, row1Mid}, {hdrB.X + hdrB.W - 15, row1Mid},
		{hdrA.X + hdrA.W - 15, row2Mid}, {hdrB.X + hdrB.W - 15, row2Mid},
	} {
		if got := g.at(cell.x, cell.y); !sameRGB(got, wantSel) {
			t.Errorf("chosen block cell at (%v,%v) = %v, want %v", cell.x, cell.y, got, wantSel)
		}
	}
	for _, p := range []ui.Point{
		{X: hdrB.X, Y: row2Mid}, {X: hdrB.X + hdrB.W - 1, Y: row2Mid},
		{X: hdrB.X + hdrB.W - 20, Y: row2Top}, {X: hdrB.X + hdrB.W - 20, Y: row2Top + rowH - 1},
	} {
		if got := g.at(p.X, p.Y); !sameRGB(got, fill) {
			t.Errorf("chosen block's bottom-right cell edge at (%v,%v) = %v, want the fill %v (no cursor border)", p.X, p.Y, got, fill)
		}
	}
	if sameRGB(g.at(hdrB.X+hdrB.W+20, row1Mid), wantSel) {
		t.Errorf("chosen block fill spills into column C")
	}

	// The same chosen background holds in the light theme.
	a.c.SetTheme(kit.LightTheme())
	tt.Frame()
	tt.Frame()
	g = newGridView(t, tt, 1200)
	selLight := kit.LightTheme().Resolve(bgFieldHover)
	wantLight := color.RGBA{R: selLight.R, G: selLight.G, B: selLight.B, A: 255}
	if got := g.at(hdrB.X+hdrB.W-15, row2Mid); !sameRGB(got, wantLight) {
		t.Errorf("chosen cell fill in the light theme = %v, want %v", got, wantLight)
	}
	if got := g.at(hdrB.X+hdrB.W-1, row2Mid); !sameRGB(got, wantLight) {
		t.Errorf("chosen block's bottom-right edge in the light theme = %v, want %v (no cursor border)", got, wantLight)
	}
	a.c.SetTheme(kit.DarkTheme())
	tt.Frame()
	tt.Frame()
	g = newGridView(t, tt, 1200)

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

	// Text in a chosen CSV cell stays readable: the cell style's transparent
	// text color only hides the cursor border, and the cell's own text
	// color paints the glyphs.
	csvTab := h.activeTab()
	csvIDs := csvTab.rowsSig.Peek()
	csvTab.selRows.Clear()
	csvTab.selRows.Add(csvIDs[0])
	csvTab.selRows.Add(csvIDs[1])
	csvTab.cells.Set(ui.ColumnRange{Cursor: colID(1), Anchor: colID(0)})
	ui.Flush()
	tt.Frame()
	tt.Frame()
	g = newGridView(t, tt, 1200)
	apples, ok = tt.Find("apples")
	if !ok {
		t.Fatalf("chosen CSV cell text apples not found: %v", tt.Texts())
	}
	if !g.hasInk(apples, wantSel) {
		t.Errorf("text apples in the chosen block has no visible ink on the selection background")
	}
}
