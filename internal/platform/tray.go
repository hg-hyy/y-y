package platform

import _ "embed"

// TrayIcon is the icon of the notification area, drawn with the app's.
//
//go:embed resources/tray.png
var trayIcon []byte

// TrayIcon returns the notification area icon.
func TrayIcon() []byte { return trayIcon }

// StaysInTray says whether a window close is a hide rather than a quit:
// while yy has an icon and no quit is under way, the window goes to the
// tray.
func StaysInTray(hasTray, quitting bool) bool { return hasTray && !quitting }
