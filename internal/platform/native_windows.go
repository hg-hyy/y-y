//go:build windows && amd64

package platform

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"yy/internal/applog"
	"yy/internal/yyhome"
)

// ghosttyVTGZ is libghostty-vt for Windows on x86-64, gzip compressed and
// embedded so that a release is one yy.exe: the terminal plugin loads the
// library at run time, and `mygo build` would otherwise copy ghostty-vt.dll
// next to the executable. It is the build named in
// github.com/egoist/mygo/plugins/terminal/mygo-plugin.json
// (libghostty-vt-windows-amd64.dll, SHA-256 53e8e2dd…). The DLL is 2.2 MB
// and packs to 0.9 MB; gzip is linked for the updater and net/http, so the
// decoder costs no code. To update it, copy the newer DLL over
// native/windows_amd64/ghostty-vt.dll, update ghosttyVTSum and
// ghosttyVTSize, and run `python -B scripts/pack_native.py` to write
// ghostty-vt.dll.gz.
//
//go:embed native/windows_amd64/ghostty-vt.dll.gz
var ghosttyVTGZ []byte

const (
	// ghosttyVTSum is the SHA-256 of the decompressed library, which names
	// the copy kept in the user's cache.
	ghosttyVTSum = "53e8e2dd979702e8f2c48107af19be5a76efc2e88eb7cf1097218e899665da41"
	// ghosttyVTSize is the decompressed library's size in bytes.
	ghosttyVTSize = 2173952
)

// ghosttyVT decompresses the embedded library.
func ghosttyVT() ([]byte, error) {
	zr, err := gzip.NewReader(bytes.NewReader(ghosttyVTGZ))
	if err != nil {
		return nil, err
	}
	defer zr.Close()
	data, err := io.ReadAll(zr)
	if err != nil {
		return nil, err
	}
	if len(data) != ghosttyVTSize {
		return nil, fmt.Errorf("terminal library is %d bytes, want %d", len(data), ghosttyVTSize)
	}
	return data, nil
}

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
	if st, err := os.Stat(path); err == nil && st.Size() == ghosttyVTSize {
		// The cache is in the user's own profile; still, only a copy that
		// matches the embedded bytes is used, so a damaged or replaced
		// file is written again instead of loaded.
		if data, err := os.ReadFile(path); err == nil && fileSum(data) == ghosttyVTSum {
			_ = os.Setenv("MYGO_GHOSTTY_VT", path)
			return
		}
	}
	data, err := ghosttyVT()
	if err != nil {
		applog.Printf("terminal library not embedded: %v", err)
		return
	}
	if err := writeNative(path, data); err != nil {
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
	data, err := ghosttyVT()
	if err != nil {
		return "", err
	}
	if err := writeNative(path, data); err != nil {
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
