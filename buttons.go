package main

import (
	"github.com/egoist/mygo"
)

// syncWindowButtons draws the window controls for the background under them:
// white glyphs over the dark theme, dark ones over the light, whatever the
// desktop's appearance. It runs as the theme changes, and once the window
// exists.
func (a *app) syncWindowButtons(dark bool) {
	if a.win == nil {
		return
	}
	if dark {
		a.win.SetWindowButtonsTheme(mygo.ThemeDark)
		return
	}
	a.win.SetWindowButtonsTheme(mygo.ThemeLight)
}
