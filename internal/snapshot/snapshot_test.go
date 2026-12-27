package snapshot

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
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
	writeFile(t, filepath.Join(root, ".ssh", "id_rsa"), "key\n")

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
	writeFile(t, filepath.Join(root, ".ssh", "id_rsa"), "changed key\n")

	res, ok, err := store.UndoLast("chat-1", root)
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
	if got := strings.Join(res.Removed, ","); got != "added.txt,newdir/deep.txt" {
		t.Fatalf("removed = %q, want the files the turn created", got)
	}
	if res.TrashDir == "" {
		t.Fatal("UndoResult.TrashDir is empty after moving unknown files")
	}
	if got := readFile(t, filepath.Join(res.TrashDir, "added.txt")); got != "new\n" {
		t.Fatalf("trashed added.txt = %q, want new", got)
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
	if got := readFile(t, filepath.Join(root, ".ssh", "id_rsa")); got != "changed key\n" {
		t.Fatalf(".ssh was restored, want it left alone: %q", got)
	}

	// The snapshot is used up: a second undo has nothing left.
	if res, ok, err := store.UndoLast("chat-1", root); ok || err != nil {
		t.Fatalf("second UndoLast = %+v, %v, %v; want nothing left", res, ok, err)
	}
	metas := store.List("chat-1")
	if len(metas) != 1 || !metas[0].Undone {
		t.Fatalf("snapshots after undo = %+v, want one marked undone", metas)
	}
}

