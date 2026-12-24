package app

import (
	"fmt"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// accessNamed returns the bounds of the first accessible node named name.
func accessNamed(tt *ui.Tester, name string) (ui.Rect, bool) {
	for _, ai := range tt.AccessAll() {
		if ai.Name == name {
			return ai.Bounds, true
		}
	}
	return ui.Rect{}, false
}

// TestMinimapSwitchSwapsDiffScrollbar checks the minimap switch beside the
// diff: off, the plain scroll bar shows and no minimap does; on, the
// minimap takes its place with the scroll bar gone, marks the changes and
// boxes the part in view, dragging its box and clicking its column scroll
// the diff, the wheel over it scrolls too, and turning the switch off
// brings the scroll bar back where the diff was left.
func TestMinimapSwitchSwapsDiffScrollbar(t *testing.T) {
	a, tt := diffScrollApp(t, 1, 200)
	d := a.diffState
	if d == nil {
		t.Fatal("no diff viewer was made")
	}
	view := a.diffView()
	if a.minimapOn() {
		t.Fatal("the minimap starts on, want it off with the scroll bar showing")
	}
	if _, ok := accessNamed(tt, tr("Diff scroll bar", "改动滚动条")); !ok {
		t.Fatalf("no scroll bar while the minimap is off: %q", tt.Texts())
	}
	if _, ok := accessNamed(tt, tr("Diff minimap", "改动小地图")); ok {
		t.Fatal("the minimap shows while the switch is off")
	}

	a.prefsUI().minimap.Set(true)
	tt.Frame()
	tt.Frame()
	col, ok := accessNamed(tt, tr("Diff minimap", "改动小地图"))
	if !ok {
		t.Fatalf("no minimap with the switch on: %q", tt.Texts())
	}
	if _, ok := accessNamed(tt, tr("Diff scroll bar", "改动滚动条")); ok {
		t.Fatal("the scroll bar still shows beside the minimap")
	}
	if d.NoScrollbars || !d.KeepScrollbars {
		t.Fatal("the viewer hides its scroll bars or drops their thumbs, want its horizontal bar kept beside the minimap")
	}
	if col.W != diffMiniW || col.H < 100 {
		t.Fatalf("the minimap is %+v, want %v wide beside the diff", col, diffMiniW)
	}
	mm := &view.mm
	if mm.scale <= 0 || mm.maxY <= 0 || mm.box.H <= 0 {
		t.Fatalf("the long diff has no minimap geometry: scale %v maxY %v box %+v", mm.scale, mm.maxY, mm.box)
	}
	if mm.textRows <= 0 {
		t.Fatal("the minimap drew no rows of the text")
	}
	if mm.box.H >= col.H {
		t.Fatalf("the view's box is %v high in a %v high column, want it shorter", mm.box.H, col.H)
	}
	if len(d.Hunks()) == 0 {
		t.Fatal("the diff has no hunks for the minimap to mark")
	}

	// Dragging the view's box down scrolls the diff, and the box with it.
	from := ui.Point{X: col.X + col.W/2, Y: col.Y + mm.box.Y + mm.box.H/2}
	tt.Drag(from, ui.Point{X: from.X, Y: from.Y + 60})
	tt.Frame()
	travel := col.H - 2*diffMiniInset - mm.box.H
	want := float64(60/travel) * mm.maxY
	if got := d.ScrollY(); got < want-1 || got > want+1 {
		t.Fatalf("dragging the box 60 down scrolled the diff to %v, want %v", got, want)
	}
	if mm.box.Y < diffMiniInset+55 || mm.box.Y > diffMiniInset+65 {
		t.Fatalf("the view's box moved to %v, want about %v", mm.box.Y, diffMiniInset+60)
	}
	boxTop := mm.box.Y

	// The wheel over the diff scrolls it and the box follows.
	before := d.ScrollY()
	tt.Scroll(ui.Point{X: col.X - 60, Y: col.Y + col.H/2}, 0, 120)
	tt.Frame()
	if got := d.ScrollY(); got <= before {
		t.Fatalf("the wheel over the diff scrolled it from %v to %v", before, got)
	}
	if mm.box.Y <= boxTop {
		t.Fatalf("the box stayed at %v while the diff scrolled to %v", mm.box.Y, d.ScrollY())
	}

	// A press at the bottom of the column takes the diff to its end.
	tt.ClickAt(ui.Point{X: col.X + col.W/2, Y: col.Y + col.H - 3})
	tt.Frame()
	if got, max := d.ScrollY(), mm.maxY; got < max-1 || got > max+1 {
		t.Fatalf("a press at the bottom of the minimap scrolled the diff to %v, want %v", got, max)
	}
	if mm.box.Y+mm.box.H > col.H-diffMiniInset+0.5 {
		t.Fatalf("the view's box ends at %v, past the column's end %v", mm.box.Y+mm.box.H, col.H-diffMiniInset)
	}

	// The wheel over the minimap scrolls the diff back up.
	before = d.ScrollY()
	tt.Scroll(ui.Point{X: col.X + col.W/2, Y: col.Y + col.H/2}, 0, -120)
	tt.Frame()
	if got := d.ScrollY(); got >= before {
		t.Fatalf("the wheel over the minimap left the diff at %v, from %v", got, before)
	}

	// Off again: the scroll bar returns, the minimap goes, and the diff
	// stays where it was.
	y := d.ScrollY()
	a.prefsUI().minimap.Set(false)
	tt.Frame()
	tt.Frame()
	if _, ok := accessNamed(tt, tr("Diff minimap", "改动小地图")); ok {
		t.Fatal("the minimap stayed after the switch went off")
	}
	if _, ok := accessNamed(tt, tr("Diff scroll bar", "改动滚动条")); !ok {
		t.Fatalf("the scroll bar did not come back with the switch off: %q", tt.Texts())
	}
	if a.diffState != d || d.ScrollY() != y {
		t.Fatalf("turning the minimap off made the viewer anew or scrolled it to %v, want %v", d.ScrollY(), y)
	}
	if sb := &view.sb; sb.maxY <= 0 || sb.thumb.H <= 0 {
		t.Fatalf("the scroll bar came back without geometry: maxY %v thumb %+v", sb.maxY, sb.thumb)
	}
}

// TestMinimapSwitchSwapsEditorScrollbar checks the minimap switch in the
// editor: off, the text keeps its full width and the editor's own scroll
// bar; on, the minimap takes 86 DIPs beside the text, the editor's scroll
// bar is gone (NoScrollbars), a press in the minimap's column scrolls the
// text and the wheel still does; off again, the width and the bar return.
func TestMinimapSwitchSwapsEditorScrollbar(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	tt := ui.NewTester(a.view, 1200, 760)
	defer tt.Close()
	a.panel.Set(true)
	a.panelTab.Set(tabDoc)
	var b strings.Builder
	for i := range 200 {
		fmt.Fprintf(&b, "line %d of the document\n", i)
	}
	a.loadDoc("", b.String())
	tt.Frame()
	tt.Frame()
	edBounds := func() ui.Rect {
		t.Helper()
		for _, ai := range tt.AccessAll() {
			if ai.Role == ui.RoleTextField && ai.Name == "Editor" {
				return ai.Bounds
			}
		}
		t.Fatalf("no editor in the panel: %q", tt.Texts())
		return ui.Rect{}
	}
	wide := edBounds()
	if a.docEd.NoScrollbars {
		t.Fatal("the editor hides its scroll bar while the minimap is off")
	}

	a.prefsUI().minimap.Set(true)
	tt.Frame()
	tt.Frame()
	if !a.docEd.NoScrollbars {
		t.Fatal("the editor kept its scroll bar with the minimap on")
	}
	narrow := edBounds()
	if want := wide.W - editorMinimapWidth; narrow.W < want-1 || narrow.W > want+1 {
		t.Fatalf("with the minimap the editor is %v wide, want %v less than %v", narrow.W, editorMinimapWidth, wide.W)
	}
	if narrow.X != wide.X || narrow.H != wide.H {
		t.Fatalf("the minimap moved or resized the editor: %+v, was %+v", narrow, wide)
	}

	// The minimap is mounted beside the text and takes a press: pressing
	// its column halfway down scrolls the editor to that place.
	miniX := narrow.X + narrow.W + editorMinimapWidth/2
	tt.ClickAt(ui.Point{X: miniX, Y: wide.Y + wide.H/2})
	tt.Frame()
	if a.docEd.ScrollY() <= 0 {
		t.Fatalf("pressing the minimap's column left the editor at %v, want it scrolled", a.docEd.ScrollY())
	}
	// The wheel over the text still scrolls it.
	before := a.docEd.ScrollY()
	tt.Scroll(ui.Point{X: narrow.X + narrow.W/2, Y: narrow.Y + narrow.H/2}, 0, 120)
	tt.Frame()
	if got := a.docEd.ScrollY(); got <= before {
		t.Fatalf("the wheel over the editor scrolled it from %v to %v", before, got)
	}

	a.prefsUI().minimap.Set(false)
	tt.Frame()
	tt.Frame()
	if a.docEd.NoScrollbars {
		t.Fatal("the editor still hides its scroll bar after the minimap went off")
	}
	if got := edBounds(); got.W < wide.W-1 || got.W > wide.W+1 {
		t.Fatalf("with the minimap off the editor is %v wide, want %v back", got.W, wide.W)
	}
}

// TestMinimapSettingSavesAndApplies checks the General page's Minimap
// switch writes its field to config.json on Save and applies at once.
func TestMinimapSettingSavesAndApplies(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark", Language: "en"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()
	if a.minimapOn() {
		t.Fatal("the minimap starts on, want it off")
	}
	if err := tt.Click("Settings"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	clickInSettings(t, tt, "Minimap")
	tt.Frame()
	if !a.minimapOn() {
		t.Fatal("the Minimap switch did not turn the minimap on")
	}
	if err := tt.Click("Save"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.cfg.Minimap == nil || !*a.cfg.Minimap {
		t.Fatalf("saved minimap = %v, want on", a.cfg.Minimap)
	}
	if !loadConfig().minimapOn() {
		t.Fatal("config.json minimap = off, want on")
	}
}
