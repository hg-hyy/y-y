package applog

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// reset clears the package state between tests.
func reset(t *testing.T) {
	t.Helper()
	t.Cleanup(func() {
		Close()
		mu.Lock()
		path, size, maxBytes = "", 0, int64(defaultMaxBytes)
		mu.Unlock()
	})
}

func isolate(t *testing.T) (home string) {
	t.Helper()
	home = t.TempDir()
	t.Setenv("USERPROFILE", home)
	t.Setenv("HOME", home)
	t.Setenv("APPDATA", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", os.Getenv("APPDATA"))
	return home
}

func TestPrintfWritesUnderYYFolder(t *testing.T) {
	reset(t)
	home := isolate(t)
	if err := Init(); err != nil {
		t.Fatal(err)
	}
	Printf("turn %d failed: %s", 2, "boom")
	Close()

	data, err := os.ReadFile(filepath.Join(home, ".yy", "logs", FileName))
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	if !strings.Contains(text, "turn 2 failed: boom") {
		t.Fatalf("log = %q", text)
	}
	// Each line starts with a timestamp.
	if len(text) < 20 || text[4] != '-' || text[10] != ' ' {
		t.Fatalf("log line has no timestamp: %q", text)
	}
}

func TestPrintfWithoutInitIsDropped(t *testing.T) {
	reset(t)
	home := isolate(t)
	Printf("dropped")
	if _, err := os.Stat(filepath.Join(home, ".yy", "logs", FileName)); !os.IsNotExist(err) {
		t.Fatalf("log file appeared without Init: %v", err)
	}
}

func TestRotateKeepsOneBackup(t *testing.T) {
	reset(t)
	home := isolate(t)
	mu.Lock()
	maxBytes = 120
	mu.Unlock()
	if err := Init(); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 5; i++ {
		Printf("line %d with some words to fill the file", i)
	}
	Close()

	dir := filepath.Join(home, ".yy", "logs")
	if _, err := os.Stat(filepath.Join(dir, FileName+".1")); err != nil {
		t.Fatalf("no rotated backup: %v", err)
	}
	info, err := os.Stat(filepath.Join(dir, FileName))
	if err != nil {
		t.Fatal(err)
	}
	if info.Size() > 200 {
		t.Fatalf("current log was not rotated: %d bytes", info.Size())
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 {
		t.Fatalf("logs folder has %d entries, want yy.log and yy.log.1", len(entries))
	}
}
