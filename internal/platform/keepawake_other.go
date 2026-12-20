//go:build !windows

package platform

// SetKeepAwake is a no-op outside Windows: yy's remote host is the Windows
// window process, and other platforms have no single call for this.
func SetKeepAwake(bool) {}
