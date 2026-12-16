//go:build !windows

package main

// ensureHeadlessStdio is a no-op outside Windows: stdout and stdin are
// inherited as usual.
func ensureHeadlessStdio() {}
