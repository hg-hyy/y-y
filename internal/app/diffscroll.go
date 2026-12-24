// Diff: the vertical scroll bar beside the diff viewer, drawn by the app
// itself. The viewer's own vertical bar marks every change in green along
// its track, which reads as a stray strip beside the code, so this plain
// one lies over it and drives the same scrolling: the thumb follows the
// view, dragging it or pressing the track scrolls the diff, and the wheel
// over it scrolls too. The viewer's horizontal bar is left showing along
// the bottom, for lines wider than the view.
package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"yy/internal/ui/kit"
)

// The diff scroll bar's sizes: its column beside the diff, the thumb in
// it, the room above and below the thumb's travel, and the shortest the
// thumb gets. diffViewerBarW is the room the viewer's own vertical bar
// takes at its right edge, which the app's column lies over.
const (
	diffBarWidth   float32 = 12
	diffThumbW     float32 = 6
	diffBarInset   float32 = 3
	diffThumbMin   float32 = 24
	diffViewerBarW float32 = 10
)

// diffScrollbar is the diff viewer's scroll bar: the viewer it scrolls,
// the element it painted last, and whether the pointer rests on it or
// drags it. The box and thumb are from the last paint, in the bar's own
// coordinates, where the pointer events come.
type diffScrollbar struct {
	d     *editor.DiffState
	el    ui.Element
	hover bool
	drag  bool
	grab  float32 // pointer's offset from the thumb's top while dragged
	boxH  float32
	thumb ui.Rect
	maxY  float64
}

// reset starts the bar on a new viewer: nothing hovered or dragged, no
// geometry from the viewer before.
func (sb *diffScrollbar) reset(d *editor.DiffState) {
	*sb = diffScrollbar{d: d}
}

// repaint asks for the bar to paint again after the viewer scrolled, so
// the thumb follows the view.
func (sb *diffScrollbar) repaint() {
	if sb.el.Valid() {
		sb.el.Repaint()
	}
}

// diffScrollMetrics returns the thumb's top and height in a bar h high,
// how far the diff scrolls, and whether it scrolls at all: a diff as
// high as its view shows no thumb.
func diffScrollMetrics(d *editor.DiffState, h float32) (top, length float32, maxY float64, ok bool) {
	if d == nil || d.New == nil {
		return 0, 0, 0, false
	}
	view := d.ViewportHeight()
	content := d.LineTop(editor.DiffNew, d.New.LineCount())
	room := h - 2*diffBarInset
	if view <= 0 || room <= 0 || content <= view+0.5 {
		return 0, 0, 0, false
	}
	maxY = content - view
	length = float32(float64(room) * view / content)
	if length < diffThumbMin {
		length = diffThumbMin
	}
	if length > room {
		length = room
	}
	y := d.ScrollY()
	if y < 0 {
		y = 0
	}
	if y > maxY {
		y = maxY
	}
	top = diffBarInset + (room-length)*float32(y/maxY)
	return top, length, maxY, true
}

// view builds the bar's element: it lies over the viewer's own vertical
// bar at the right of the diff, paints the thumb and takes the pointer,
// the wheel and hover.
func (sb *diffScrollbar) view() ui.Element {
	el := ui.Box().Style(s.Position(s.Absolute), s.Top(0), s.Bottom(0), s.Right(0), s.Width(diffBarWidth)).
		Role(ui.RoleScroll).Label(tr("Diff scroll bar", "改动滚动条")).
		OnHover(func(in bool) {
			sb.hover = in
			sb.repaint()
		}).
		OnPointer(sb.pointer).
		OnScroll(sb.wheel).
		Draw(sb.paint)
	sb.el = el
	return el
}

// paint draws the thumb, its color lifted while the pointer is on or
// drags it, and keeps the geometry the pointer math reads.
func (sb *diffScrollbar) paint(p *ui.Painter, r ui.Rect) {
	sb.boxH = r.H
	// The column lays its own ground: the viewer's vertical scroll bar,
	// with its green change marks, runs under it.
	p.Fill(r, bgField, 0)
	top, length, maxY, ok := diffScrollMetrics(sb.d, r.H)
	if !ok {
		sb.thumb, sb.maxY = ui.Rect{}, 0
		return
	}
	sb.maxY = maxY
	x := (r.W - diffThumbW) / 2
	sb.thumb = ui.Rect{X: x, Y: top, W: diffThumbW, H: length}
	c := kit.DefaultPalette.Scrollbar.Color()
	if sb.hover || sb.drag {
		c = fgMuted
	}
	p.Fill(ui.Rect{X: r.X + x, Y: r.Y + top, W: diffThumbW, H: length}, c, diffThumbW/2)
}

// pointer drags the thumb, and a press on the track centers the thumb
// on the pointer and drags it from there.
func (sb *diffScrollbar) pointer(ev ui.PointerEvent) {
	if ev.Button != 0 && (ev.Kind == ui.PointerPress || ev.Kind == ui.PointerMove) {
		return
	}
	switch ev.Kind {
	case ui.PointerPress:
		if sb.d == nil || sb.maxY <= 0 || sb.thumb.H <= 0 {
			return
		}
		sb.drag = true
		if ev.Y >= sb.thumb.Y && ev.Y <= sb.thumb.Y+sb.thumb.H {
			sb.grab = ev.Y - sb.thumb.Y
		} else {
			sb.grab = sb.thumb.H / 2
			sb.dragTo(ev.Y)
		}
		sb.repaint()
	case ui.PointerMove:
		if sb.drag {
			sb.dragTo(ev.Y)
		}
	case ui.PointerRelease, ui.PointerCancel:
		if sb.drag {
			sb.drag = false
			sb.repaint()
		}
	}
}

// dragTo scrolls the diff so the thumb's top sits at y (the pointer's
// place in the bar) less the grab offset, kept inside the bar's travel.
func (sb *diffScrollbar) dragTo(y float32) {
	_, length, maxY, ok := diffScrollMetrics(sb.d, sb.boxH)
	if !ok || maxY <= 0 {
		return
	}
	room := sb.boxH - 2*diffBarInset - length
	if room <= 0 {
		return
	}
	top := y - sb.grab
	if top < diffBarInset {
		top = diffBarInset
	}
	if top > diffBarInset+room {
		top = diffBarInset + room
	}
	sb.d.SetScrollY(float64((top-diffBarInset)/room) * maxY)
}

// wheel scrolls the diff with the wheel over the bar, as over the diff.
func (sb *diffScrollbar) wheel(ev ui.ScrollEvent) bool {
	if sb.d == nil || ev.DY == 0 {
		return false
	}
	sb.d.SetScrollY(sb.d.ScrollY() + float64(ev.DY))
	return true
}
