//go:build !windows

package platform

// EnsureHeadlessStdio is a no-op outside Windows: stdout and stdin are
// inherited as usual.
func EnsureHeadlessStdio() {}
