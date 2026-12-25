// The pill that brings the thread back to the start of the message cut off
// at its top.
package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"yy/internal/ui/kit"
)

// scrollStartHeight is the height of the pill that scrolls back to the start
// of the message at the top of the thread.
const scrollStartHeight float32 = 32

// scrollStartButton floats at the top of the thread while the message shown
// there starts above it: a pill with an up arrow that scrolls back to that
// message's start, as the reader goes through a long reply.
func (a *app) scrollStartButton() {
	ui.Show(func() bool {
		_, ok := a.cutTurn()
		return ok
	}, func() {
		ui.ButtonBase().
			Label(tr("Back to the start of this message", "回到本条开头")).
			Tooltip(tr("Back to the start of this message", "回到本条开头")).
			OnClick(a.scrollToTurnStart).
			Style(s.Attach(s.AnchorTop, s.AnchorTop), s.Top(12),
				s.Height(scrollStartHeight), s.PaddingX(14), s.Radius(scrollStartHeight/2),
				s.Gap(6), s.Align(s.Center),
				s.Background(bgCard), s.BorderWidth(1), s.BorderColor(fgBorder),
				s.Shadow(s.BoxShadow{Y: 2, Blur: 10, Color: s.RGBA(0, 0, 0, 0.16)}),
				s.Cursor(s.CursorPointer), s.Hover(s.Background(bgFieldHover))).
			Children(func() {
				ui.Icon(kit.ArrowUpIcon).Style(s.FontSize(15), s.TextColor(fgMuted))
				ui.Text(tr("Back to the start of this message", "回到本条开头")).
					Style(s.FontSize(13), s.TextColor(fgText))
			})
	}, nil)
}

// cutTurn returns the index of the message whose top is above the thread's
// viewport, if any: the message the reader is part way through.
func (a *app) cutTurn() (int, bool) {
	if a.scroll == nil || a.list == nil || !a.list.Valid() {
		return 0, false
	}
	// Reading where the list is scrolled makes the pill follow the wheel
	// and a reply growing past the window.
	_ = a.scroll.Y()
	first, _ := a.list.Visible()
	turns := a.turns.Get()
	if first < 0 || first >= len(turns) {
		return 0, false
	}
	row := turns[first].row
	if !row.Valid() {
		return 0, false
	}
	top := a.list.Bounds().Y
	if r := row.Bounds(); r.H > 0 && r.Y < top-0.5 {
		return first, true
	}
	return 0, false
}

// scrollToTurnStart scrolls the thread back to the start of the message
// whose top is above its viewport.
func (a *app) scrollToTurnStart() {
	if i, ok := a.cutTurn(); ok {
		// Leaving the end for the start of a message stops following the
		// end, as the wheel does; landing at the end starts it again.
		a.pinned = false
		a.list.ScrollTo(i, s.Start)
	}
}
