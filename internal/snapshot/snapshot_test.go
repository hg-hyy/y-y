package snapshot

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(data)
}

// TestTakeAndUndoRestoresShellChanges checks an undo puts back files a shell
// changed or deleted, removes files it created, and leaves ignored folders
// alone.
func TestTakeAndUndoRestoresShellChanges(t *testing.T) {
	root := t.TempDir()
	store := New(t.TempDir())
	writeFile(t, filepath.Join(root, "a.txt"), "one\n")
	writeFile(t, filepath.Join(root, "sub", "b.txt"), "two\n")
	writeFile(t, filepath.Join(root, ".git", "HEAD"), "ref: main\n")
	writeFile(t, filepath.Join(root, "node_modules", "pkg", "index.js"), "module.exports=1\n")
	writeFile(t, filepath.Join(root, ".yy", "config.json"), "{}")

	meta, err := store.Take("chat-1", 1, root)
	if err != nil {
		t.Fatalf("Take: %v", err)
	}
	if len(meta.Files) != 2 {
		t.Fatalf("snapshot files = %+v, want a.txt and sub/b.txt only", meta.Files)
	}

	// A shell command changes the workspace: edits, deletes, creates.
	writeFile(t, filepath.Join(root, "a.txt"), "changed by shell\n")
	if err := os.Remove(filepath.Join(root, "sub", "b.txt")); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(root, "added.txt"), "new\n")
	writeFile(t, filepath.Join(root, "newdir", "deep.txt"), "deep\n")
	// Ignored folders changed too; an undo must not touch them.
	writeFile(t, filepath.Join(root, ".git", "HEAD"), "ref: other\n")
	writeFile(t, filepath.Join(root, "node_modules", "pkg", "index.js"), "changed\n")
	writeFile(t, filepath.Join(root, ".yy", "config.json"), `{"changed":true}`)

	res, ok, err := store.UndoLast("chat-1")
	if err != nil || !ok {
		t.Fatalf("UndoLast = %+v, %v, %v", res, ok, err)
	}
	if res.Turn != 1 {
		t.Fatalf("undo turn = %d, want 1", res.Turn)
	}
	want := []string{"a.txt", "added.txt", "newdir/deep.txt", "sub/b.txt"}
	if strings.Join(res.Restored, ",") != strings.Join(want, ",") {
		t.Fatalf("restored = %v, want %v", res.Restored, want)
	}
	if got := readFile(t, filepath.Join(root, "a.txt")); got != "one\n" {
		t.Fatalf("a.txt = %q, want restored content", got)
	}
	if got := readFile(t, filepath.Join(root, "sub", "b.txt")); got != "two\n" {
		t.Fatalf("sub/b.txt = %q, want restored content", got)
	}
	for _, gone := range []string{"added.txt", filepath.Join("newdir", "deep.txt")} {
		if _, err := os.Stat(filepath.Join(root, gone)); !os.IsNotExist(err) {
			t.Fatalf("%s still exists after undo: %v", gone, err)
		}
	}
	if _, err := os.Stat(filepath.Join(root, "newdir")); !os.IsNotExist(err) {
		t.Fatalf("the empty folder newdir was left behind: %v", err)
	}
	if got := readFile(t, filepath.Join(root, ".git", "HEAD")); got != "ref: other\n" {
		t.Fatalf(".git was restored, want it left alone: %q", got)
	}
	if got := readFile(t, filepath.Join(root, "node_modules", "pkg", "index.js")); got != "changed\n" {
		t.Fatalf("node_modules was restored, want it left alone: %q", got)
	}
	if got := readFile(t, filepath.Join(root, ".yy", "config.json")); got != `{"changed":true}` {
		t.Fatalf(".yy was restored, want it left alone: %q", got)
	}

	// The snapshot is used up: a second undo has nothing left.
	if res, ok, err := store.UndoLast("chat-1"); ok || err != nil {
		t.Fatalf("second UndoLast = %+v, %v, %v; want nothing left", res, ok, err)
	}
	metas := store.List("chat-1")
	if len(metas) != 1 || !metas[0].Undone {
		t.Fatalf("snapshots after undo = %+v, want one marked undone", metas)
	}
}

