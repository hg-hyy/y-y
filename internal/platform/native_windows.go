//go:build windows && amd64

package platform

import (
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"os"
	"path/filepath"

	"yy/internal/applog"
	"yy/internal/yyhome"
)

// ghosttyVT is libghostty-vt for Windows on x86-64, embedded so that a
// release is one yy.exe: the terminal plugin loads the library at run time,
// and `mygo build` would otherwise copy ghostty-vt.dll next to the
// executable. It is the build named in
// github.com/egoist/mygo/plugins/terminal/mygo-plugin.json
// (libghostty-vt-windows-amd64.dll, SHA-256 53e8e2dd…). To update it, copy
// the newer DLL over native/windows_amd64/ghostty-vt.dll and update
// ghosttyVTSum.
//
//go:embed native/windows_amd64/ghostty-vt.dll
var ghosttyVT []byte

// ghosttyVTSum is the SHA-256 of ghosttyVT, which names the copy kept in
// the user's cache.
const ghosttyVTSum = "53e8e2dd979702e8f2c48107af19be5a76efc2e88eb7cf1097218e899665da41"

// PrepareNativeTerminal puts the embedded terminal library in the user's
// cache, once per version, and tells the terminal plugin where it is
// ($MYGO_GHOSTTY_VT, which the plugin checks before the app's resources
// and the executable's folder). When the cache cannot be written, the
// plugin's own lookup still finds a ghostty-vt.dll next to yy.exe.
func PrepareNativeTerminal() {
	if os.Getenv("MYGO_GHOSTTY_VT") != "" {
		return
	}
	dir, err := yyhome.StateDir()
	if err != nil {
		return
	}
	path := filepath.Join(dir, "natives", ghosttyVTSum, "ghostty-vt.dll")
	if st, err := os.Stat(path); err == nil && st.Size() == int64(len(ghosttyVT)) {
		// The cache is in the user's own profile; still, only a copy that
		// matches the embedded bytes is used, so a damaged or replaced
		// file is written again instead of loaded.
		if data, err := os.ReadFile(path); err == nil && fileSum(data) == ghosttyVTSum {
			_ = os.Setenv("MYGO_GHOSTTY_VT", path)
			return
		}
	}
	if err := writeNative(path, ghosttyVT); err != nil {
		applog.Printf("terminal library not cached: %v", err)
		return
	}
	_ = os.Setenv("MYGO_GHOSTTY_VT", path)
}

// NativeLibraryPath writes the embedded library into dir and returns its
// path, so that tests can point the terminal plugin at it without
// touching the user's cache or the network.
func NativeLibraryPath(dir string) (string, error) {
	path := filepath.Join(dir, "ghostty-vt.dll")
	if err := writeNative(path, ghosttyVT); err != nil {
		return "", err
	}
	return path, nil
}

// fileSum is the lowercase hex SHA-256 of data.
func fileSum(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// writeNative writes data to path through a temporary file beside it, so a
// half-written library is never loaded.
func writeNative(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), "ghostty-vt-*.dll")
	if err != nil {
		return err
	}
	name := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(name)
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(name)
		return err
	}
	if err := os.Rename(name, path); err != nil {
		os.Remove(name)
		return err
	}
	return nil
}
