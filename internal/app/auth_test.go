package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestAuthKeySavedApartFromConfig checks the settings dialog writes the API
// key to auth.json and leaves config.json without it.
func TestAuthKeySavedApartFromConfig(t *testing.T) {
	isolateProfile(t)
	t.Setenv("OPENAI_API_KEY", "")
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	a.cfg.APIKey = "sk-auth-only"
	a.saveSettings()

	auth, err := authPath()
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(auth)
	if err != nil {
		t.Fatalf("auth.json was not written: %v", err)
	}
	if strings.Contains(string(data), "sk-auth-only") {
		t.Fatalf("auth.json still holds the plaintext key: %s", data)
	}
	if !strings.Contains(string(data), "dpapi") {
		t.Fatalf("auth.json is not a DPAPI sealed key: %s", data)
	}
	cfgPath, err := configPath()
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatalf("config.json was not written: %v", err)
	}
	if strings.Contains(string(raw), "sk-auth-only") || strings.Contains(string(raw), "apiKey") {
		t.Fatalf("config.json still holds the key: %s", raw)
	}
	if got := loadConfig().APIKey; got != "sk-auth-only" {
		t.Fatalf("loadConfig key = %q, want the auth.json key", got)
	}
}

// TestLegacyAPIKeyMovesToAuthJSON checks a key saved in config.json by an
// older version is moved to auth.json and dropped from config.json.
func TestLegacyAPIKeyMovesToAuthJSON(t *testing.T) {
	isolateProfile(t)
	t.Setenv("OPENAI_API_KEY", "")
	cfgPath, err := configPath()
	if err != nil {
		t.Fatal(err)
	}
	writeSignedConfig(t, cfgPath, `{"model":"m","apiKey":"sk-old"}`)
	if got := loadConfig().APIKey; got != "sk-old" {
		t.Fatalf("loadConfig key = %q, want the legacy key", got)
	}
	auth, err := authPath()
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(auth)
	if err != nil || strings.Contains(string(data), "sk-old") {
		t.Fatalf("auth.json = %q, %v; want the key sealed, not plaintext", data, err)
	}
	raw, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "sk-old") || strings.Contains(string(raw), "apiKey") {
		t.Fatalf("config.json still holds the legacy key: %s", raw)
	}
	// The moved key is read back on the next start.
	if got := loadConfig().APIKey; got != "sk-old" {
		t.Fatalf("second loadConfig key = %q, want the moved key", got)
	}
}

// TestAuthJSONWinsOverLegacyKey checks that when both files hold a key the
// one in auth.json is used, and the old copy in config.json is dropped.
func TestAuthJSONWinsOverLegacyKey(t *testing.T) {
	isolateProfile(t)
	t.Setenv("OPENAI_API_KEY", "")
	cfgPath, err := configPath()
	if err != nil {
		t.Fatal(err)
	}
	writeSignedConfig(t, cfgPath, `{"apiKey":"sk-old"}`)
	if err := saveAuthKey("sk-new"); err != nil {
		t.Fatal(err)
	}
	if got := loadConfig().APIKey; got != "sk-new" {
		t.Fatalf("loadConfig key = %q, want the auth.json key", got)
	}
	raw, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "sk-old") || strings.Contains(string(raw), "apiKey") {
		t.Fatalf("config.json still holds the legacy key: %s", raw)
	}
	auth, err := authPath()
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(auth)
	if err != nil || strings.Contains(string(data), "sk-new") {
		t.Fatalf("auth.json = %q, %v; want the key sealed, not plaintext", data, err)
	}
}

// TestSaveAuthKeyEmptyRemovesFile checks clearing the key removes auth.json
// rather than leaving an empty secret file around.
func TestSaveAuthKeyEmptyRemovesFile(t *testing.T) {
	isolateProfile(t)
	if err := saveAuthKey("sk-temp"); err != nil {
		t.Fatal(err)
	}
	auth, err := authPath()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(auth); err != nil {
		t.Fatalf("auth.json missing after save: %v", err)
	}
	if err := saveAuthKey("  "); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(auth); !os.IsNotExist(err) {
		t.Fatalf("auth.json still there after clearing the key: %v", err)
	}
}

// TestBrokenAuthJSONFallsBack checks a broken auth.json is ignored and the
// config still loads.
func TestBrokenAuthJSONFallsBack(t *testing.T) {
	isolateProfile(t)
	t.Setenv("OPENAI_API_KEY", "")
	auth, err := authPath()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(auth), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(auth, []byte(`{not json`), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := loadConfig().APIKey; got != "" {
		t.Fatalf("loadConfig key = %q, want none from a broken auth.json", got)
	}
}

// TestLegacyPlaintextAuthIsSealed checks a plaintext auth.json written by an
// older version is read once and rewritten with the DPAPI sealed key.
func TestLegacyPlaintextAuthIsSealed(t *testing.T) {
	isolateProfile(t)
	t.Setenv("OPENAI_API_KEY", "")
	auth, err := authPath()
	if err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, auth, `{"apiKey":"sk-legacy"}`)
	if got := loadAuthKey(); got != "sk-legacy" {
		t.Fatalf("loadAuthKey = %q, want the legacy key", got)
	}
	data, err := os.ReadFile(auth)
	if err != nil || strings.Contains(string(data), "sk-legacy") {
		t.Fatalf("auth.json = %q, %v; want the key sealed after the first read", data, err)
	}
	if got := loadAuthKey(); got != "sk-legacy" {
		t.Fatalf("sealed auth.json loaded as %q, want the legacy key", got)
	}
}

// TestCorruptSealedAuthIgnored checks a damaged DPAPI blob yields no key
// rather than a wrong one.
func TestCorruptSealedAuthIgnored(t *testing.T) {
	isolateProfile(t)
	t.Setenv("OPENAI_API_KEY", "")
	auth, err := authPath()
	if err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, auth, `{"dpapi":"bm90IGEgZHBhcGkgYmxvYg=="}`)
	if got := loadConfig().APIKey; got != "" {
		t.Fatalf("loadConfig key = %q, want none from a corrupt auth.json", got)
	}
}
