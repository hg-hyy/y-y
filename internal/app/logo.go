package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// logoButton is the yy mark at the sidebar's bottom left: a click opens the
// settings.
func (a *app) logoButton() {
	ui.ButtonBase().Label("Settings").Tooltip(tr("Settings", "设置")).
		OnClick(a.openSettings).
		Style(s.Width(26), s.Height(26), s.Radius(7), s.Cursor(s.CursorPointer),
			s.Hover(s.Opacity(0.85))).
		Children(func() {
			if a.logo != nil {
				ui.Image(a.logo).Style(s.Width(20), s.Height(20))
				return
			}
			ui.Text("yy").Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(fgAccent))
		})
}
