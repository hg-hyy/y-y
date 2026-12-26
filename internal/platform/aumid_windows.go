//go:build windows

package platform

import (
	"fmt"
	"syscall"
	"unsafe"
)

// procSetAppUserModelID is SetCurrentProcessExplicitAppUserModelID from the
// shell: it names the process's taskbar button, jump list and Task Manager
// group.
var procSetAppUserModelID = syscall.NewLazyDLL("shell32.dll").NewProc("SetCurrentProcessExplicitAppUserModelID")

// SetAppUserModelID names the process to the Windows shell. It must run
// before the process shows a window, a tray icon or a notification: a
// process without one gets an id the shell derives from the executable's
// path, and Task Manager shows that derived id (a long hex string) as the
// group's name when the exe carries no description. The API refuses ids
// that are empty, contain spaces or are longer than 128 characters.
func SetAppUserModelID(id string) error {
	p, err := syscall.UTF16PtrFromString(id)
	if err != nil {
		return err
	}
	if hr, _, _ := procSetAppUserModelID.Call(uintptr(unsafe.Pointer(p))); hr != 0 {
		return fmt.Errorf("SetCurrentProcessExplicitAppUserModelID %q: HRESULT 0x%08x", id, uint32(hr))
	}
	return nil
}