// TestUndoWalksTurnsBackwards checks each undo takes back the newest turn
// with changes and the next one goes to the turn before.
func TestUndoWalksTurnsBackwards(t *testing.T) {
	root := t.TempDir()
	store := New(t.TempDir())
	writeFile(t, filepath.Join(root, "a.txt"), "one\n")
	if _, err := store.Take("chat-1", 1, root); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(root, "a.txt"), "two\n")
	if _, err := store.Take("chat-1", 2, root); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(root, "a.txt"), "three\n")

	res, ok, err := store.UndoLast("chat-1")
	if err != nil || !ok || res.Turn != 2 {
		t.Fatalf("first undo = %+v, %v, %v; want turn 2", res, ok, err)
	}
	if got := readFile(t, filepath.Join(root, "a.txt")); got != "two\n" {
		t.Fatalf("after undo of turn 2 a.txt = %q, want two", got)
	}
	res, ok, err = store.UndoLast("chat-1")
	if err != nil || !ok || res.Turn != 1 {
		t.Fatalf("second undo = %+v, %v, %v; want turn 1", res, ok, err)
	}
	if got := readFile(t, filepath.Join(root, "a.txt")); got != "one\n" {
		t.Fatalf("after undo of turn 1 a.txt = %q, want one", got)
	}
}

// TestUndoSkipsTurnsWithoutChanges checks snapshots whose files are already
// as they were are marked undone and skipped, so /undo moves on.
func TestUndoSkipsTurnsWithoutChanges(t *testing.T) {
	root := t.TempDir()
	store := New(t.TempDir())
	writeFile(t, filepath.Join(root, "a.txt"), "one\n")
	if _, err := store.Take("chat-1", 1, root); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Take("chat-1", 2, root); err != nil {
		t.Fatal(err)
	}
	if res, ok, err := store.UndoLast("chat-1"); ok || err != nil {
		t.Fatalf("UndoLast = %+v, %v, %v; want nothing to undo", res, ok, err)
	}
	for _, m := range store.List("chat-1") {
		if !m.Undone {
			t.Fatalf("snapshot turn %d not marked undone: %+v", m.Turn, m)
		}
	}
}

// TestTakeRefusesOversizeWorkspace checks a workspace with a file too large
// to copy gets no snapshot at all, rather than a partial one an undo could
// trust.
func TestTakeRefusesOversizeWorkspace(t *testing.T) {
	root := t.TempDir()
	store := New(t.TempDir())
	writeFile(t, filepath.Join(root, "small.txt"), "ok\n")
	big := make([]byte, MaxFileBytes+1)
	writeFile(t, filepath.Join(root, "big.bin"), string(big))

	if _, err := store.Take("chat-1", 1, root); err == nil {
		t.Fatal("Take accepted a workspace with a file over MaxFileBytes")
	}
	if metas := store.List("chat-1"); len(metas) != 0 {
		t.Fatalf("a failed Take left snapshots behind: %+v", metas)
	}
}

// TestTakeRefusesTooManyFiles checks a workspace with too many files is
// refused the same way.
func TestTakeRefusesTooManyFiles(t *testing.T) {
	root := t.TempDir()
	store := New(t.TempDir())
	for i := 0; i <= MaxFiles; i++ {
		p := filepath.Join(root, fmt.Sprintf("f%04d.txt", i))
		if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := store.Take("chat-1", 1, root); err == nil {
		t.Fatal("Take accepted a workspace with more than MaxFiles files")
	}
	if metas := store.List("chat-1"); len(metas) != 0 {
		t.Fatalf("a failed Take left snapshots behind: %+v", metas)
	}
}

// TestTakePrunesOldTurns checks only the newest KeepTurns snapshots of a chat
// stay on disk.
func TestTakePrunesOldTurns(t *testing.T) {
	root := t.TempDir()
	store := New(t.TempDir())
	writeFile(t, filepath.Join(root, "a.txt"), "one\n")
	for turn := 1; turn <= KeepTurns+2; turn++ {
		if _, err := store.Take("chat-1", turn, root); err != nil {
			t.Fatal(err)
		}
	}
	metas := store.List("chat-1")
	if len(metas) != KeepTurns {
		t.Fatalf("kept %d snapshots, want %d", len(metas), KeepTurns)
	}
	if metas[0].Turn != 3 || metas[len(metas)-1].Turn != KeepTurns+2 {
		t.Fatalf("kept turns %d..%d, want 3..%d", metas[0].Turn, metas[len(metas)-1].Turn, KeepTurns+2)
	}
}

// TestUndoSkipsMissingRoot checks a snapshot whose workspace folder is gone
// does not fail the undo; the chat has nothing to restore.
func TestUndoSkipsMissingRoot(t *testing.T) {
	root := t.TempDir()
	store := New(t.TempDir())
	writeFile(t, filepath.Join(root, "a.txt"), "one\n")
	if _, err := store.Take("chat-1", 1, root); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(root); err != nil {
		t.Fatal(err)
	}
	if res, ok, err := store.UndoLast("chat-1"); ok || err != nil {
		t.Fatalf("UndoLast with a missing root = %+v, %v, %v; want nothing to undo", res, ok, err)
	}
}
