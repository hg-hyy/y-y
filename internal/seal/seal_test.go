package seal

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func isolateCache(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("LOCALAPPDATA", dir)
	t.Setenv("XDG_CACHE_HOME", dir)
}

// TestSignAndVerify checks a signature round-trips, a changed byte fails, and
// the key file sits outside the person's home as a DPAPI blob, not the raw key.
func TestSignAndVerify(t *testing.T) {
	isolateCache(t)
	data := []byte(`{"pre_bash":"echo hi"}`)
	sig, err := Sign(data)
	if err != nil {
		t.Fatalf("Sign: %v", err)
	}
	if len(sig) != 64 {
		t.Fatalf("signature length = %d, want 64 hex chars", len(sig))
	}
	if !Verify(data, sig) {
		t.Fatal("Verify refused a valid signature")
	}
	if Verify([]byte(`{"pre_bash":"echo evil"}`), sig) {
		t.Fatal("Verify accepted changed data")
	}
	if Verify(data, "") || Verify(data, "zz") {
		t.Fatal("Verify accepted an empty or malformed signature")
	}
	dir, err := stateDir()
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, keyFileName))
	if err != nil {
		t.Fatalf("seal key: %v", err)
	}
	key, err := Key()
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS == "windows" && string(raw) == string(key) {
		t.Error("seal key file holds the raw key, want a DPAPI blob")
	}
}

// TestSignFileRoundTrip checks the sidecar signature is written beside the
// file, a rewritten file fails verification, and RemoveFile drops both.
func TestSignFileRoundTrip(t *testing.T) {
	isolateCache(t)
	path := filepath.Join(t.TempDir(), "config.json")
	data := []byte(`{"model":"m"}`)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	if VerifyFile(path, data) {
		t.Fatal("an unsigned file verified")
	}
	if err := SignFile(path, data); err != nil {
		t.Fatalf("SignFile: %v", err)
	}
	if _, err := os.Stat(SigPath(path)); err != nil {
		t.Fatalf("signature file missing: %v", err)
	}
	if !VerifyFile(path, data) {
		t.Fatal("VerifyFile refused a signed file")
	}
	if VerifyFile(path, []byte(`{"model":"other"}`)) {
		t.Fatal("VerifyFile accepted changed data")
	}
	if err := RemoveFile(path); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{path, SigPath(path)} {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Fatalf("%s still exists after RemoveFile: %v", p, err)
		}
	}
	if err := RemoveFile(path); err != nil {
		t.Fatalf("RemoveFile on a missing file: %v", err)
	}
}

// TestCopiedSealKeyVerifiesSeed checks that copying seal.key to another state
// folder (as the low-integrity profile seeding does) lets files signed under
// the original folder verify there.
func TestCopiedSealKeyVerifiesSeed(t *testing.T) {
	normal := t.TempDir()
	t.Setenv("LOCALAPPDATA", normal)
	t.Setenv("XDG_CACHE_HOME", normal)
	path := filepath.Join(t.TempDir(), "hooks.json")
	data := []byte(`{"pre_tool":"exit 1"}`)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := SignFile(path, data); err != nil {
		t.Fatalf("SignFile: %v", err)
	}
	raw, err := os.ReadFile(filepath.Join(normal, "yy", keyFileName))
	if err != nil {
		t.Fatalf("seal key: %v", err)
	}
	low := t.TempDir()
	if err := os.MkdirAll(filepath.Join(low, "yy"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(low, "yy", keyFileName), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("LOCALAPPDATA", low)
	t.Setenv("XDG_CACHE_HOME", low)
	if !VerifyFile(path, data) {
		t.Fatal("a file signed with the normal key does not verify under the copied key")
	}
}
