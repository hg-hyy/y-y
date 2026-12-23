package app

import (
	"testing"

	style "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// TestClampSettingsBox checks the settings sheet keeps its least size, is
// centered when it has no place yet, and stays inside the window.
func TestClampSettingsBox(t *testing.T) {
	win := ui.Size{Width: 1120, Height: 760}
	if got := clampSettingsBox(settingsBox{}, win); got != (settingsBox{X: 120, Y: 70, W: 880, H: 620}) {
		t.Fatalf("default box = %+v", got)
	}
	if got := clampSettingsBox(settingsBox{X: -100, Y: -100, W: 880, H: 620}, win); got != (settingsBox{X: 14, Y: 14, W: 880, H: 620}) {
		t.Fatalf("box past the top left = %+v", got)
	}
	if got := clampSettingsBox(settingsBox{X: 900, Y: 700, W: 880, H: 620}, win); got != (settingsBox{X: 226, Y: 126, W: 880, H: 620}) {
		t.Fatalf("box past the bottom right = %+v", got)
	}
	if got := clampSettingsBox(settingsBox{X: 100, Y: 100, W: 400, H: 300}, win); got != (settingsBox{X: 100, Y: 100, W: 720, H: 520}) {
		t.Fatalf("box below the least size = %+v", got)
	}
	if got := clampSettingsBox(settingsBox{X: 14, Y: 14, W: 2000, H: 2000}, win); got != (settingsBox{X: 14, Y: 14, W: 1092, H: 732}) {
		t.Fatalf("box larger than the window = %+v", got)
	}
	small := ui.Size{Width: 600, Height: 400}
	if got := clampSettingsBox(settingsBox{}, small); got != (settingsBox{X: 14, Y: 14, W: 572, H: 372}) {
		t.Fatalf("box in a small window = %+v", got)
	}
}

// TestSettingsDialogMovesAndResizes drags the sheet by its title bar and
// resizes it from the corner grip: it follows the pointer, stops at its
// least size, stays inside the window, and opens centered again next time.
func TestSettingsDialogMovesAndResizes(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark", Language: "en"})
	a.openSettingsOn(settingsModelTab)
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()
	st := a.settingsState()
	win := ui.Size{Width: 1120, Height: 760}
	box := func() settingsBox { return clampSettingsBox(st.box.Peek(), win) }
	if got := box(); got != (settingsBox{X: 120, Y: 70, W: 880, H: 620}) {
		t.Fatalf("initial box = %+v", got)
	}
	save0, ok := tt.Find("Save")
	if !ok {
		t.Fatal("the settings dialog has no Save button")
	}

	// The title bar spans the panel's right column above the pages: from
	// x 288 to 1000 at y 70..116. Drag it up and left to the corner.
	tt.Drag(ui.Point{X: 700, Y: 93}, ui.Point{X: 594, Y: 37})
	tt.Frame()
	if got := box(); got != (settingsBox{X: 14, Y: 14, W: 880, H: 620}) {
		t.Fatalf("box after dragging the title bar = %+v", got)
	}
	save1, ok := tt.Find("Save")
	if !ok {
		t.Fatal("the moved dialog has no Save button")
	}
	if save1.X >= save0.X-90 || save1.Y >= save0.Y-40 {
		t.Fatalf("Save did not move with the sheet: %+v -> %+v", save0, save1)
	}

	// The corner grip sits at the panel's bottom right: 14+880-8, 14+620-8.
	tt.Drag(ui.Point{X: 886, Y: 626}, ui.Point{X: 946, Y: 656})
	tt.Frame()
	if got := box(); got != (settingsBox{X: 14, Y: 14, W: 940, H: 650}) {
		t.Fatalf("box after resizing = %+v", got)
	}
	save2, ok := tt.Find("Save")
	if !ok {
		t.Fatal("the resized dialog has no Save button")
	}
	if save2.X <= save1.X+30 || save2.Y <= save1.Y+15 {
		t.Fatalf("Save did not follow the resize: %+v -> %+v", save1, save2)
	}

	// Shrinking stops at the least size, 720x520.
	tt.Drag(ui.Point{X: 946, Y: 656}, ui.Point{X: 546, Y: 356})
	tt.Frame()
	if got := box(); got != (settingsBox{X: 14, Y: 14, W: 720, H: 520}) {
		t.Fatalf("box after shrinking = %+v", got)
	}

	// Growing stops at the window's edges, keeping 14 DIPs to them.
	tt.Drag(ui.Point{X: 726, Y: 526}, ui.Point{X: 1200, Y: 900})
	tt.Frame()
	if got := box(); got != (settingsBox{X: 14, Y: 14, W: 1092, H: 732}) {
		t.Fatalf("box after growing past the window = %+v", got)
	}

	// Opening the settings again puts the sheet back in the middle.
	a.open.Set(false)
	tt.Frame()
	a.openSettingsOn(settingsModelTab)
	tt.Frame()
	if got := box(); got != (settingsBox{X: 120, Y: 70, W: 880, H: 620}) {
		t.Fatalf("reopened box = %+v", got)
	}
}

// TestSettingsSheetCursorAndGrip checks dragging the title bar leaves the
// plain arrow pointer and the corner grip shows its dots only while the
// pointer is over it.
func TestSettingsSheetCursorAndGrip(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark", Language: "en"})
	a.openSettingsOn(settingsModelTab)
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()
	st := a.settingsState()

	// The title bar: the plain arrow, not a move cross.
	tt.MoveTo(ui.Point{X: 700, Y: 93})
	if got := tt.Cursor(); got != style.CursorDefault {
		t.Fatalf("title bar cursor = %v, want the default arrow", got)
	}
	// The grip sits at the sheet's bottom right corner, 120+880-16 by
	// 70+620-16: it is bare at rest and shows its dots under the pointer.
	if st.gripHover {
		t.Fatal("the grip shows at rest")
	}
	tt.MoveTo(ui.Point{X: 992, Y: 682})
	if !st.gripHover {
		t.Fatal("the grip does not show while the pointer is over it")
	}
	if got := tt.Cursor(); got != style.CursorResizeNWSE {
		t.Fatalf("grip cursor = %v, want the resize pointer", got)
	}
	tt.MoveTo(ui.Point{X: 500, Y: 300})
	if st.gripHover {
		t.Fatal("the grip still shows after the pointer left it")
	}
}
