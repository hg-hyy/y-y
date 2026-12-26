//go:build !windows

package platform

// TrayIcon returns the notification area icon: the largest drawn size, which
// the bars of other systems scale to theirs.
func TrayIcon() []byte { return tray32 }
