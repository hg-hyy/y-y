//go:build windows && amd64

package platform

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
)

// TestEmbeddedGhosttyVT checks that the embedded terminal library is the
// build the plugin's manifest names, so the cache's name and the bytes
// written there agree.
func TestEmbeddedGhosttyVT(t *testing.T) {
	if len(ghosttyVT) == 0 {
		t.Fatal("the embedded ghostty-vt.dll is empty")
	}
	sum := sha256.Sum256(ghosttyVT)
	if got := hex.EncodeToString(sum[:]); got != ghosttyVTSum {
		t.Fatalf("embedded ghostty-vt.dll is %s, want %s", got, ghosttyVTSum)
	}
}

// TestPrepareNativeTerminal checks that starting up writes the embedded
// library into the user's cache, named by its hash, and points the
// terminal plugin at it; a second start reuses the cached copy.
func TestPrepareNativeTerminal(t *testing.T) {
	cache := t.TempDir()
	t.Setenv("LOCALAPPDATA", cache)
	t.Setenv("MYGO_GHOSTTY_VT", "")

	PrepareNativeTerminal()
	want := filepath.Join(cache, "yy", "natives", ghosttyVTSum, "ghostty-vt.dll")
	if got := os.Getenv("MYGO_GHOSTTY_VT"); got != want {
		t.Fatalf("MYGO_GHOSTTY_VT is %q, want %q", got, want)
	}
	got, err := os.ReadFile(want)
	if err != nil {
		t.Fatalf("cached library: %v", err)
	}
	if !bytes.Equal(got, ghosttyVT) {
		t.Fatal("the cached library differs from the embedded one")
	}

	// The cache is reused on the next start.
	os.Setenv("MYGO_GHOSTTY_VT", "")
	PrepareNativeTerminal()
	if got := os.Getenv("MYGO_GHOSTTY_VT"); got != want {
		t.Fatalf("MYGO_GHOSTTY_VT is %q after a cached start, want %q", got, want)
	}

	// A cache file that does not match the embedded bytes is written again.
	bad := make([]byte, len(ghosttyVT))
	if err := os.WriteFile(want, bad, 0o644); err != nil {
		t.Fatal(err)
	}
	os.Setenv("MYGO_GHOSTTY_VT", "")
	PrepareNativeTerminal()
	got, err = os.ReadFile(want)
	if err != nil {
		t.Fatalf("rewritten library: %v", err)
	}
	if !bytes.Equal(got, ghosttyVT) {
		t.Fatal("a damaged cached library was not written again")
	}
}
