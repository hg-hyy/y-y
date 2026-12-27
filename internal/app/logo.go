package app

import (
	_ "embed"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// logoPNG is the icon's 256-pixel master. The sidebar and reply marks draw
// from it rather than from the tray's small copy: the UI renderer shrinks
// the master smoothly to whatever DPI asks for, so the mark stays sharp and
// its rounded corners stay clear. 256 pixels is the largest size Windows asks
// an icon for and twice the 128-pixel bitmap the window decodes, and the
// file is a quarter of the 1024-pixel master's size.
//
//go:embed resources/icon.png
var logoPNG []byte

// logoButton is the yy mark at the sidebar's bottom left: a click opens the
// settings.
func (a *app) logoButton() {
	ui.ButtonBase().Label("Settings").Tooltip(tr("Settings", "设置")).
		OnClick(a.openSettings).
		Style(s.Width(32), s.Height(32), s.Radius(8), s.Cursor(s.CursorPointer),
			s.Hover(s.Opacity(0.85))).
		Children(func() {
			if a.logo != nil {
				ui.Image(a.logo).Style(s.Width(24), s.Height(24))
				return
			}
			ui.Text("yy").Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(fgAccent))
		})
}
