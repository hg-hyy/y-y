package seal

import (
	"path/filepath"
	"testing"

	"yy/internal/dpapi"
)

func TestSignFileVerifyFileRemoveFileRoundTrip(t *testing.T) {
	isolateCache(t)
	dir := t.TempDir()
	target := filepath.Join(dir, "nested", "hooks.json") // parent does not exist yet

	if VerifyFile(target, []byte("x")) {
		t.Fatal("VerifyFile true before signature exists")
	}
	if err := SignFile(target, []byte(`{"a":1}`)); err != nil {
		t.Fatalf("SignFile into new dir: %v", err)
	}
	if !VerifyFile(target, []byte(`{"a":1}`)) {
		t.Fatal("VerifyFile refused matching data")
	}
	if VerifyFile(target, []byte(`{"a":2}`)) {
		t.Fatal("VerifyFile accepted changed data")
	}
	if err := RemoveFile(target); err != nil {
		t.Fatalf("RemoveFile: %v", err)
	}
	if VerifyFile(target, []byte(`{"a":1}`)) {
		t.Fatal("VerifyFile still true after RemoveFile")
	}
	// Removing an already missing pair is a no-op.
	if err := RemoveFile(target); err != nil {
		t.Fatalf("second RemoveFile: %v", err)
	}
}

func TestOpenKeyRejectsWrongUnlockedLength(t *testing.T) {
	isolateCache(t)
	blob, err := dpapi.Protect([]byte("short-key"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := openKey(blob); err == nil {
		t.Fatal("openKey accepted non-32-byte unlocked key")
	}
	// writeAtomic into a non-existent parent directory fails cleanly.
	if err := writeAtomic(filepath.Join(t.TempDir(), "no-such-dir", "x.key"), []byte("x"), 0o600); err == nil {
		t.Fatal("writeAtomic succeeded into missing parent directory")
	}
}
