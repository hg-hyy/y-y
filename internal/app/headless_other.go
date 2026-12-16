//go:build !windows

package app

// ensureHeadlessStdio is a no-op outside Windows: stdout and stdin are
// inherited as usual.
func ensureHeadlessStdio() {}
