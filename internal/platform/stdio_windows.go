//go:build windows

package platform

import (
	"os"
	"syscall"
)

var (
	kernel32      = syscall.NewLazyDLL("kernel32.dll")
	attachConsole = kernel32.NewProc("AttachConsole")
)

// EnsureHeadlessStdio makes sure a GUI-subsystem build still has usable
// stdout, stderr and stdin when started from a console: a redirected handle
// is kept as it is, and otherwise the parent console is attached.
func EnsureHeadlessStdio() {
	if _, err := os.Stdout.Stat(); err == nil {
		return
	}
	// ATTACH_PARENT_PROCESS
	_, _, _ = attachConsole.Call(uintptr(0xFFFFFFFF))
	if f, err := os.OpenFile("CONOUT$", os.O_WRONLY, 0); err == nil {
		os.Stdout = f
		if _, err := os.Stderr.Stat(); err != nil {
			os.Stderr = f
		}
	}
	if _, err := os.Stdin.Stat(); err != nil {
		if f, err := os.OpenFile("CONIN$", os.O_RDONLY, 0); err == nil {
			os.Stdin = f
		}
	}
}
