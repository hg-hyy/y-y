// Dragging the top edge of the composer resizes the input field, within a
// minimum of one line and a maximum height; double-clicking the edge lets
// the field follow its text again.
package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	// composerMinH is the field's least height, one line, both while it
	// follows its text and dragged all the way down.
	composerMinH float32 = 32
	// composerMaxH is the tallest the drag lets the field grow.
	composerMaxH float32 = 320
)

// composerHeightLimit is the tallest the field may be dragged to: the
// fixed maximum, or less on a short window so the thread keeps its room.
func (a *app) composerHeightLimit() float32 {
	limit := composerMaxH
	if a.c != nil {
		if room := a.c.Size().Get().Height * 0.45; room < limit {
			limit = room
		}
	}
	if limit < composerMinH*2 {
		limit = composerMinH * 2
	}
	return limit
}

// composerFieldHeight is the field's height: the dragged one while the
// reader has dragged it, else auto, as high as its text up to eight lines.
// A dragged height past the limit, as when the window shrank, stops at it.
func (a *app) composerFieldHeight() s.Length {
	h := a.composerH.Get()
	if h <= 0 {
		return s.Auto
	}
	if limit := a.composerHeightLimit(); h > limit {
		h = limit
	}
	return s.Px(h)
}

// composerDrag is the drag of the composer's top edge in flight: where the
// pointer pressed and the field's height then.
type composerDrag struct {
	on    bool
	fromY float32
	fromH float32
}

// composerGrip is the thin handle along the top edge of the composer box:
// dragging it resizes the field, double-clicking it lets the field follow
// its text again.
func (a *app) composerGrip() {
	ui.Box().Label(tr("Resize input", "拖动调整输入框高度")).
		Tooltip(tr("Drag to resize the input; double-click to reset", "拖动调整输入框高度，双击恢复默认")).
		Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Height(8),
			s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorResizeNS)).
		OnPointer(a.dragComposerHeight).
		Children(func() {
			ui.Box().Style(s.Width(28), s.Height(3), s.Radius(2), s.Background(fgBorder))
		})
}

// dragComposerHeight resizes the field as the grip is dragged: up makes it
// taller, down shorter, between one line and composerHeightLimit.
func (a *app) dragComposerHeight(ev ui.PointerEvent) {
	switch ev.Kind {
	case ui.PointerPress:
		if ev.Button != 0 {
			return
		}
		if ev.Clicks >= 2 {
			a.composerH.Set(0)
			a.composerDrag.on = false
			return
		}
		a.composerDrag.on = true
		a.composerDrag.fromY = ev.Window.Y
		a.composerDrag.fromH = a.composerStartHeight()
	case ui.PointerMove:
		if !a.composerDrag.on {
			return
		}
		a.setComposerHeight(a.composerDrag.fromH - (ev.Window.Y - a.composerDrag.fromY))
	case ui.PointerRelease, ui.PointerCancel:
		if !a.composerDrag.on {
			return
		}
		a.composerDrag.on = false
		// Typing goes on after a resize: the field takes the keys again.
		if a.field != nil && a.field.Valid() {
			a.field.Focus()
		}
	}
}

// composerStartHeight is the field's height when a drag starts: the one
// the reader dragged it to, or the height it shows at while following its
// text.
func (a *app) composerStartHeight() float32 {
	if h := a.composerH.Peek(); h > 0 {
		if limit := a.composerHeightLimit(); h > limit {
			h = limit
		}
		return h
	}
	if a.field != nil && a.field.Valid() {
		if h := a.field.Bounds().H; h > 0 {
			return h
		}
	}
	return composerMinH
}

// setComposerHeight clamps h between one line and the limit and stores it.
func (a *app) setComposerHeight(h float32) {
	if h < composerMinH {
		h = composerMinH
	}
	if limit := a.composerHeightLimit(); h > limit {
		h = limit
	}
	a.composerH.Set(h)
}
