// Diff: the minimap beside the diff viewer, drawn by the app itself. It
// is the other side of the minimap switch: with the switch on the diff
// shows this column in place of its vertical scroll bar, the lines of the
// file as rows of bars with the part in view boxed; with it off the plain
// scroll bar shows and no minimap does. A change is green where the new
// text has lines the old one did not, red where a change only took lines
// away.
package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// The diff minimap's sizes: its column beside the diff, the room above and
// below its marks, the shortest the view's box gets, the thinnest a mark
// is drawn, the width of the bar a change draws at the column's edge, the
// tint it lays over its lines, and the text's own: the height of a row of
// bars, the shortest a bar gets, the most rows painted, and the columns a
// bar's full width stands for.
const (
	diffMiniW       float32 = 56
	diffMiniInset   float32 = 4
	diffMiniBoxMin  float32 = 10
	diffMiniMarkMin float32 = 3
	diffMiniMarkW   float32 = 3
	diffMiniTint    float32 = 0.14
	diffMiniRowStep float32 = 2.5
	diffMiniBarMin  float32 = 1.5
	diffMiniMaxRows         = 600
	diffMiniCols            = 48
)

// diffMinimap is the diff viewer's minimap: the viewer it shows, the
// element it painted last, and whether the pointer rests on it or drags
// it. The box, the view's box and the scale are from the last paint, in
// the column's own coordinates, where the pointer events come; textRows
// is how many rows of the text the last paint drew.
type diffMinimap struct {
	d        *editor.DiffState
	el       ui.Element
	hover    bool
	drag     bool
	grab     float32 // pointer's offset from the view box's top while dragged
	boxH     float32
	box      ui.Rect
	maxY     float64
	scale    float64 // the column's DIPs per DIP of the diff
	textRows int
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

// view builds the minimap's element: it lies over the viewer's own
// vertical bar at the right of the diff, paints the text, the marks and
// the view's box, and takes the pointer, the wheel and hover.
func (mm *diffMinimap) view() ui.Element {
	el := ui.Box().Style(s.Position(s.Absolute), s.Top(0), s.Bottom(0), s.Right(0), s.Width(diffMiniW)).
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

// paint lays the column's ground, draws the text of the file as a bar to
// a row, every change as a mark over it, then the part in view as a box
// whose border lifts while the pointer is on or drags it, and keeps the
// geometry the pointer math reads.
func (mm *diffMinimap) paint(p *ui.Painter, r ui.Rect) {
	mm.boxH = r.H
	mm.box, mm.maxY, mm.scale, mm.textRows = ui.Rect{}, 0, 0, 0
	// The column lays its own ground: the viewer's vertical scroll bar,
	// with its green change marks, runs under it.
	p.Fill(r, bgField, 0)
	if mm.d == nil || mm.d.New == nil {
		return
	}
	view := mm.d.ViewportHeight()
	side, buf, lines := editor.DiffNew, mm.d.New, mm.d.New.LineCount()
	if lines == 0 && mm.d.Old != nil {
		// A file deleted whole: the old text is all there is to show.
		side, buf, lines = editor.DiffOld, mm.d.Old, mm.d.Old.LineCount()
	}
	content := mm.d.LineTop(side, lines)
	room := r.H - 2*diffMiniInset
	if view <= 0 || room <= 0 || content <= 0 {
		return
	}
	scale := float64(room) / content
	mm.scale = scale
	at := func(y float64) float32 { return r.Y + diffMiniInset + float32(y*scale) }
	x, w := r.X+diffMiniInset, r.W-2*diffMiniInset
	// The changes first, as a faint tint behind the text: green where the
	// new text has lines the old one did not, red where a change only took
	// lines away. The tint keeps the text readable under it; the solid bar
	// at the column's edge, over the text, is what names the change.
	type mark struct {
		top, bottom float32
		c           s.Color
	}
	var marks []mark
	for _, h := range mm.d.Hunks() {
		from, to := h.NewStart, h.NewEnd
		if side == editor.DiffOld {
			from, to = h.OldStart, h.OldEnd
		}
		c := fgStepAdd
		switch {
		case to > from:
			if h.NewEnd <= h.NewStart {
				c = fgDanger
			}
		case h.OldEnd > h.OldStart:
			c, to = fgDanger, from
		default:
			continue
		}
		top, bottom := at(mm.d.LineTop(side, from)), at(mm.d.LineTop(side, to))
		if bottom-top < diffMiniMarkMin {
			bottom = top + diffMiniMarkMin
		}
		marks = append(marks, mark{top: top, bottom: bottom, c: c})
	}
	for _, m := range marks {
		p.Fill(ui.Rect{X: x, Y: m.top, W: w, H: m.bottom - m.top}, m.c, diffMiniTint)
	}
	// The text itself: a bar to a row, from where the line's indentation
	// starts to where its columns end, so a change sits among the lines it
	// is in.
	rows := int(room / diffMiniRowStep)
	if rows > diffMiniMaxRows {
		rows = diffMiniMaxRows
	}
	for j := range rows {
		yc := (float64(j) + 0.5) * float64(diffMiniRowStep) / scale
		i := minimapLineAt(mm.d, side, lines, yc)
		if i >= lines {
			continue
		}
		start, end, ok := minimapLineSpan(buf.Line(i))
		if !ok {
			continue
		}
		bx, bw := x+start*w, (end-start)*w
		if bw < diffMiniBarMin {
			bw = diffMiniBarMin
		}
		if bx+bw > x+w {
			bw = x + w - bx
		}
		p.Fill(ui.Rect{X: bx, Y: r.Y + diffMiniInset + float32(j)*diffMiniRowStep, W: bw, H: diffMiniRowStep - 0.75},
			fgFaint, 0.5)
		mm.textRows++
	}
	// The changes' bars at the column's left edge: a narrow solid strip
	// down each change's lines, never a block across the column.
	for _, m := range marks {
		p.Fill(ui.Rect{X: x, Y: m.top, W: diffMiniMarkW, H: m.bottom - m.top}, m.c, 1)
	}
	// The part in view, boxed: the whole column while the diff fits it.
	mm.maxY = max(content-float64(view), 0)
	boxH := float32(float64(view) * scale)
	if boxH < diffMiniBoxMin {
		boxH = diffMiniBoxMin
	}
	if boxH > room {
		boxH = room
	}
	top := float32(0)
	if mm.maxY > 0 {
		y := mm.d.ScrollY()
		if y < 0 {
			y = 0
		}
		if y > mm.maxY {
			y = mm.maxY
		}
		top = (room - boxH) * float32(y/mm.maxY)
	}
	mm.box = ui.Rect{X: 1, Y: top, W: r.W - 2, H: boxH}
	c := fgBorder
	if mm.hover || mm.drag {
		c = fgMuted
	}
	p.Fill(ui.Rect{X: r.X + 1, Y: r.Y + top, W: r.W - 2, H: boxH}, fgBorder.Alpha(0.14), 2)
	p.Border(ui.Rect{X: r.X + 1, Y: r.Y + top, W: r.W - 2, H: boxH}, c, 1, 2)
}

// minimapLineAt returns the line of side that holds y, in the diff's own
// coordinates, by the lines' tops.
func minimapLineAt(d *editor.DiffState, side editor.DiffSide, lines int, y float64) int {
	lo, hi := 0, lines
	for lo < hi {
		mid := int(uint(lo+hi) >> 1)
		if d.LineTop(side, mid+1) <= y {
			lo = mid + 1
		} else {
			hi = mid
		}
	}
	return lo
}

// minimapLineSpan returns where a line's text lies across the minimap's
// width, as fractions of it: the indentation moves its start right and
// its columns set its length, lines past diffMiniCols columns pinned at
// the edge. A blank line has no span.
func minimapLineSpan(line string) (start, end float32, ok bool) {
	cols, indent := 0, 0
	inText := false
	for _, r := range line {
		w := 1
		if r == '\t' {
			w = 4
		}
		if !inText && (r == ' ' || r == '\t') {
			indent += w
		} else {
			inText = true
		}
		cols += w
		if cols >= diffMiniCols {
			cols = diffMiniCols
			break
		}
	}
	if !inText {
		return 0, 0, false
	}
	if indent > cols {
		indent = cols
	}
	start = float32(indent) / diffMiniCols
	end = float32(cols) / diffMiniCols
	if end <= start {
		end = start + 1.0/diffMiniCols
	}
	return start, end, true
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
	top := y - mm.grab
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
