// The cards the settings pages are made of: a heading at the left above a
// rounded panel, and the same panel under a heading that opens and closes
// it, for the lists that grow long.
package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"yy/internal/ui/kit"
)

// cardFrame is the look of a settings card.
func cardFrame() s.Attr {
	return s.Of(s.Width(s.Fill), s.Padding(12, 14), s.Gap(10), s.Radius(12),
		s.Background(bgField), s.BorderWidth(1), s.BorderColor(fgLine))
}

// cardHeading is the title above a card, at its left.
func cardHeading(title string) {
	ui.Text(title).Style(s.FontSize(12.5), s.FontWeight(s.Semibold), s.TextColor(fgText))
}

// settingsSection is a titled part of a settings page: its heading above
// its body, with no card of its own.
func settingsSection(title string, body func()) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
		cardHeading(title)
		body()
	})
}

// settingsCard is one card section of a settings page: its heading above
// the card.
func settingsCard(title string, body func()) {
	settingsSection(title, func() {
		ui.Column().Style(cardFrame()).Children(body)
	})
}

// settingsCardOpen is a card section whose heading toggles its card: a
// click on the heading (or Enter or Space while it has the focus) opens
// and closes it. summary shows at the right of the heading, and action,
// when not nil, is a button at the end of the heading row.
func settingsCardOpen(title, summary string, action func(), open *ui.Signal[bool], body func()) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
		var card *ui.CollapsibleParts
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
			// The trigger joins the row it is made in, so make it here.
			card = ui.CollapsibleBase(open)
			card.Trigger.Label(title).
				Style(s.Grow(1), s.Height(26), s.Align(s.Center), s.Gap(6), s.Cursor(s.CursorPointer)).
				Children(func() {
					ui.Icon(func() *ui.SVG {
						if open.Get() {
							return kit.ChevronDownIcon
						}
						return kit.ChevronRightIcon
					}).Style(s.FontSize(11), s.TextColor(fgMuted))
					ui.Text(title).Style(s.FontSize(12.5), s.FontWeight(s.Semibold), s.TextColor(fgText))
					if summary != "" {
						ui.Spacer()
						ui.Text(summary).Style(s.FontSize(11.5), s.TextColor(fgMuted))
					}
				})
			if action != nil {
				action()
			}
		})
		// The panel joins the section column below the heading row.
		card.Panel(func(panel ui.Element) {
			panel.Style(cardFrame())
			body()
		})
	})
}

// settingsSwitch is an on/off switch bound to on: its knob sits at the
// right while on, and a click or Space or Enter while it has the focus
// turns it over. It returns the element so a caller can disable it.
func settingsSwitch(on *ui.Signal[bool], label string) ui.Element {
	return ui.ToggleBase(on).Label(label).
		Style(s.Width(36), s.Height(20), s.Radius(10), s.NoShrink(true), s.Cursor(s.CursorPointer),
			s.Background(func() s.Color {
				if on.Get() {
					return fgAccent
				}
				return fgLine
			})).
		Draw(func(p *ui.Painter, r ui.Rect) {
			knob := r.H - 4
			x := r.X + 2
			if on.Get() {
				x = r.X + r.W - knob - 2
			}
			p.Fill(ui.Rect{X: x, Y: r.Y + 2, W: knob, H: knob}, s.Hex("#FFFFFF"), knob/2)
		})
}

// recordCountText names how many records or entries a list holds.
func recordCountText(n int) string {
	if n == 1 {
		return tr("1 record", "1 条")
	}
	return itoa(n) + tr(" records", " 条")
}
