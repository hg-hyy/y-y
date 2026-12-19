//go:build !windows

package yyhome

// LowIntegrity is always false outside Windows: the low-integrity token is a
// Windows integrity-level mechanism.
func LowIntegrity() bool { return false }