// TestUndoMovesUnknownFilesToTrash checks a file the snapshot does not know,
// such as a note the person saved into the folder while the turn ran, is not
// deleted by /undo: it is moved to the undo trash with its content intact.
func TestUndoMovesUnknownFilesToTrash(t *testing.T) {
	root := t.TempDir()
	store := New(t.TempDir())
	writeFile(t, filepath.Join(root, "keep.txt"), "v1\n")
	if _, err := store.Take("chat-1", 1, root); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(root, "keep.txt"), "v2\n")
	writeFile(t, filepath.Join(root, "my-note.md"), "important, hand written\n")

	res, ok, err := store.UndoLast("chat-1", root)
	if err != nil || !ok {
		t.Fatalf("UndoLast = %+v, %v, %v", res, ok, err)
	}
	if got := readFile(t, filepath.Join(root, "keep.txt")); got != "v1\n" {
		t.Fatalf("keep.txt = %q, want v1", got)
	}
	if _, err := os.Stat(filepath.Join(root, "my-note.md")); !os.IsNotExist(err) {
		t.Fatalf("my-note.md is still in the workspace: %v", err)
	}
	if got := strings.Join(res.Removed, ","); got != "my-note.md" {
		t.Fatalf("removed = %q, want my-note.md", got)
	}
	if res.TrashDir == "" {
		t.Fatal("UndoResult.TrashDir is empty")
	}
	if got := readFile(t, filepath.Join(res.TrashDir, "my-note.md")); got != "important, hand written\n" {
		t.Fatalf("trashed note = %q, want the original content", got)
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

	res, ok, err := store.UndoLast("chat-1", root)
	if err != nil || !ok || res.Turn != 2 {
		t.Fatalf("first undo = %+v, %v, %v; want turn 2", res, ok, err)
	}
	if got := readFile(t, filepath.Join(root, "a.txt")); got != "two\n" {
		t.Fatalf("after undo of turn 2 a.txt = %q, want two", got)
	}
	res, ok, err = store.UndoLast("chat-1", root)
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
	if res, ok, err := store.UndoLast("chat-1", root); ok || err != nil {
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
	// Creating and removing thousands of files one at a time is slow on
	// Windows (each create and delete goes through the file system filter),
	// so fan out; the cleanup is registered after t.TempDir's so it runs
	// first and leaves the folder empty for t.TempDir's own RemoveAll.
	const workers = 8
	each := func(fn func(i int) error) {
		var wg sync.WaitGroup
		errs := make(chan error, MaxFiles+1)
		for w := 0; w < workers; w++ {
			wg.Add(1)
			go func(w int) {
				defer wg.Done()
				for i := w; i <= MaxFiles; i += workers {
					if err := fn(i); err != nil {
						errs <- err
					}
				}
			}(w)
		}
		wg.Wait()
		close(errs)
		for err := range errs {
			t.Fatal(err)
		}
	}
	each(func(i int) error {
		return os.WriteFile(filepath.Join(root, fmt.Sprintf("f%04d.txt", i)), []byte("x"), 0o600)
	})
	t.Cleanup(func() {
		each(func(i int) error {
			return os.Remove(filepath.Join(root, fmt.Sprintf("f%04d.txt", i)))
		})
	})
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

// TestTakePrunesToConfiguredKeep checks a store keeps the number of
// snapshots WithKeep asks for, and an out-of-range quota falls back to the
// default or the cap.
func TestTakePrunesToConfiguredKeep(t *testing.T) {
	root := t.TempDir()
	store := New(t.TempDir()).WithKeep(3)
	writeFile(t, filepath.Join(root, "a.txt"), "one\n")
	for turn := 1; turn <= 5; turn++ {
		if _, err := store.Take("chat-1", turn, root); err != nil {
			t.Fatal(err)
		}
	}
	metas := store.List("chat-1")
	if len(metas) != 3 {
		t.Fatalf("kept %d snapshots, want 3", len(metas))
	}
	if metas[0].Turn != 3 || metas[len(metas)-1].Turn != 5 {
		t.Fatalf("kept turns %d..%d, want 3..5", metas[0].Turn, metas[len(metas)-1].Turn)
	}
	if got := ClampKeep(0); got != KeepTurns {
		t.Fatalf("ClampKeep(0) = %d, want %d", got, KeepTurns)
	}
	if got := ClampKeep(MaxKeepTurns + 1); got != MaxKeepTurns {
		t.Fatalf("ClampKeep(max+1) = %d, want %d", got, MaxKeepTurns)
	}
	if got := New("").WithKeep(7).keepTurns(); got != 7 {
		t.Fatalf("keepTurns = %d, want 7", got)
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
	if res, ok, err := store.UndoLast("chat-1", root); ok || err != nil {
		t.Fatalf("UndoLast with a missing root = %+v, %v, %v; want nothing to undo", res, ok, err)
	}
}

// TestUndoTamperedMetaStaysInWorkspace checks a snapshot whose meta.json was
// rewritten to point at another folder is skipped: /undo neither deletes nor
// overwrites anything outside the chat's workspace.
func TestUndoTamperedMetaStaysInWorkspace(t *testing.T) {
	root := t.TempDir()
	victim := t.TempDir()
	store := New(t.TempDir())
	writeFile(t, filepath.Join(root, "a.txt"), "one\n")
	writeFile(t, filepath.Join(victim, "keep.txt"), "keep\n")
	if _, err := store.Take("chat-1", 1, root); err != nil {
		t.Fatal(err)
	}
	// A shell rewrites the snapshot metadata: root now points at the victim
	// folder and the file list is emptied, so a restore would delete
	// everything in it. It cannot re-sign the file.
	metaPath := filepath.Join(store.attemptDir("chat-1", 1, 0), "meta.json")
	raw, err := os.ReadFile(metaPath)
	if err != nil {
		t.Fatal(err)
	}
	var obj map[string]any
	if err := json.Unmarshal(raw, &obj); err != nil {
		t.Fatal(err)
	}
	obj["root"] = victim
	obj["files"] = []any{}
	tampered, err := json.MarshalIndent(obj, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(metaPath, tampered, 0o600); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(victim, "added.txt"), "new\n")

	res, ok, err := store.UndoLast("chat-1", root)
	if ok || err != nil {
		t.Fatalf("UndoLast on tampered meta = %+v, %v, %v; want nothing to undo", res, ok, err)
	}
	for _, name := range []string{"keep.txt", "added.txt"} {
		if _, err := os.Stat(filepath.Join(victim, name)); err != nil {
			t.Fatalf("victim file %s was touched by undo: %v", name, err)
		}
	}
	if got := readFile(t, filepath.Join(victim, "keep.txt")); got != "keep\n" {
		t.Fatalf("victim keep.txt = %q, want untouched", got)
	}
	if got := readFile(t, filepath.Join(root, "a.txt")); got != "one\n" {
		t.Fatalf("workspace a.txt = %q, want untouched", got)
	}
	if metas := store.List("chat-1"); len(metas) != 0 {
		t.Fatalf("tampered snapshot was trusted: %+v", metas)
	}
}

// TestSnapshotMetaValidation checks the metadata rules directly: another
// chat's snapshot, a root outside the workspace, yy's data folder, and file
// paths that climb out or land in ignored folders are all refused.
func TestSnapshotMetaValidation(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	yyHome := filepath.Join(t.TempDir(), ".yy")
	t.Setenv("USERPROFILE", filepath.Dir(yyHome))
	t.Setenv("HOME", filepath.Dir(yyHome))

	okMeta := Meta{Session: "chat-1", Turn: 1, Root: root, Files: []File{{Path: "a.txt"}, {Path: "sub/b.txt"}}}
	if err := okMeta.validate("chat-1", root); err != nil {
		t.Fatalf("valid meta refused: %v", err)
	}
	if err := okMeta.validate("chat-2", root); err == nil {
		t.Fatal("a snapshot of another chat was accepted")
	}
	outsideRoot := okMeta
	outsideRoot.Root = outside
	if err := outsideRoot.validate("chat-1", root); err == nil {
		t.Fatal("a root outside the workspace was accepted")
	}
	dataRoot := okMeta
	dataRoot.Root = filepath.Join(yyHome, "sessions")
	if err := dataRoot.validate("chat-1", root); err == nil {
		t.Fatal("a root in yy's data folder was accepted")
	}
	// The default workspace under ~/.yy is an ordinary workspace.
	ws := filepath.Join(yyHome, "workspace")
	wsMeta := Meta{Session: "chat-1", Turn: 1, Root: ws}
	if err := wsMeta.validate("chat-1", ws); err != nil {
		t.Fatalf("default workspace refused: %v", err)
	}
	// A snapshot may cover a subfolder of the workspace.
	sub := okMeta
	sub.Root = filepath.Join(root, "sub")
	if err := sub.validate("chat-1", root); err != nil {
		t.Fatalf("subfolder root refused: %v", err)
	}
	bad := []string{"../escape.txt", "sub/../../escape.txt", "/abs.txt", `C:/Windows/x`, ".git/config", ".ssh/id_rsa", ".yy/config.json", "a//b", "./a.txt"}
	if runtime.GOOS == "windows" {
		bad = append(bad, `a\b`)
	}
	for _, badPath := range bad {
		badMeta := okMeta
		badMeta.Files = []File{{Path: badPath}}
		if err := badMeta.validate("chat-1", root); err == nil {
			t.Errorf("unsafe snapshot path %q was accepted", badPath)
		}
	}
}

// TestCheckerReusesRuleset checks that validating several snapshots with one
// checker compiles a root's sandbox rules once: a chat's diff used to build
// them again for every file of every turn, which took seconds per chat.
func TestCheckerReusesRuleset(t *testing.T) {
	root := t.TempDir()
	var chk checker
	first := Meta{Session: "chat-1", Turn: 1, Root: root, Files: []File{{Path: "a.txt"}}}
	second := Meta{Session: "chat-1", Turn: 2, Root: root, Files: []File{{Path: "b.txt"}}}
	sub := Meta{Session: "chat-1", Turn: 3, Root: filepath.Join(root, "sub"), Files: []File{{Path: "c.txt"}}}
	if err := chk.validate(first, "chat-1", root); err != nil {
		t.Fatalf("valid meta refused: %v", err)
	}
	rs := chk.ruleset(root)
	if err := chk.validate(second, "chat-1", root); err != nil {
		t.Fatalf("valid meta refused: %v", err)
	}
	if got := chk.ruleset(root); got != rs {
		t.Fatal("the ruleset of a root was built again for the next turn")
	}
	if err := chk.validate(sub, "chat-1", root); err != nil {
		t.Fatalf("valid subfolder meta refused: %v", err)
	}
	if chk.ruleset(sub.Root) == rs {
		t.Fatal("a subfolder root shared the ruleset of the workspace root")
	}
	bad := second
	bad.Files = []File{{Path: ".git/config"}}
	if err := chk.validate(bad, "chat-1", root); err == nil {
		t.Fatal("an unsafe path was accepted after a valid snapshot")
	}
	if err := chk.validate(second, "chat-2", root); err == nil {
		t.Fatal("another chat's snapshot was accepted after a valid one")
	}
}

// TestUndoRefusesAcrossSkippedTurn reproduces the F2 probe: turn 1 has a
// snapshot, turn 2's snapshot fails because the workspace holds a file over
// MaxFileBytes, and /undo must refuse instead of falling back to turn 1 and
// deleting the files turn 2 created. The skip marker makes /diff show why.
func TestUndoRefusesAcrossSkippedTurn(t *testing.T) {
	root := t.TempDir()
	store := New(t.TempDir())
	writeFile(t, filepath.Join(root, "a.txt"), "one\n")
	if _, err := store.Take("chat-1", 1, root); err != nil {
		t.Fatalf("turn 1 snapshot: %v", err)
	}
	writeFile(t, filepath.Join(root, "build.bin"), strings.Repeat("x", MaxFileBytes+1))
	writeFile(t, filepath.Join(root, "new.txt"), "new\n")
	if _, err := store.Take("chat-1", 2, root); err == nil {
		t.Fatal("turn 2 snapshot accepted a file over MaxFileBytes")
	}
	skips := store.Skips("chat-1")
	if len(skips) != 1 || skips[0].Turn != 2 || !strings.Contains(skips[0].Reason, "larger than") {
		t.Fatalf("skip markers = %+v, want one for turn 2 naming the oversize file", skips)
	}

	checkUntouched := func(label string) {
		t.Helper()
		for _, p := range []string{"a.txt", "build.bin", "new.txt"} {
			if _, err := os.Stat(filepath.Join(root, p)); err != nil {
				t.Fatalf("%s: %s disappeared: %v", label, p, err)
			}
		}
		if got := readFile(t, filepath.Join(root, "a.txt")); got != "one\n" {
			t.Fatalf("%s: a.txt = %q, want untouched", label, got)
		}
		if metas := store.List("chat-1"); len(metas) != 1 || metas[0].Undone {
			t.Fatalf("%s: snapshots = %+v, want turn 1 still available", label, metas)
		}
	}

	// The app passes the chat's current turn.
	_, ok, err := store.UndoLastFor("chat-1", root, 2)
	var refused *UndoRefused
	if !errors.As(err, &refused) {
		t.Fatalf("UndoLastFor = ok=%v err=%v, want *UndoRefused", ok, err)
	}
	if ok || refused.Turn != 1 || refused.Gap != 2 || !strings.Contains(refused.Reason, "larger than") {
		t.Fatalf("refusal = %+v ok=%v, want turn 1 blocked by turn 2 skip", refused, ok)
	}
	checkUntouched("UndoLastFor")

	// Even without the current turn the skip marker blocks the walk back.
	_, ok, err = store.UndoLast("chat-1", root)
	if !errors.As(err, &refused) || ok || refused.Turn != 1 || refused.Gap != 2 {
		t.Fatalf("UndoLast = ok=%v err=%v, want the same refusal", ok, err)
	}
	checkUntouched("UndoLast")
}

// TestUndoRefusesStaleNewestTurn checks the freshness check catches a newest
// turn with no snapshot even when no skip marker was written (for example a
// crash before the marker landed): the current turn being newer than every
// snapshot refuses the undo.
func TestUndoRefusesStaleNewestTurn(t *testing.T) {
	root := t.TempDir()
	store := New(t.TempDir())
	writeFile(t, filepath.Join(root, "a.txt"), "one\n")
	if _, err := store.Take("chat-1", 1, root); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(root, "new.txt"), "new\n")
	_, ok, err := store.UndoLastFor("chat-1", root, 2)
	var refused *UndoRefused
	if !errors.As(err, &refused) || ok {
		t.Fatalf("UndoLastFor = ok=%v err=%v, want *UndoRefused", ok, err)
	}
	if !refused.Stale || refused.Turn != 1 || refused.Gap != 2 {
		t.Fatalf("refusal = %+v, want stale gap turn 2 over snapshot 1", refused)
	}
	if _, err := os.Stat(filepath.Join(root, "new.txt")); err != nil {
		t.Fatalf("new.txt was removed by a refused undo: %v", err)
	}
	if got := readFile(t, filepath.Join(root, "a.txt")); got != "one\n" {
		t.Fatalf("a.txt = %q, want untouched", got)
	}
}

// TestSkipMarkerTamperIgnored checks a skip marker rewritten outside yy is
// ignored: it neither invents a refusal nor hides one the freshness check
// still catches.
func TestSkipMarkerTamperIgnored(t *testing.T) {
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
	marker := filepath.Join(store.skippedDir("chat-1"), "turn-0002.json")
	data, err := os.ReadFile(marker)
	if err != nil {
		t.Fatal(err)
	}
	var obj map[string]any
	if err := json.Unmarshal(data, &obj); err != nil {
		t.Fatal(err)
	}
	obj["reason"] = "forged"
	forged, err := json.Marshal(obj)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(marker, forged, 0o600); err != nil {
		t.Fatal(err)
	}
	if skips := store.Skips("chat-1"); len(skips) != 0 {
		t.Fatalf("forged skip marker was trusted: %+v", skips)
	}
	// Without the marker the app's current-turn check still refuses.
	if _, _, err := store.UndoLastFor("chat-1", root, 2); !errors.As(err, new(*UndoRefused)) {
		t.Fatalf("UndoLastFor after forged marker = %v, want refusal", err)
	}
}

// TestUndoLeavesCachesAlone checks a cache folder filled by a command is
// neither copied into a snapshot nor put back or removed by undo, and an
// older snapshot that did copy one still undoes its other files.
func TestUndoLeavesCachesAlone(t *testing.T) {
	root := t.TempDir()
	store := New(t.TempDir())
	writeFile(t, filepath.Join(root, "a.txt"), "one\n")
	cache := filepath.Join(root, ".npm-cache", "_cacache", "x")
	writeFile(t, cache, "before\n")
	meta, err := store.Take("chat-1", 1, root)
	if err != nil {
		t.Fatal(err)
	}
	if len(meta.Files) != 1 || meta.Files[0].Path != "a.txt" {
		t.Fatalf("snapshot files = %+v, want only a.txt", meta.Files)
	}
	// An older yy copied the cache into the snapshot: add it to the meta
	// and its saved copy, then change both the file and the cache.
	dir := store.attemptDir("chat-1", 1, 0)
	writeFile(t, filepath.Join(dir, "files", ".npm-cache", "_cacache", "x"), "before\n")
	meta.Files = append(meta.Files, File{Path: ".npm-cache/_cacache/x", Size: 7})
	if err := writeMeta(dir, meta); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(root, "a.txt"), "two\n")
	writeFile(t, cache, "after\n")
	writeFile(t, filepath.Join(root, ".npm-cache", "_cacache", "new"), "new\n")
	if got := store.Changes("chat-1", root); len(got) != 1 || got[0].Path != "a.txt" {
		t.Fatalf("changes = %+v, want only a.txt", got)
	}
	res, ok, err := store.UndoLast("chat-1", root)
	if err != nil || !ok {
		t.Fatalf("UndoLast = %+v, %v, %v", res, ok, err)
	}
	if strings.Join(res.Restored, ",") != "a.txt" || len(res.Removed) != 0 {
		t.Fatalf("undo touched %v / %v, want only a.txt restored", res.Restored, res.Removed)
	}
	if got := readFile(t, cache); got != "after\n" {
		t.Fatalf("cache = %q, want left alone", got)
	}
	if got := readFile(t, filepath.Join(root, ".npm-cache", "_cacache", "new")); got != "new\n" {
		t.Fatalf("new cache file = %q, want left alone", got)
	}
	if got := readFile(t, filepath.Join(root, "a.txt")); got != "one\n" {
		t.Fatalf("a.txt = %q, want restored", got)
	}
}

func TestSnapshotSkipsPydepsFolder(t *testing.T) {
	root := t.TempDir()
	store := New(t.TempDir())
	writeFile(t, filepath.Join(root, "a.txt"), "one\n")
	// A pip --target .pydeps native extension larger than MaxFileBytes must
	// not stop the whole snapshot, nor be moved by an undo.
	big := make([]byte, MaxFileBytes+1024)
	pyd := filepath.Join(root, ".pydeps", "resvg_py", "resvg_py.pyd")
	writeFile(t, pyd, string(big))
	meta, err := store.Take("chat-1", 1, root)
	if err != nil {
		t.Fatalf("Take with a large file in .pydeps: %v", err)
	}
	if len(meta.Files) != 1 || meta.Files[0].Path != "a.txt" {
		t.Fatalf("snapshot files = %+v, want only a.txt", meta.Files)
	}
	if len(store.Skips("chat-1")) != 0 {
		t.Fatal("a skipped marker was recorded for a folder .pydeps")
	}
	writeFile(t, filepath.Join(root, "a.txt"), "two\n")
	if _, ok, err := store.UndoLast("chat-1", root); err != nil || !ok {
		t.Fatalf("UndoLast = %v, %v", ok, err)
	}
	if got := readFile(t, filepath.Join(root, "a.txt")); got != "one\n" {
		t.Fatalf("a.txt = %q, want restored", got)
	}
	if got := readFile(t, pyd); len(got) != len(big) {
		t.Fatalf(".pydeps file size = %d, want %d (left alone)", len(got), len(big))
	}
}

// TestSnapshotHonorsYYIgnore checks a workspace's .yyignore leaves its
// paths out of snapshots, turn diffs and undo, while other files keep
// being copied and restored.
func TestSnapshotHonorsYYIgnore(t *testing.T) {
	root := t.TempDir()
	store := New(t.TempDir())
	writeFile(t, filepath.Join(root, "a.txt"), "one\n")
	writeFile(t, filepath.Join(root, "notes", "keep.md"), "keep\n")
	writeFile(t, filepath.Join(root, "secret", "private.txt"), "before\n")
	writeFile(t, filepath.Join(root, "build.log"), "log\n")
	writeFile(t, filepath.Join(root, ".yyignore"), "secret/\n*.log\n")
	meta, err := store.Take("chat-1", 1, root)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]bool{}
	for _, f := range meta.Files {
		got[f.Path] = true
	}
	for _, want := range []string{"a.txt", "notes/keep.md", ".yyignore"} {
		if !got[want] {
			t.Errorf("snapshot lacks %q: %+v", want, meta.Files)
		}
	}
	for _, skipped := range []string{"secret/private.txt", "build.log"} {
		if got[skipped] {
			t.Errorf("snapshot copied ignored %q: %+v", skipped, meta.Files)
		}
	}
	writeFile(t, filepath.Join(root, "a.txt"), "two\n")
	writeFile(t, filepath.Join(root, "secret", "private.txt"), "after\n")
	writeFile(t, filepath.Join(root, "secret", "new.txt"), "new\n")
	if diffs := store.Changes("chat-1", root); len(diffs) != 1 || diffs[0].Path != "a.txt" {
		t.Fatalf("changes = %+v, want only a.txt", diffs)
	}
	res, ok, err := store.UndoLast("chat-1", root)
	if err != nil || !ok {
		t.Fatalf("UndoLast = %+v, %v, %v", res, ok, err)
	}
	if strings.Join(res.Restored, ",") != "a.txt" || len(res.Removed) != 0 {
		t.Fatalf("undo touched %v / %v, want only a.txt restored", res.Restored, res.Removed)
	}
	if got := readFile(t, filepath.Join(root, "a.txt")); got != "one\n" {
		t.Fatalf("a.txt = %q, want restored", got)
	}
	if got := readFile(t, filepath.Join(root, "secret", "private.txt")); got != "after\n" {
		t.Fatalf("ignored file = %q, want left alone", got)
	}
	if got := readFile(t, filepath.Join(root, "secret", "new.txt")); got != "new\n" {
		t.Fatalf("new ignored file = %q, want left alone", got)
	}
}
