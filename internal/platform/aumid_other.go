//go:build !windows

package platform

// SetAppUserModelID does nothing here: other platforms have no
// AppUserModelID, the Windows shell's name for a process's taskbar group.
func SetAppUserModelID(string) error { return nil }
