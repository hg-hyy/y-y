//go:build !windows

package platform

import "os/exec"

// hideWindow does nothing here: the speech commands are terminal programs.
func hideWindow(cmd *exec.Cmd) {}
