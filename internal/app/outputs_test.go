package app

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestMakeOutputRoomRemovesOldestAndRefusesTooBig keeps a chat's outputs
// folder under its quota by deleting the oldest saved outputs, and refuses a
// new output that cannot fit even in an empty folder.
func TestMakeOutputRoomRemovesOldestAndRefusesTooBig(t *testing.T) {
	old := outputDirMaxBytes
	outputDirMaxBytes = 100
	t.Cleanup(func() { outputDirMaxBytes = old })
	dir := t.TempDir()
	write := func(name string, size int, mod time.Time) {
		t.Helper()
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(strings.Repeat("x", size)), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(path, mod, mod); err != nil {
			t.Fatal(err)
		}
	}
	now := time.Now()
	write("old.txt", 60, now.Add(-2*time.Hour))
	write("new.txt", 60, now.Add(-1*time.Hour))

	// 120 bytes kept + 30 new = 150 > 100: the oldest goes, 60 + 30 fits.
	if err := makeOutputRoom(dir, 30); err != nil {
		t.Fatalf("makeOutputRoom: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "old.txt")); !os.IsNotExist(err) {
		t.Fatalf("old.txt was not removed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "new.txt")); err != nil {
		t.Fatalf("new.txt was removed too: %v", err)
	}

	// An output larger than the whole folder is refused and removes nothing.
	if err := makeOutputRoom(dir, 101); err == nil {
		t.Fatal("an output larger than the folder limit was accepted")
	}
	if _, err := os.Stat(filepath.Join(dir, "new.txt")); err != nil {
		t.Fatalf("a refused output removed new.txt: %v", err)
	}

	// 60 kept + 80 new = 140 > 100: the remaining file goes and 80 fits.
	if err := makeOutputRoom(dir, 80); err != nil {
		t.Fatalf("makeOutputRoom: %v", err)
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
		t.Fatalf("outputs folder still holds %v (err %v), want it empty", entries, err)
	}
}

// TestOutputKindSanitizesNames checks tool and server names become plain
// file names.
func TestOutputKindSanitizesNames(t *testing.T) {
	cases := map[string]string{
		"mcp-fake-echo":         "mcp-fake-echo",
		"a/b c":                 "a-b-c",
		"///":                   "mcp",
		"":                      "mcp",
		strings.Repeat("x", 50): strings.Repeat("x", 40),
	}
	for in, want := range cases {
		if got := outputKind(in); got != want {
			t.Fatalf("outputKind(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestSaveLongOutputShortAndNoChat checks a short output is returned as is,
// and a long output with no chat folder to save under stays capped.
func TestSaveLongOutputShortAndNoChat(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "m", Theme: "dark"})
	if got := a.saveLongOutput(context.Background(), "bash", "short", "short", 10); got != "short" {
		t.Fatalf("short output = %q, want it unchanged", got)
	}
	capped := "xxxx…"
	if got := a.saveLongOutput(context.Background(), "bash", strings.Repeat("x", 20), capped, 10); got != capped {
		t.Fatalf("long output without a chat = %q, want the capped text only", got)
	}
}

// savedOutputPath reads the saved-output path a tool result names.
func savedOutputPath(t *testing.T, text string) string {
	t.Helper()
	const marker = "full output saved to "
	i := strings.Index(text, marker)
	if i < 0 {
		t.Fatalf("tool result does not name a saved output: %q", text)
	}
	rest := text[i+len(marker):]
	if j := strings.IndexAny(rest, "]\r\n"); j >= 0 {
		rest = rest[:j]
	}
	path := strings.TrimSpace(rest)
	if path == "" {
		t.Fatalf("tool result names an empty saved output path: %q", text)
	}
	return path
}
