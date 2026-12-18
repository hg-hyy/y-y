// The cards the settings pages are made of: a rounded panel with its
// heading above its body, and the same panel whose heading opens and
// closes it, for the lists that grow long.
package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// settingsCard is one card section of a settings page.
func settingsCard(title string, body func()) {
	ui.Column().Style(s.Width(s.Fill), s.Padding(12, 14), s.Gap(10), s.Radius(12),
		s.Background(bgField), s.BorderWidth(1), s.BorderColor(fgLine)).Children(func() {
		ui.Text(title).Style(s.FontSize(12.5), s.FontWeight(s.Semibold), s.TextColor(fgText))
		body()
	})
}

// settingsCardOpen is a card section whose heading toggles its body: a
// click on the title (or Enter or Space while it has the focus) opens and
// closes it. summary shows at the right of the heading, and action, when
// not nil, is a button at the end of the heading row.
func settingsCardOpen(title, summary string, action func(), open *ui.Signal[bool], body func()) {
	ui.Column().Style(s.Width(s.Fill), s.Padding(12, 14), s.Gap(10), s.Radius(12),
		s.Background(bgField), s.BorderWidth(1), s.BorderColor(fgLine)).Children(func() {
		var card *ui.CollapsibleParts
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
			// The trigger joins the row it is made in, so make it here.
			card = ui.CollapsibleBase(open)
			card.Trigger.Label(title).
				Style(s.Grow(1), s.Height(26), s.Align(s.Center), s.Gap(6), s.Cursor(s.CursorPointer)).
				Children(func() {
					ui.Icon(func() *ui.SVG {
						if open.Get() {
							return chevronDownIcon
						}
						return chevronRightIcon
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
		// The panel joins the card column below the heading row.
		card.Panel(func(panel ui.Element) {
			panel.Style(s.Width(s.Fill), s.Gap(10), s.PaddingTop(2))
			body()
		})
	})
}

// recordCountText names how many records or entries a list holds.
func recordCountText(n int) string {
	if n == 1 {
		return tr("1 record", "1 条")
	}
	return itoa(n) + tr(" records", " 条")
}
