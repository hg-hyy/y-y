package app

import (
	_ "embed"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// logoPNG is the icon's 1024-pixel master. The sidebar and reply marks draw
// from it rather than from the tray's small copy: the UI renderer shrinks
// the master smoothly to whatever DPI asks for, so the mark stays sharp and
// its rounded corners stay clear.
//
//go:embed resources/icon.png
var logoPNG []byte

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
