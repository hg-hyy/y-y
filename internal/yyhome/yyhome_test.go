package yyhome

import (
	"os"
	"path/filepath"
	"testing"
)

// isolate points the home and config folders at fresh temp dirs.
func isolate(t *testing.T) (home, appdata string) {
	t.Helper()
	home = t.TempDir()
	appdata = t.TempDir()
	t.Setenv("USERPROFILE", home)
	t.Setenv("HOME", home)
	t.Setenv("APPDATA", appdata)
	t.Setenv("XDG_CONFIG_HOME", appdata)
	t.Setenv("LOCALAPPDATA", appdata)
	t.Setenv("XDG_CACHE_HOME", appdata)
	return home, appdata
}

func TestResolveMovesLegacyFile(t *testing.T) {
	home, appdata := isolate(t)
	legacyDir := filepath.Join(appdata, "yy")
	if err := os.MkdirAll(legacyDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(legacyDir, "config.json"), []byte(`{"model":"m"}`), 0o600); err != nil {
		t.Fatal(err)
	}

	got, err := Resolve("config.json")
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(home, ".yy", "config.json")
	if got != want {
		t.Fatalf("Resolve = %q, want %q", got, want)
	}
	data, err := os.ReadFile(want)
	if err != nil || string(data) != `{"model":"m"}` {
		t.Fatalf("moved config = %q, %v", data, err)
	}
	if _, err := os.Stat(filepath.Join(legacyDir, "config.json")); !os.IsNotExist(err) {
		t.Fatalf("legacy file still there: %v", err)
	}
}

func TestResolveDirMovesLegacyFolder(t *testing.T) {
	home, appdata := isolate(t)
	legacy := filepath.Join(appdata, "yy", "sessions", "s1")
	if err := os.MkdirAll(legacy, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(legacy, "meta.json"), []byte(`{"turn":2}`), 0o600); err != nil {
		t.Fatal(err)
	}

	got, err := ResolveDir("sessions")
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(home, ".yy", "sessions")
	if got != want {
		t.Fatalf("ResolveDir = %q, want %q", got, want)
	}
	data, err := os.ReadFile(filepath.Join(want, "s1", "meta.json"))
	if err != nil || string(data) != `{"turn":2}` {
		t.Fatalf("moved session = %q, %v", data, err)
	}
	if _, err := os.Stat(filepath.Join(appdata, "yy", "sessions")); !os.IsNotExist(err) {
		t.Fatalf("legacy sessions folder still there: %v", err)
	}
}

func TestResolveDirKeepsBothWhenNewExists(t *testing.T) {
	home, appdata := isolate(t)
	newDir := filepath.Join(home, ".yy", "sessions")
	legacy := filepath.Join(appdata, "yy", "sessions")
	for _, d := range []string{newDir, legacy} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(legacy, "old.txt"), []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}

	got, err := ResolveDir("sessions")
	if err != nil {
		t.Fatal(err)
	}
	if got != newDir {
		t.Fatalf("ResolveDir = %q, want %q", got, newDir)
	}
	// The old folder is left alone, not merged or deleted.
	if _, err := os.Stat(filepath.Join(legacy, "old.txt")); err != nil {
		t.Fatalf("legacy folder was touched: %v", err)
	}
	if _, err := os.Stat(filepath.Join(newDir, "old.txt")); !os.IsNotExist(err) {
		t.Fatalf("legacy file was merged: %v", err)
	}
}

func TestResolveDirCreatesMissing(t *testing.T) {
	home, _ := isolate(t)
	got, err := ResolveDir("logs")
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(home, ".yy", "logs")
	if got != want {
		t.Fatalf("ResolveDir = %q, want %q", got, want)
	}
	if info, err := os.Stat(want); err != nil || !info.IsDir() {
		t.Fatalf("logs folder not created: %v", err)
	}
}
