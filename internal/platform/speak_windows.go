//go:build windows

package platform

import (
	"os/exec"
	"syscall"
)

// hideWindow keeps the speech helper from opening a console window.
func hideWindow(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
}
