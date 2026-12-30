package app

import (
	"os"
	"strings"
	"testing"
)

// TestRemoteDefaultListenIsReachable checks a fresh config opens remote
// access on all interfaces so a phone on the LAN can reach the pairing QR,
// while remote access itself remains off.
func TestRemoteDefaultListenIsReachable(t *testing.T) {
	def := defaultConfig()
	if def.Remote.enabled() {
		t.Fatal("remote access is on by default")
	}
	if got := def.Remote.listen(); got != "0.0.0.0:8788" {
		t.Fatalf("default remote listen = %q, want 0.0.0.0:8788", got)
	}
}

// TestLegacyLoopbackListenMigratesToLAN checks a config saved by an older
// version with the 127.0.0.1:8765 default loads on the LAN address instead,
// so a scanned QR no longer sends the phone to its own loopback; the old
// saved 0.0.0.0:8765 default moves to the current 8788 port too, and a
// deliberately chosen loopback address on another port is kept.
func TestLegacyLoopbackListenMigratesToLAN(t *testing.T) {
	isolateProfile(t)
	path := mustConfigPath(t)
	writeSignedConfig(t, path, `{"model":"m","baseURL":"https://api.openai.com/v1","approval":"ask","remote":{"enabled":false,"listen":"127.0.0.1:8765"}}`)
	cfg := loadConfig()
	if got := cfg.Remote.listen(); got != "0.0.0.0:8788" {
		t.Fatalf("migrated listen = %q, want 0.0.0.0:8788", got)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "127.0.0.1:8765") {
		t.Fatalf("the saved config still carries the legacy loopback listen: %s", raw)
	}

	isolateProfile(t)
	path = mustConfigPath(t)
	writeSignedConfig(t, path, `{"model":"m","baseURL":"https://api.openai.com/v1","approval":"ask","remote":{"enabled":false,"listen":"0.0.0.0:8765"}}`)
	cfg = loadConfig()
	if got := cfg.Remote.listen(); got != "0.0.0.0:8788" {
		t.Fatalf("old default listen migrated to %q, want 0.0.0.0:8788", got)
	}
	raw, err = os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "0.0.0.0:8765") {
		t.Fatalf("the saved config still carries the old default listen: %s", raw)
	}

	isolateProfile(t)
	path = mustConfigPath(t)
	writeSignedConfig(t, path, `{"model":"m","baseURL":"https://api.openai.com/v1","approval":"ask","remote":{"enabled":false,"listen":"127.0.0.1:8799"}}`)
	if got := loadConfig().Remote.listen(); got != "127.0.0.1:8799" {
		t.Fatalf("explicit loopback listen = %q, want it kept as 127.0.0.1:8799", got)
	}
}
