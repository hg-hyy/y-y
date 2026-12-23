// Diff: the minimap beside the diff viewer, drawn by the app itself. It
// is the other side of the minimap switch: with the switch on the diff
// shows this column of change marks with the part in view boxed, and the
// plain scroll bar stays hidden; with it off the scroll bar shows and no
// minimap does. A mark is green where the new text has lines the old one
// did not, red where a change only took lines away.
package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// The diff minimap's sizes: its column beside the diff, the room above and
// below its marks, the shortest the view's box gets and the thinnest a
// mark is drawn.
const (
	diffMiniW       float32 = 56
	diffMiniInset   float32 = 4
	diffMiniBoxMin  float32 = 10
	diffMiniMarkMin float32 = 2
)

// diffMinimap is the diff viewer's minimap: the viewer it shows, the
// element it painted last, and whether the pointer rests on it or drags
// it. The box, the view's box and the scale are from the last paint, in
// the column's own coordinates, where the pointer events come.
type diffMinimap struct {
	d     *editor.DiffState
	el    ui.Element
	hover bool
	drag  bool
	grab  float32 // pointer's offset from the view box's top while dragged
	boxH  float32
	box   ui.Rect
	maxY  float64
	scale float64 // the column's DIPs per DIP of the diff
}

// reset starts the minimap on a new viewer: nothing hovered or dragged, no
// geometry from the viewer before.
func (mm *diffMinimap) reset(d *editor.DiffState) {
	*mm = diffMinimap{d: d}
}

// repaint asks for the minimap to paint again after the viewer scrolled,
// so the view's box follows it.
func (mm *diffMinimap) repaint() {
	if mm.el.Valid() {
		mm.el.Repaint()
	}
}

// view builds the minimap's element: it paints the marks and the view's
// box and takes the pointer, the wheel and hover.
func (mm *diffMinimap) view() ui.Element {
	el := ui.Box().Style(s.Width(diffMiniW), s.Height(s.Fill), s.NoShrink(true)).
		Role(ui.RoleScroll).Label(tr("Diff minimap", "改动小地图")).
		OnHover(func(in bool) {
			mm.hover = in
			mm.repaint()
		}).
		OnPointer(mm.pointer).
		OnScroll(mm.wheel).
		Draw(mm.paint)
	mm.el = el
	return el
}

// paint draws every change of the diff as a mark along the column, then
// the part in view as a box whose border lifts while the pointer is on or
// drags it, and keeps the geometry the pointer math reads.
func (mm *diffMinimap) paint(p *ui.Painter, r ui.Rect) {
	mm.boxH = r.H
	mm.box, mm.maxY, mm.scale = ui.Rect{}, 0, 0
	if mm.d == nil || mm.d.New == nil {
		return
	}
	view := mm.d.ViewportHeight()
	content := mm.d.LineTop(editor.DiffNew, mm.d.New.LineCount())
	room := r.H - 2*diffMiniInset
	if view <= 0 || room <= 0 || content <= 0 {
		return
	}
	scale := float64(room) / content
	mm.scale = scale
	at := func(y float64) float32 { return r.Y + diffMiniInset + float32(y*scale) }
	x, w := r.X+diffMiniInset, r.W-2*diffMiniInset
	for _, h := range mm.d.Hunks() {
		if h.NewEnd > h.NewStart {
			top, bottom := at(mm.d.LineTop(editor.DiffNew, h.NewStart)), at(mm.d.LineTop(editor.DiffNew, h.NewEnd))
			if bottom-top < diffMiniMarkMin {
				bottom = top + diffMiniMarkMin
			}
			p.Fill(ui.Rect{X: x, Y: top, W: w, H: bottom - top}, fgStepAdd, 1)
		} else if h.OldEnd > h.OldStart {
			top := at(mm.d.LineTop(editor.DiffNew, h.NewStart))
			p.Fill(ui.Rect{X: x, Y: top, W: w, H: diffMiniMarkMin}, fgDanger, 1)
		}
	}
	if content <= float64(view)+0.5 {
		return
	}
	mm.maxY = content - float64(view)
	boxH := float32(float64(view) * scale)
	if boxH < diffMiniBoxMin {
		boxH = diffMiniBoxMin
	}
	if boxH > room {
		boxH = room
	}
	y := mm.d.ScrollY()
	if y < 0 {
		y = 0
	}
	if y > mm.maxY {
		y = mm.maxY
	}
	top := diffMiniInset + (room-boxH)*float32(y/mm.maxY)
	mm.box = ui.Rect{X: 1, Y: top, W: r.W - 2, H: boxH}
	c := fgBorder
	if mm.hover || mm.drag {
		c = fgMuted
	}
	p.Border(ui.Rect{X: r.X + 1, Y: r.Y + top, W: r.W - 2, H: boxH}, c, 1, 2)
}

// pointer drags the view's box, and a press elsewhere on the column centers
// the box on the pointer and drags it from there.
func (mm *diffMinimap) pointer(ev ui.PointerEvent) {
	if ev.Button != 0 && (ev.Kind == ui.PointerPress || ev.Kind == ui.PointerMove) {
		return
	}
	switch ev.Kind {
	case ui.PointerPress:
		if mm.d == nil || mm.scale <= 0 || mm.box.H <= 0 {
			return
		}
		mm.drag = true
		if ev.Y >= mm.box.Y && ev.Y <= mm.box.Y+mm.box.H {
			mm.grab = ev.Y - mm.box.Y
		} else {
			mm.grab = mm.box.H / 2
			mm.dragTo(ev.Y)
		}
		mm.repaint()
	case ui.PointerMove:
		if mm.drag {
			mm.dragTo(ev.Y)
		}
	case ui.PointerRelease, ui.PointerCancel:
		if mm.drag {
			mm.drag = false
			mm.repaint()
		}
	}
}

// dragTo scrolls the diff so the view's box's top sits at y (the pointer's
// place in the column) less the grab offset, kept inside the column's
// travel.
func (mm *diffMinimap) dragTo(y float32) {
	if mm.d == nil || mm.scale <= 0 || mm.maxY <= 0 || mm.box.H <= 0 {
		return
	}
	travel := mm.boxH - 2*diffMiniInset - mm.box.H
	if travel <= 0 {
		return
	}
	top := y - mm.grab - diffMiniInset
	if top < 0 {
		top = 0
	}
	if top > travel {
		top = travel
	}
	mm.d.SetScrollY(float64(top/travel) * mm.maxY)
}

// wheel scrolls the diff with the wheel over the minimap, as over the diff.
func (mm *diffMinimap) wheel(ev ui.ScrollEvent) bool {
	if mm.d == nil || ev.DY == 0 {
		return false
	}
	mm.d.SetScrollY(mm.d.ScrollY() + float64(ev.DY))
	return true
}
