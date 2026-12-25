package tools

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// TestReadSetNormalizesPaths pins the keys: a path is cleaned before it is
// stored or looked up, empty paths are ignored, a nil set is inert, and on
// Windows the case of a path does not matter.
func TestReadSetNormalizesPaths(t *testing.T) {
	var nilSet *ReadSet
	nilSet.Add("x")
	if nilSet.Has("x") {
		t.Fatal("a nil read set reported a path as read")
	}
	rs := NewReadSet()
	rs.Add("")
	if rs.Has("") {
		t.Fatal("an empty path was reported as read")
	}
	base := t.TempDir()
	file := filepath.Join(base, "notes.txt")
	rs.Add(filepath.Join(base, "sub", "..", "notes.txt"))
	if !rs.Has(file) {
		t.Fatalf("a cleaned path was not found: %q", file)
	}
	if rs.Has(filepath.Join(base, "other.txt")) {
		t.Fatal("an unread path was reported as read")
	}
	if runtime.GOOS == "windows" {
		rs.Add(strings.ToUpper(filepath.Join(base, "mixed.txt")))
		if !rs.Has(filepath.Join(base, "MIXED.TXT")) {
			t.Fatal("Windows path case changed the lookup")
		}
	}
}

// TestWriteRequiresReadForExistingFile checks write_file's blind-overwrite
// guard: a new file is written directly, an existing file the chat has not
// read is refused with ErrUnreadOverwrite and left untouched, and reading it
// first (or an explicit overwrite approval) lets the write through.
func TestWriteRequiresReadForExistingFile(t *testing.T) {
	t.Run("new file is written directly", func(t *testing.T) {
		ws, _, root := testWorkspace(t)
		ws.Reads = NewReadSet()
		if _, err := ws.Write("fresh.txt", "hello"); err != nil {
			t.Fatalf("Write new file = %v, want nil", err)
		}
		if data, _ := os.ReadFile(filepath.Join(root, "fresh.txt")); string(data) != "hello" {
			t.Fatalf("fresh.txt = %q, want hello", data)
		}
	})
	t.Run("unread existing file is refused and kept", func(t *testing.T) {
		ws, _, root := testWorkspace(t)
		ws.Reads = NewReadSet()
		existing := filepath.Join(root, "notes.txt")
		if err := os.WriteFile(existing, []byte("original"), 0o600); err != nil {
			t.Fatal(err)
		}
		_, err := ws.Write("notes.txt", "clobbered")
		if !errors.Is(err, ErrUnreadOverwrite) {
			t.Fatalf("Write unread existing file = %v, want ErrUnreadOverwrite", err)
		}
		if data, _ := os.ReadFile(existing); string(data) != "original" {
			t.Fatalf("refused write changed the file: %q", data)
		}
	})
	t.Run("read then write succeeds", func(t *testing.T) {
		ws, _, root := testWorkspace(t)
		ws.Reads = NewReadSet()
		existing := filepath.Join(root, "notes.txt")
		if err := os.WriteFile(existing, []byte("original"), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := ws.Read("./notes.txt", 0, 0); err != nil {
			t.Fatalf("Read = %v", err)
		}
		ws.MarkRead("./notes.txt")
		if _, err := ws.Write("notes.txt", "updated"); err != nil {
			t.Fatalf("Write after MarkRead = %v, want nil", err)
		}
		if data, _ := os.ReadFile(existing); string(data) != "updated" {
			t.Fatalf("notes.txt = %q, want updated", data)
		}
	})
	t.Run("explicit overwrite approval lets the write through", func(t *testing.T) {
		ws, _, root := testWorkspace(t)
		ws.Reads = NewReadSet()
		ws.ExplicitOverwrite = true
		existing := filepath.Join(root, "notes.txt")
		if err := os.WriteFile(existing, []byte("original"), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := ws.Write("notes.txt", "approved"); err != nil {
			t.Fatalf("Write with ExplicitOverwrite = %v, want nil", err)
		}
		if data, _ := os.ReadFile(existing); string(data) != "approved" {
			t.Fatalf("notes.txt = %q, want approved", data)
		}
	})
	t.Run("nil read set keeps the old behaviour", func(t *testing.T) {
		ws, _, root := testWorkspace(t)
		existing := filepath.Join(root, "notes.txt")
		if err := os.WriteFile(existing, []byte("original"), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := ws.Write("notes.txt", "legacy"); err != nil {
			t.Fatalf("Write with nil Reads = %v, want nil", err)
		}
		if data, _ := os.ReadFile(existing); string(data) != "legacy" {
			t.Fatalf("notes.txt = %q, want legacy", data)
		}
	})
	t.Run("MarkRead with nil read set is inert", func(t *testing.T) {
		ws, _, root := testWorkspace(t)
		ws.MarkRead("notes.txt")
		if _, err := os.Stat(filepath.Join(root, "notes.txt")); err == nil {
			t.Fatal("MarkRead created a file")
		}
	})
}
