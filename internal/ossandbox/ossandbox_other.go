//go:build !windows && !linux

package ossandbox

import (
	"os/exec"
	"runtime"
)

// Supported reports whether this platform implements an OS-level sandbox.
// Linux has a Landlock backend (ossandbox_linux.go); macOS (Seatbelt) is not
// wired in yet, so callers that turn the sandbox on must fail closed here.
func Supported() bool { return false }

// Prepare cannot sandbox a child on this platform; it fails so a caller
// never runs a command believing it is sandboxed.
func Prepare(cmd *exec.Cmd, spec Spec) (func(), error) {
	return nil, ErrNotSupported
}

// Probe cannot pass on this platform, so a caller that requires the OS
// sandbox refuses to run commands (runtime.GOOS names the missing backend).
func Probe(spec Spec) error {
	return ErrNotSupported
}

// platformName names the platform in error messages.
func platformName() string { return runtime.GOOS }
