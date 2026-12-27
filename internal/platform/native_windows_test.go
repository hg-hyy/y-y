//go:build windows && amd64

package platform

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

// TestEmbeddedGhosttyVT checks that the embedded terminal library is the
// build the plugin's manifest names, and that the compressed copy matches
// the DLL the repository keeps beside it, so the cache's name and the bytes
// written there agree.
func TestEmbeddedGhosttyVT(t *testing.T) {
	data, err := ghosttyVT()
	if err != nil {
		t.Fatal(err)
	}
	if got := fileSum(data); got != ghosttyVTSum {
		t.Fatalf("embedded ghostty-vt.dll is %s, want %s", got, ghosttyVTSum)
	}
	onDisk, err := os.ReadFile(filepath.Join("native", "windows_amd64", "ghostty-vt.dll"))
	if err != nil {
		t.Fatalf("the repository's ghostty-vt.dll: %v", err)
	}
	if !bytes.Equal(onDisk, data) {
		t.Fatal("ghostty-vt.dll.gz is stale: run python -B scripts/pack_native.py")
	}
}

// TestPrepareNativeTerminal checks that starting up writes the embedded
// library into the user's cache, named by its hash, and points the
// terminal plugin at it; a second start reuses the cached copy.
func TestPrepareNativeTerminal(t *testing.T) {
	cache := t.TempDir()
	t.Setenv("LOCALAPPDATA", cache)
	t.Setenv("MYGO_GHOSTTY_VT", "")
	wantData, err := ghosttyVT()
	if err != nil {
		t.Fatal(err)
	}

	PrepareNativeTerminal()
	want := filepath.Join(cache, "yy", "natives", ghosttyVTSum, "ghostty-vt.dll")
	if got := os.Getenv("MYGO_GHOSTTY_VT"); got != want {
		t.Fatalf("MYGO_GHOSTTY_VT is %q, want %q", got, want)
	}
	got, err := os.ReadFile(want)
	if err != nil {
		t.Fatalf("cached library: %v", err)
	}
	if !bytes.Equal(got, wantData) {
		t.Fatal("the cached library differs from the embedded one")
	}

	// The cache is reused on the next start.
	os.Setenv("MYGO_GHOSTTY_VT", "")
	PrepareNativeTerminal()
	if got := os.Getenv("MYGO_GHOSTTY_VT"); got != want {
		t.Fatalf("MYGO_GHOSTTY_VT is %q after a cached start, want %q", got, want)
	}

	// A cache file that does not match the embedded bytes is written again.
	bad := make([]byte, ghosttyVTSize)
	if err := os.WriteFile(want, bad, 0o644); err != nil {
		t.Fatal(err)
	}
	os.Setenv("MYGO_GHOSTTY_VT", "")
	PrepareNativeTerminal()
	got, err = os.ReadFile(want)
	if err != nil {
		t.Fatalf("rewritten library: %v", err)
	}
	if !bytes.Equal(got, wantData) {
		t.Fatal("a damaged cached library was not written again")
	}
}
