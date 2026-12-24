package yyhome

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
)

// enableLow turns the low-integrity profile on for one test and resets the
// one-time seeding.
func enableLow(t *testing.T) {
	t.Helper()
	old := lowActive
	lowActive = func() bool { return true }
	lowSeedOnce = sync.Once{}
	t.Cleanup(func() {
		lowActive = old
		lowSeedOnce = sync.Once{}
	})
}

// TestLowProfileSeedsSettingsNotChats checks that the low profile starts with
// the person's settings and instructions, but without the chats, snapshots,
// workspace or audit trail: their stored paths point at the normal folder,
// which a low-integrity process cannot write.
func TestLowProfileSeedsSettingsNotChats(t *testing.T) {
	home, appdata := isolate(t)
	realDir := filepath.Join(home, ".yy")
	write := func(rel, data string) {
		p := filepath.Join(realDir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("config.json", `{"model":"m"}`)
	write("config.json.sig", "sig")
	write("hooks.json", `{}`)
	write("AGENTS.md", "rules")
	write("skills/foo/SKILL.md", "skill")
	write("commands/c.md", "cmd")
	write("audit.jsonl", `{"seq":1}`)
	write("sessions/s1/transcript.json", `{}`)
	write("snapshots/t1/meta.json", `{}`)
	write("workspace/note.txt", "ws")
	// The normal state folder's seal key must be seeded too, so the copied
	// .sig sidecars verify in the low profile.
	stateDir := filepath.Join(appdata, "yy")
	if err := os.MkdirAll(stateDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stateDir, "seal.key"), []byte("sealed-key"), 0o600); err != nil {
		t.Fatal(err)
	}
	enableLow(t)

	got, err := Path("config.json")
	if err != nil {
		t.Fatal(err)
	}
	lowDir := filepath.Join(home, "AppData", "LocalLow", "yy")
	if want := filepath.Join(lowDir, "config.json"); got != want {
		t.Fatalf("Path(config.json) = %q, want %q", got, want)
	}
	for _, name := range []string{"config.json", "config.json.sig", "hooks.json", "AGENTS.md", "skills/foo/SKILL.md", "commands/c.md"} {
		if _, err := os.Stat(filepath.Join(lowDir, filepath.FromSlash(name))); err != nil {
			t.Errorf("settings file %s not seeded: %v", name, err)
		}
	}
	key, err := os.ReadFile(filepath.Join(lowDir, "seal.key"))
	if err != nil || string(key) != "sealed-key" {
		t.Fatalf("seal.key seeded = %q, %v; want the normal state folder's key", key, err)
	}
	for _, name := range []string{"audit.jsonl", "sessions", "snapshots", "workspace"} {
		if _, err := os.Stat(filepath.Join(lowDir, name)); !os.IsNotExist(err) {
			t.Errorf("%s should not be copied into the low profile (err=%v)", name, err)
		}
	}
}

// TestLowProfileDirsAndState checks that Dir, StateDir and ResolveDir all use
// the writable low profile folder.
func TestLowProfileDirsAndState(t *testing.T) {
	home, _ := isolate(t)
	enableLow(t)
	lowDir := filepath.Join(home, "AppData", "LocalLow", "yy")
	dir, err := Dir()
	if err != nil || dir != lowDir {
		t.Fatalf("Dir = %q, %v; want %q", dir, err, lowDir)
	}
	state, err := StateDir()
	if err != nil || state != lowDir {
		t.Fatalf("StateDir = %q, %v; want %q", state, err, lowDir)
	}
	sessions, err := ResolveDir("sessions")
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(lowDir, "sessions"); sessions != want {
		t.Fatalf("ResolveDir(sessions) = %q, want %q", sessions, want)
	}
	if fi, err := os.Stat(sessions); err != nil || !fi.IsDir() {
		t.Fatalf("sessions folder not made: %v", err)
	}
}
