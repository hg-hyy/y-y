package platform

import "github.com/egoist/mygo"

// SyncWindowButtons draws the window controls for the background under
// them: white glyphs over the dark theme, dark ones over the light,
// whatever the desktop's appearance. It runs as the theme changes, and once
// the window exists.
func SyncWindowButtons(win *mygo.Window, dark bool) {
	if win == nil {
		return
	}
	if dark {
		win.SetWindowButtonsTheme(mygo.ThemeDark)
		return
	}
	win.SetWindowButtonsTheme(mygo.ThemeLight)
}
