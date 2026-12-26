//go:build windows

package platform

import "syscall"

var (
	user32              = syscall.NewLazyDLL("user32.dll")
	procGetDpiForSystem = user32.NewProc("GetDpiForSystem")
)

// TrayIcon returns the notification area icon for the system's small-icon
// size: the shell draws a tray icon at that edge and would shrink a larger
// picture into a blur, so the matching drawn size goes out instead.
func TrayIcon() []byte { return trayIconAt(smallIconSize()) }

// smallIconSize is the edge in pixels of a notification area icon: 16 at 96
// DPI, scaled with the system DPI (20 at 125%, 24 at 150%, 32 at 200%, 40 at
// 250%, 48 at 300%). GetDpiForSystem is Windows 10 1607 and later; older
// systems get 16.
func smallIconSize() int {
	if procGetDpiForSystem.Find() == nil {
		if dpi, _, _ := procGetDpiForSystem.Call(); dpi >= 96 {
			return (16*int(dpi) + 48) / 96
		}
	}
	return 16
}
