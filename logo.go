package main

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// logoButton is the yy mark at the sidebar's bottom left: a click turns the
// theme over, light for dark and dark for light.
func (a *app) logoButton() {
	ui.ButtonBase().Label("Theme").Tooltip("Switch the theme").
		OnClick(a.toggleTheme).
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

// toggleTheme turns the window from dark to light or back.
func (a *app) toggleTheme() {
	if a.c.Theme().Dark {
		a.cfg.Theme = "light"
	} else {
		a.cfg.Theme = "dark"
	}
	a.applyTheme()
	if err := a.cfg.save(); err != nil {
		a.c.Toast("Could not save the theme: " + err.Error())
	}
}
