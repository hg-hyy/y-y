package snapshot

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestUndoFromRestoresTargetAttempt checks a rewind to one message restores
// the workspace as it was before that message's snapshot, even when an earlier
// attempt shares its turn number, and marks that snapshot and every later one
// undone while leaving the earlier ones alone.
func TestUndoFromRestoresTargetAttempt(t *testing.T) {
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
	if _, err := store.Take("chat-1", 2, root); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(root, "a.txt"), "four\n")
	if _, err := store.Take("chat-1", 3, root); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(root, "a.txt"), "five\n")
	writeFile(t, filepath.Join(root, "added.txt"), "new\n")

	res, ok, err := store.UndoFrom("chat-1", root, 2, 1)
	if err != nil || !ok {
		t.Fatalf("UndoFrom = %+v, %v, %v", res, ok, err)
	}
	if res.Turn != 2 {
		t.Fatalf("undo turn = %d, want 2", res.Turn)
	}
	if got := readFile(t, filepath.Join(root, "a.txt")); got != "three\n" {
		t.Fatalf("a.txt = %q, want the content before the target message", got)
	}
	if _, err := os.Stat(filepath.Join(root, "added.txt")); !os.IsNotExist(err) {
		t.Fatalf("added.txt still exists after UndoFrom: %v", err)
	}
	for _, m := range store.List("chat-1") {
		kept := m.Turn == 1 || (m.Turn == 2 && m.Attempt == 0)
		if m.Undone == kept {
			t.Fatalf("snapshot turn %d attempt %d undone=%v, want kept=%v", m.Turn, m.Attempt, m.Undone, kept)
		}
	}
	// Nothing is left at or after the target: a second rewind has nothing.
	if res, ok, err := store.UndoFrom("chat-1", root, 2, 1); ok || err != nil {
		t.Fatalf("second UndoFrom = %+v, %v, %v; want nothing left", res, ok, err)
	}
}

// TestUndoFromRefusesSkippedTarget checks a rewind to a message whose own
// snapshot was skipped refuses rather than restoring a later attempt that
// would keep the skipped message's changes, and changes nothing.
func TestUndoFromRefusesSkippedTarget(t *testing.T) {
	root := t.TempDir()
	store := New(t.TempDir())
	writeFile(t, filepath.Join(root, "a.txt"), "one\n")
	if _, err := store.Take("chat-1", 1, root); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(root, "big.bin"), strings.Repeat("x", MaxFileBytes+1))
	if _, err := store.Take("chat-1", 2, root); err == nil {
		t.Fatal("turn 2 snapshot accepted a file over MaxFileBytes")
	}
	if err := os.Remove(filepath.Join(root, "big.bin")); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(root, "a.txt"), "two\n")
	if _, err := store.Take("chat-1", 2, root); err != nil {
		t.Fatalf("turn 2 retry snapshot: %v", err)
	}
	writeFile(t, filepath.Join(root, "a.txt"), "three\n")

	res, ok, err := store.UndoFrom("chat-1", root, 2, 0)
	var refused *UndoRefused
	if !errors.As(err, &refused) || ok {
		t.Fatalf("UndoFrom = %+v, %v, %v; want *UndoRefused", res, ok, err)
	}
	if refused.Turn != 2 || refused.Gap != 2 || !refused.Stale || refused.Reason == "" {
		t.Fatalf("refusal = %+v, want stale gap turn 2", refused)
	}
	if got := readFile(t, filepath.Join(root, "a.txt")); got != "three\n" {
		t.Fatalf("a.txt = %q, want it untouched by the refused rewind", got)
	}
	for _, m := range store.List("chat-1") {
		if m.Undone {
			t.Fatalf("refused rewind marked snapshot turn %d attempt %d undone", m.Turn, m.Attempt)
		}
	}
}

// TestUndoFromRefusedWhenAnotherChatRanAfter checks a rewind refuses when
// another chat took a snapshot of the same folder after the target one.
func TestUndoFromRefusedWhenAnotherChatRanAfter(t *testing.T) {
	root := t.TempDir()
	store := New(t.TempDir())
	writeFile(t, filepath.Join(root, "a.txt"), "one\n")
	if _, err := store.Take("chat-a", 1, root); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(root, "a.txt"), "two\n")
	if _, err := store.Take("chat-a", 2, root); err != nil {
		t.Fatal(err)
	}
	time.Sleep(20 * time.Millisecond)
	if _, err := store.Take("chat-b", 1, root); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(root, "a.txt"), "three\n")

	res, ok, err := store.UndoFrom("chat-a", root, 2, 0)
	var refused *UndoRefused
	if !errors.As(err, &refused) || ok {
		t.Fatalf("UndoFrom = %+v, %v, %v; want *UndoRefused", res, ok, err)
	}
	if refused.Other != "chat-b" || refused.OtherTurn != 1 || refused.Turn != 2 {
		t.Fatalf("refusal = %+v, want chat-b turn 1 blocking turn 2", refused)
	}
	if got := readFile(t, filepath.Join(root, "a.txt")); got != "three\n" {
		t.Fatalf("a.txt = %q, want it untouched", got)
	}
}
