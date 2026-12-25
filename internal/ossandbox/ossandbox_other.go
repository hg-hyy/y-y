//go:build !windows && !linux

package ossandbox

import (
	"os/exec"
	"path/filepath"
	"runtime"
)

// writableSpellings returns the cleaned folder and, when it is a symlink, the
// real folder it leads to.
func writableSpellings(dir string) []string {
	clean := filepath.Clean(dir)
	out := []string{clean}
	if real, err := filepath.EvalSymlinks(clean); err == nil && real != "" {
		if real = filepath.Clean(real); real != clean {
			out = append(out, real)
		}
	}
	return out
}

// Supported reports whether this platform implements an OS-level sandbox.
// Linux has a Landlock backend (ossandbox_linux.go); macOS (Seatbelt) is not
// wired in yet, so callers that turn the sandbox on must fail closed here.
func Supported() bool { return false }

// Prepare cannot sandbox a child on this platform; it fails so a caller
// never runs a command believing it is sandboxed.
func Prepare(cmd *exec.Cmd, spec Spec) (func(), error) {
	return nil, ErrNotSupported
}

// ownProgramDirs returns nothing on platforms without an OS sandbox: no
// folder is relabeled there, so the folder holding yy is not special.
func ownProgramDirs() []string { return nil }

// Probe cannot pass on this platform, so a caller that requires the OS
// sandbox refuses to run commands (runtime.GOOS names the missing backend).
func Probe(spec Spec) error {
	return ErrNotSupported
}

// platformName names the platform in error messages.
func platformName() string { return runtime.GOOS }
