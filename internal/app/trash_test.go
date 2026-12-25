package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestTrashTargetsReadsPlainDeletes checks the trash takes over plain delete
// commands only, leaving shell syntax, globs, unknown options and other
// programs to the shell.
func TestTrashTargetsReadsPlainDeletes(t *testing.T) {
	good := []struct {
		command string
		want    []string
	}{
		{"rm -rf build", []string{"build"}},
		{"rm a.txt b.txt", []string{"a.txt", "b.txt"}},
		{"rm -- -weird.txt", []string{"-weird.txt"}},
		{"del /q /s build", []string{"build"}},
		{"Remove-Item -Recurse -Force build", []string{"build"}},
		{"Remove-Item -Path build -Recurse", []string{"build"}},
		{"remove-item -literalpath:sub/x.txt", []string{"sub/x.txt"}},
		{`rm "my file.txt"`, []string{"my file.txt"}},
	}
	for _, tc := range good {
		got, ok := trashTargets(tc.command)
		if !ok || strings.Join(got, "|") != strings.Join(tc.want, "|") {
			t.Errorf("trashTargets(%q) = %v %v, want %v true", tc.command, got, ok, tc.want)
		}
	}
	bad := []string{
		"rm -rf build && echo done",
		"rm -rf build; echo done",
		"rm -rf build | cat",
		"rm -rf build/*",
		"rm -rf $DIR",
		"rm -rf %TEMP%",
		"rm -rf `pwd`",
		"find . -name '*.log' -delete",
		"echo rm -rf build",
		"rm",
		"rm -rf",
		"rm --interactive=always build",
		"Remove-Item -Filter *.log build",
		`rm "unclosed.txt`,
	}
	for _, c := range bad {
		if got, ok := trashTargets(c); ok {
			t.Errorf("trashTargets(%q) = %v, want false", c, got)
		}
	}
}

// TestTrashMoveKeepsWorkspacePathsOnly checks only existing paths inside the
// workspace, never .yy or the root itself, are moved under .yy/trash.
func TestTrashMoveKeepsWorkspacePathsOnly(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "note.txt"), []byte("keep me\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "sub", "x.txt"), []byte("nested\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, ".yy", "plans"), 0o755); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(filepath.Dir(root), "trash-outside.txt")
	if err := os.WriteFile(outside, []byte("stay\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Remove(outside) })

	for _, c := range []string{
		"rm -rf ../trash-outside.txt",
		"rm -rf " + outside,
		"rm -rf .yy",
		"rm -rf .",
		"rm -rf missing.txt",
		"rm -rf note.txt missing.txt",
	} {
		if msg, ok := trashMoveCommand(root, root, c); ok {
			t.Errorf("trashMoveCommand(%q) = %q, want false", c, msg)
		}
	}
	if _, err := os.Stat(outside); err != nil {
		t.Fatal("a path outside the workspace was moved")
	}

	msg, ok := trashMoveCommand(root, root, "rm -rf note.txt sub sub/x.txt")
	if !ok {
		t.Fatal("a plain delete was not taken over by the trash")
	}
	if !strings.Contains(msg, "Moved 2 item(s) to the trash") || !strings.Contains(msg, "/trash restore") {
		t.Fatalf("message = %q", msg)
	}
	for _, p := range []string{"note.txt", "sub"} {
		if _, err := os.Lstat(filepath.Join(root, p)); !os.IsNotExist(err) {
			t.Fatalf("%s is still in the workspace (err %v)", p, err)
		}
	}
	entries := readTrashEntries(root)
	if len(entries) != 1 || len(entries[0].Items) != 2 {
		t.Fatalf("trash entries = %+v, want one entry with two items", entries)
	}
	entryDir := filepath.Join(trashRoot(root), entries[0].ID)
	data, err := os.ReadFile(filepath.Join(entryDir, "note.txt"))
	if err != nil || string(data) != "keep me\n" {
		t.Fatalf("trashed note.txt = %q, err %v", data, err)
	}
	if data, err := os.ReadFile(filepath.Join(entryDir, "sub", "x.txt")); err != nil || string(data) != "nested\n" {
		t.Fatalf("trashed sub/x.txt = %q, err %v", data, err)
	}
}

// TestBashDeleteGoesToTrashAndRestores runs a plain delete through the real
// agent: the files move to .yy/trash, the tool result says where, /trash
// lists and restores them, and /trash empty removes the trash for good.
func TestBashDeleteGoesToTrashAndRestores(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "note.txt"), []byte("keep me\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "sub", "x.txt"), []byte("nested\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	fm, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call-1", name: "bash", args: `{"command":"rm -rf note.txt sub"}`}},
		modelTurn{text: "deleted"},
		modelTurn{call: &modelCall{id: "call-2", name: "bash", args: `{"command":"rm note.txt"}`}},
		modelTurn{text: "deleted again"},
	)
	a, tt := projectApp(t, dir, baseURL)
	sendAndWait(t, tt, a, "delete note.txt and sub")
	joined := strings.Join(fm.lastToolResults(), "\n")
	if !strings.Contains(joined, "Moved 2 item(s) to the trash") {
		t.Fatalf("tool result = %q, want the trash move message", joined)
	}
	if _, err := os.Lstat(filepath.Join(dir, "note.txt")); !os.IsNotExist(err) {
		t.Fatalf("note.txt was not moved to the trash (err %v)", err)
	}
	if _, err := os.Lstat(filepath.Join(dir, "sub")); !os.IsNotExist(err) {
		t.Fatalf("sub was not moved to the trash (err %v)", err)
	}
	entries := readTrashEntries(dir)
	if len(entries) != 1 || len(entries[0].Items) != 2 {
		t.Fatalf("trash entries = %+v, want one entry with two items", entries)
	}

	sendTurn(t, tt, a, "/trash list")
	list := lastReplyText(a)
	if !strings.Contains(list, entries[0].ID) || !strings.Contains(list, "\n  note.txt") || !strings.Contains(list, "\n  sub") {
		t.Fatalf("/trash list = %q", list)
	}

	sendTurn(t, tt, a, "/trash restore latest")
	restored := lastReplyText(a)
	if !strings.Contains(restored, "Restored 2 item(s)") {
		t.Fatalf("/trash restore = %q", restored)
	}
	if data, err := os.ReadFile(filepath.Join(dir, "note.txt")); err != nil || string(data) != "keep me\n" {
		t.Fatalf("restored note.txt = %q, err %v", data, err)
	}
	if data, err := os.ReadFile(filepath.Join(dir, "sub", "x.txt")); err != nil || string(data) != "nested\n" {
		t.Fatalf("restored sub/x.txt = %q, err %v", data, err)
	}
	if entries := readTrashEntries(dir); len(entries) != 0 {
		t.Fatalf("trash entries after restore = %+v, want none", entries)
	}

	sendTurn(t, tt, a, "/trash list")
	if got := lastReplyText(a); !strings.Contains(got, "Trash is empty") {
		t.Fatalf("/trash list after restore = %q", got)
	}

	// A second delete, then /trash empty removes the trash for good.
	sendTurn(t, tt, a, "delete note.txt")
	sendTurn(t, tt, a, "/trash empty")
	if got := lastReplyText(a); !strings.Contains(got, "Emptied the trash") {
		t.Fatalf("/trash empty = %q", got)
	}
	if _, err := os.Stat(trashRoot(dir)); !os.IsNotExist(err) {
		t.Fatalf("the trash folder is still there after /trash empty (err %v)", err)
	}
}
