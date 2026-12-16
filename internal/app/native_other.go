//go:build !(windows && amd64)

package app

// prepareNativeTerminal does nothing here: the terminal library is not
// embedded for this platform, so the terminal plugin finds it among the
// app's resources (where `mygo build` copies it) or downloads it into the
// user's cache.
func prepareNativeTerminal() {}

// nativeLibraryPath has nothing to write on this platform.
func nativeLibraryPath(dir string) (string, error) { return "", nil }
