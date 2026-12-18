//go:build !(windows && amd64)

package platform

// PrepareNativeTerminal does nothing here: the terminal library is not
// embedded for this platform, so the terminal plugin finds it among the
// app's resources (where `mygo build` copies it) or downloads it into the
// user's cache.
func PrepareNativeTerminal() {}

// NativeLibraryPath has nothing to write on this platform.
func NativeLibraryPath(dir string) (string, error) { return "", nil }
