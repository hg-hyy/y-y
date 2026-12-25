// The button that brings the thread back to its end while the reader is
// scrolled away from it.
package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"yy/internal/ui/kit"
)

// scrollEndSize is the diameter of the button that scrolls back to the end.
const scrollEndSize float32 = 36

// scrollEndButton floats at the bottom of the thread while the reader is
// scrolled away from its end: a round button with a down arrow that goes
// back to the latest message and starts following again.
func (a *app) scrollEndButton() {
	ui.Show(func() bool {
		return a.list != nil && a.list.Valid() && !a.list.AtEnd()
	}, func() {
		ui.ButtonBase().
			Label(tr("Scroll to the latest message", "滚动到底部")).
			Tooltip(tr("Scroll to the latest message", "滚动到底部")).
			OnClick(a.scrollToEnd).
			Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Bottom(14),
				s.Width(scrollEndSize), s.Height(scrollEndSize), s.Radius(scrollEndSize/2),
				s.MarginX(s.AutoMargin), s.Background(bgCard), s.BorderWidth(1), s.BorderColor(fgBorder),
				s.Shadow(s.BoxShadow{Y: 2, Blur: 10, Color: s.RGBA(0, 0, 0, 0.16)}),
				s.Cursor(s.CursorPointer), s.Hover(s.Background(bgFieldHover))).
			Children(func() {
				ui.Icon(kit.ArrowDownIcon).Style(s.FontSize(18), s.TextColor(fgMuted))
			})
	}, nil)
}

// scrollToEnd scrolls the thread back to its latest message and follows its
// end again, as wheeling down to the end does.
func (a *app) scrollToEnd() {
	a.pinned = true
	a.pinToEnd()
}
