//go:build windows

package platform

import "syscall"

var (
	modKernel32                 = syscall.NewLazyDLL("kernel32.dll")
	procSetThreadExecutionState = modKernel32.NewProc("SetThreadExecutionState")
)

const (
	esContinuous     = 0x80000000
	esSystemRequired = 0x00000001
)

// SetKeepAwake stops the system from sleeping while on is true (the display
// may still turn off). Call it on a long-lived thread: the flag belongs to
// the calling thread.
func SetKeepAwake(on bool) {
	if on {
		_, _, _ = procSetThreadExecutionState.Call(esContinuous | esSystemRequired)
		return
	}
	_, _, _ = procSetThreadExecutionState.Call(esContinuous)
}
