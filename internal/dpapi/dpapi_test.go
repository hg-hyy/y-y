package dpapi

import (
	"bytes"
	"runtime"
	"testing"
)

// TestProtectRoundTrip checks a secret survives Protect and Unprotect, and
// that on Windows the protected bytes do not contain it.
func TestProtectRoundTrip(t *testing.T) {
	secret := []byte("0123456789abcdef0123456789abcdef")
	blob, err := Protect(secret)
	if err != nil {
		t.Fatalf("Protect: %v", err)
	}
	if runtime.GOOS == "windows" && bytes.Contains(blob, secret) {
		t.Errorf("protected blob still carries the plain secret")
	}
	got, err := Unprotect(blob)
	if err != nil {
		t.Fatalf("Unprotect: %v", err)
	}
	if !bytes.Equal(got, secret) {
		t.Errorf("Unprotect = %x, want %x", got, secret)
	}
	if _, err := Protect(nil); err == nil {
		t.Errorf("Protect(empty) succeeded, want an error")
	}
	if _, err := Unprotect(nil); err == nil {
		t.Errorf("Unprotect(empty) succeeded, want an error")
	}
}

// TestUnprotectRejectsGarbage checks a damaged blob is refused.
func TestUnprotectRejectsGarbage(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("DPAPI is Windows-only")
	}
	if _, err := Unprotect([]byte("not a dpapi blob")); err == nil {
		t.Errorf("Unprotect(garbage) succeeded, want an error")
	}
}
