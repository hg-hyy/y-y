package snapshot

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestUndoRefusedWhenAnotherChatRanAfter checks /undo in one chat refuses to
// restore a snapshot when another chat took a newer snapshot of the same
// folder: restoring would delete the files that chat created. Nothing is
// changed by the refused undo.
func TestUndoRefusedWhenAnotherChatRanAfter(t *testing.T) {
	root := t.TempDir()
	store := New(t.TempDir())
	writeFile(t, filepath.Join(root, "a.txt"), "one\n")
	if _, err := store.Take("chat-a", 1, root); err != nil {
		t.Fatalf("Take chat-a: %v", err)
	}
	writeFile(t, filepath.Join(root, "a.txt"), "changed by a\n")
	time.Sleep(20 * time.Millisecond)
	if _, err := store.Take("chat-b", 1, root); err != nil {
		t.Fatalf("Take chat-b: %v", err)
	}
	writeFile(t, filepath.Join(root, "b.txt"), "created by b\n")

	res, ok, err := store.UndoLastFor("chat-a", root, 1)
	if err == nil {
		t.Fatalf("UndoLastFor = %+v, %v, nil; want a cross-chat refusal", res, ok)
	}
	var refused *UndoRefused
	if !errors.As(err, &refused) {
		t.Fatalf("error = %v (%T), want *UndoRefused", err, err)
	}
	if refused.Other != "chat-b" || refused.OtherTurn != 1 || refused.Turn != 1 {
		t.Fatalf("refusal = %+v, want chat-b turn 1 blocking turn 1", refused)
	}
	if ok || len(res.Restored) > 0 || len(res.Removed) > 0 {
		t.Fatalf("refused undo reported changes: %+v ok=%v", res, ok)
	}
	if got := readFile(t, filepath.Join(root, "a.txt")); got != "changed by a\n" {
		t.Fatalf("a.txt = %q, want it untouched by the refused undo", got)
	}
	if got := readFile(t, filepath.Join(root, "b.txt")); got != "created by b\n" {
		t.Fatalf("b.txt = %q, want it kept", got)
	}
	// The snapshot of chat-a was not marked undone: once chat-b's snapshot is
	// undone, chat-a's undo is allowed again.
	if _, ok, err := store.UndoLastFor("chat-b", root, 1); err != nil || !ok {
		t.Fatalf("UndoLastFor chat-b = %v, %v; want it undone", ok, err)
	}
	// chat-b's undo put a.txt back to "changed by a"; chat-a's snapshot is
	// now the newest change left, so its undo goes through.
	res, ok, err = store.UndoLastFor("chat-a", root, 1)
	if err != nil || !ok {
		t.Fatalf("UndoLastFor chat-a after chat-b undo = %+v, %v, %v", res, ok, err)
	}
	if got := readFile(t, filepath.Join(root, "a.txt")); got != "one\n" {
		t.Fatalf("a.txt after undo = %q, want %q", got, "one\n")
	}
}

// TestUndoAllowsEarlierOrOtherFolderSnapshots checks a snapshot another chat
// took before this one (or in another folder) does not block the undo: only
// changes made after this snapshot can be lost by restoring it.
func TestUndoAllowsEarlierOrOtherFolderSnapshots(t *testing.T) {
	root := t.TempDir()
	otherRoot := t.TempDir()
	store := New(t.TempDir())
	writeFile(t, filepath.Join(root, "a.txt"), "one\n")
	writeFile(t, filepath.Join(otherRoot, "x.txt"), "x\n")

	if _, err := store.Take("chat-b", 1, root); err != nil {
		t.Fatalf("Take chat-b: %v", err)
	}
	writeFile(t, filepath.Join(root, "a.txt"), "after b\n")
	time.Sleep(20 * time.Millisecond)
	if _, err := store.Take("chat-a", 1, root); err != nil {
		t.Fatalf("Take chat-a: %v", err)
	}
	// Another chat in another folder, after chat-a's snapshot.
	time.Sleep(20 * time.Millisecond)
	if _, err := store.Take("chat-c", 1, otherRoot); err != nil {
		t.Fatalf("Take chat-c: %v", err)
	}
	writeFile(t, filepath.Join(root, "a.txt"), "changed by a\n")

	res, ok, err := store.UndoLastFor("chat-a", root, 1)
	if err != nil || !ok {
		t.Fatalf("UndoLastFor chat-a = %+v, %v, %v; want it allowed", res, ok, err)
	}
	if got := readFile(t, filepath.Join(root, "a.txt")); got != "after b\n" {
		t.Fatalf("a.txt = %q, want %q", got, "after b\n")
	}
}

// TestUndoRefusedWhenOtherChatSkippedSnapshot checks a skip marker another
// chat wrote for the same folder after this snapshot blocks the undo too: a
// turn with no snapshot may have changed files this snapshot cannot restore.
// A marker from before root was recorded (empty root) is ignored.
func TestUndoRefusedWhenOtherChatSkippedSnapshot(t *testing.T) {
	root := t.TempDir()
	store := New(t.TempDir())
	writeFile(t, filepath.Join(root, "a.txt"), "one\n")
	if _, err := store.Take("chat-a", 1, root); err != nil {
		t.Fatalf("Take chat-a: %v", err)
	}
	time.Sleep(20 * time.Millisecond)
	// An old-style marker without a root cannot be attributed and is ignored.
	if err := store.recordSkip("chat-old", 1, 0, "", "too big"); err != nil {
		t.Fatalf("recordSkip old: %v", err)
	}
	writeFile(t, filepath.Join(root, "a.txt"), "changed by a\n")
	if _, ok, err := store.UndoLastFor("chat-a", root, 1); err != nil || !ok {
		t.Fatalf("UndoLastFor with an unattributed skip marker = %v, %v; want it allowed", ok, err)
	}

	// A marker that names the folder blocks the next undo.
	root2 := t.TempDir()
	store2 := New(t.TempDir())
	writeFile(t, filepath.Join(root2, "a.txt"), "one\n")
	if _, err := store2.Take("chat-a", 1, root2); err != nil {
		t.Fatalf("Take chat-a: %v", err)
	}
	time.Sleep(20 * time.Millisecond)
	if err := store2.recordSkip("chat-b", 1, 0, root2, "workspace too large"); err != nil {
		t.Fatalf("recordSkip: %v", err)
	}
	writeFile(t, filepath.Join(root2, "a.txt"), "changed by a\n")
	_, ok, err := store2.UndoLastFor("chat-a", root2, 1)
	if err == nil {
		t.Fatal("UndoLastFor succeeded with a newer skip marker of another chat in the same folder")
	}
	var refused *UndoRefused
	if !errors.As(err, &refused) || refused.Other != "chat-b" || refused.OtherTurn != 1 {
		t.Fatalf("error = %v, want *UndoRefused naming chat-b turn 1", err)
	}
	if ok {
		t.Fatal("refused undo reported ok")
	}
	if _, err := os.Stat(filepath.Join(root2, "a.txt")); err != nil {
		t.Fatalf("a.txt: %v", err)
	}
}
