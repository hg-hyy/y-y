// The settings sheet's place and size in the window, and the state the
// model list and its editor keep while yy runs.
package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// settingsBox is the sheet's place and size in the window's DIPs.
type settingsBox struct{ X, Y, W, H float32 }

const (
	settingsDefaultW = 880
	settingsDefaultH = 620
	settingsMinW     = 720
	settingsMinH     = 520
	settingsEdge     = 14 // room kept to the window's edges
	settingsGrip     = 16 // the resize grip's size at the sheet's corner
)

// settingsState is what the settings sheet keeps between openings: where
// it sits, the model list's revision, the model editor's form and the
// delete question.
type settingsState struct {
	box *ui.Signal[settingsBox]
	// The move or resize in flight: the box as it began and where the
	// pointer was.
	dragBox  settingsBox
	dragFrom ui.Point
	dragging bool
	resizing bool
	// gripHover is whether the pointer is over the corner grip, which
	// shows its dots only then.
	gripHover bool

	modelListRev *ui.Signal[int]
	editOpen     *ui.Signal[bool]
	delOpen      *ui.Signal[bool]
	delID        string

	editID   string
	editInit string
	eName    *ui.Signal[string]
	eProv    *ui.Signal[string]
	eAPI     *ui.Signal[string]
	eBase    *ui.Signal[string]
	eKey     *ui.Signal[string]
	eModel   *ui.Signal[string]
	eWindow  *ui.Signal[string]
	eEffort  *ui.Signal[string]
	eRetry   *ui.Signal[string]
	eErr     *ui.Signal[string]
}

// newSettingsState makes the sheet's signals.
func newSettingsState() *settingsState {
	return &settingsState{
		box:          ui.NewSignal(settingsBox{}),
		modelListRev: ui.NewSignal(0),
		editOpen:     ui.NewSignal(false),
		delOpen:      ui.NewSignal(false),
		eName:        ui.NewSignal(""),
		eProv:        ui.NewSignal("openai"),
		eAPI:         ui.NewSignal("chat"),
		eBase:        ui.NewSignal(""),
		eKey:         ui.NewSignal(""),
		eModel:       ui.NewSignal(""),
		eWindow:      ui.NewSignal(""),
		eEffort:      ui.NewSignal(""),
		eRetry:       ui.NewSignal(""),
		eErr:         ui.NewSignal(""),
	}
}

// settingsState returns the sheet's state, making it for an app built
// without newApp.
func (a *app) settingsState() *settingsState {
	if a.settingsUI == nil {
		a.settingsUI = newSettingsState()
	}
	return a.settingsUI
}

// resetSettingsBox puts the sheet back in the middle of the window at its
// default size.
func (a *app) resetSettingsBox() {
	a.settingsState().box.Set(settingsBox{})
}

// clampSettingsBox keeps b inside a window of size, at least the sheet's
// least size where the window has the room, and centers it when it has no
// place yet (X and Y both zero).
func clampSettingsBox(b settingsBox, size ui.Size) settingsBox {
	if b.W == 0 {
		b.W = settingsDefaultW
	}
	if b.H == 0 {
		b.H = settingsDefaultH
	}
	roomW := size.Width - 2*settingsEdge
	roomH := size.Height - 2*settingsEdge
	minW, minH := float32(settingsMinW), float32(settingsMinH)
	if roomW > 0 && roomW < minW {
		minW = roomW
	}
	if roomH > 0 && roomH < minH {
		minH = roomH
	}
	if roomW > 0 && b.W > roomW {
		b.W = roomW
	}
	if roomH > 0 && b.H > roomH {
		b.H = roomH
	}
	if b.W < minW {
		b.W = minW
	}
	if b.H < minH {
		b.H = minH
	}
	if b.X == 0 && b.Y == 0 {
		b.X = (size.Width - b.W) / 2
		b.Y = (size.Height - b.H) / 2
	}
	if b.X > size.Width-settingsEdge-b.W {
		b.X = size.Width - settingsEdge - b.W
	}
	if b.Y > size.Height-settingsEdge-b.H {
		b.Y = size.Height - settingsEdge - b.H
	}
	if b.X < settingsEdge {
		b.X = settingsEdge
	}
	if b.Y < settingsEdge {
		b.Y = settingsEdge
	}
	return b
}

// dragSettings moves the sheet by the pointer's travel while its title bar
// is held.
func (st *settingsState) dragSettings(ev ui.PointerEvent, size func() ui.Size) {
	switch ev.Kind {
	case ui.PointerPress:
		st.dragging = true
		st.dragBox = clampSettingsBox(st.box.Peek(), size())
		st.dragFrom = ev.Window
	case ui.PointerMove:
		if !st.dragging {
			return
		}
		b := st.dragBox
		b.X += ev.Window.X - st.dragFrom.X
		b.Y += ev.Window.Y - st.dragFrom.Y
		st.box.Set(clampSettingsBox(b, size()))
	case ui.PointerRelease, ui.PointerCancel:
		st.dragging = false
	}
}

// resizeSettings changes the sheet's size by the pointer's travel while
// its corner grip is held.
func (st *settingsState) resizeSettings(ev ui.PointerEvent, size func() ui.Size) {
	switch ev.Kind {
	case ui.PointerPress:
		st.resizing = true
		st.dragBox = clampSettingsBox(st.box.Peek(), size())
		st.dragFrom = ev.Window
	case ui.PointerMove:
		if !st.resizing {
			return
		}
		b := st.dragBox
		b.W += ev.Window.X - st.dragFrom.X
		b.H += ev.Window.Y - st.dragFrom.Y
		st.box.Set(clampSettingsBox(b, size()))
	case ui.PointerRelease, ui.PointerCancel:
		st.resizing = false
	}
}

// settingsGripDraw paints the corner grip: three dots along the corner,
// while the pointer is over the grip.
func settingsGripDraw(p *ui.Painter, r ui.Rect) {
	for i := float32(0); i < 3; i++ {
		p.Fill(ui.Rect{X: r.X + r.W - 5 - i*4, Y: r.Y + r.H - 4, W: 3, H: 3}, fgFaint, 1)
		p.Fill(ui.Rect{X: r.X + r.W - 4, Y: r.Y + r.H - 5 - i*4, W: 3, H: 3}, fgFaint, 1)
	}
}

// settingsGripStyle is the look of the corner grip.
func settingsGripStyle() s.Attr {
	return s.Of(s.Position(s.Absolute), s.Right(0), s.Bottom(0),
		s.Width(settingsGrip), s.Height(settingsGrip), s.Cursor(s.CursorResizeNWSE))
}
