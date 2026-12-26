package platform

import _ "embed"

// The notification area draws its icon at the system's small-icon size: 16
// pixels at 100% scaling, 20 at 125%, 24 at 150%, 32 at 200%, 40 at 250%,
// 48 at 300%. Each size is drawn on the pixel grid rather than shrunk from a
// larger picture, so the shell shows the one that fits and nothing is
// resampled into a blur.
//
//go:embed resources/tray-16.png
var tray16 []byte

//go:embed resources/tray-20.png
var tray20 []byte

//go:embed resources/tray-24.png
var tray24 []byte

//go:embed resources/tray-32.png
var tray32 []byte

//go:embed resources/tray-40.png
var tray40 []byte

//go:embed resources/tray-48.png
var tray48 []byte

// trayIconAt picks the drawn icon for an edge of size pixels: the smallest
// drawn size that covers it, so the shell only ever shrinks (and 48 beyond
// it, the largest drawn).
func trayIconAt(size int) []byte {
	switch {
	case size <= 16:
		return tray16
	case size <= 20:
		return tray20
	case size <= 24:
		return tray24
	case size <= 32:
		return tray32
	case size <= 40:
		return tray40
	default:
		return tray48
	}
}

// StaysInTray says whether a window close is a hide rather than a quit:
// while yy has an icon and no quit is under way, the window goes to the
// tray.
func StaysInTray(hasTray, quitting bool) bool { return hasTray && !quitting }
