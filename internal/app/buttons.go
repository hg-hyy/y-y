package app

import "yy/internal/platform"

// syncWindowButtons draws the window controls for the background under them:
// white glyphs over the dark theme, dark ones over the light, whatever the
// desktop's appearance. It runs as the theme changes, and once the window
// exists.
func (a *app) syncWindowButtons(dark bool) {
	platform.SyncWindowButtons(a.win, dark)
}
