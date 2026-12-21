// The one geometry of a reply's process rows: the steps, the thinking fold
// and the status lines all start their text at the same place, with a mark
// column on the left.
package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Geometry of the process rows, in DIPs: a 24 mark column, an 8 gap, and
// the text column, each row at least 32 tall. A pressable row's highlight
// bleeds 8 past the row on both sides so it reads as a band, not a box
// around the words.
const (
	streamMarkCol   float32 = 24
	streamRowGap    float32 = 8
	streamRowHeight float32 = 32
	streamRowBleed  float32 = 8
)

// streamRow lays out one process row: mark draws the glyph centered in the
// 24 DIP mark column (nil for none), and body fills the text column. When
// onClick is set the whole row is the press target: label names it for
// assistive technology, tooltip explains it, and its hover highlight
// bleeds streamRowBleed past the row on both sides. Pressable and plain
// rows share the same columns.
func streamRow(mark func(), body func(), label string, tooltip func() string, onClick func()) ui.Element {
	content := func() {
		ui.Box().Style(s.Width(streamMarkCol), s.Height(streamMarkCol), s.NoShrink(true),
			s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			if mark != nil {
				mark()
			}
		})
		ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.Gap(6)).Children(func() {
			if body != nil {
				body()
			}
		})
	}
	if onClick == nil {
		return ui.Row().Style(s.Width(s.Fill), s.MinHeight(streamRowHeight),
			s.Align(s.Center), s.Gap(streamRowGap)).Children(content)
	}
	row := ui.ButtonBase().Label(label).OnClick(onClick)
	if tooltip != nil {
		row.Tooltip(tooltip)
	}
	// A row of its own lets the button grow into the negative margins, so
	// the highlight is 16 wider than the text column and bleeds 8 each side
	// while the mark and text columns stay put.
	return ui.Row().Style(s.Width(s.Fill)).Children(func() {
		row.Style(s.Grow(1), s.MinHeight(streamRowHeight),
			s.PaddingX(streamRowBleed), s.MarginX(-streamRowBleed),
			s.Align(s.Center), s.Justify(s.Start), s.Gap(streamRowGap),
			s.Radius(8), s.Cursor(s.CursorPointer), s.Hover(s.Background(bgField))).
			Children(content)
	})
}
