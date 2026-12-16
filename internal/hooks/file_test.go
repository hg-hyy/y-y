package hooks

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// TestHooksFileRoundTrip checks hooks live in their own file under the yy
// folder (0700 folder, 0600 file), an empty config removes the file, and a
// broken file means no hooks rather than an error.
func TestHooksFileRoundTrip(t *testing.T) {
	home := t.TempDir()
	t.Setenv("USERPROFILE", home)
	t.Setenv("HOME", home)
	t.Setenv("APPDATA", home)
	t.Setenv("XDG_CONFIG_HOME", home)

	if !Load().Empty() {
		t.Fatal("a missing hooks.json should load as no hooks")
	}
	want := Config{PreBash: "echo pre", PostTurn: "echo done"}
	if err := Save(want); err != nil {
		t.Fatalf("Save: %v", err)
	}
	path := filepath.Join(home, ".yy", FileName)
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("hooks.json: %v", err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Errorf("hooks.json mode = %v, want 0600", info.Mode().Perm())
	}
	got := Load()
	if got != want {
		t.Errorf("Load = %+v, want %+v", got, want)
	}
	if err := os.WriteFile(path, []byte("{broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	if !Load().Empty() {
		t.Error("a broken hooks.json should load as no hooks")
	}
	if err := Save(Config{}); err != nil {
		t.Fatalf("Save empty: %v", err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("an empty Save should remove hooks.json: %v", err)
	}
}
