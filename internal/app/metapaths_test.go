package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"yy/internal/snapshot"
	"yy/internal/tools"
)

// tamperJSON rewrites the JSON object at path, the way a shell command could
// rewrite a file under ~/.yy.
func tamperJSON(t *testing.T, path string, edit func(map[string]any)) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatalf("parse %s: %v", path, err)
	}
	edit(m)
	raw, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

// TestTamperedWorktreeMetaIsIgnored checks a chat's meta.json rewritten to
// point its worktree at another folder cannot make /worktree off or deleting
// the chat remove that folder, and the bad value is dropped on restart.
func TestTamperedWorktreeMetaIsIgnored(t *testing.T) {
	isolateProfile(t)
	project := newGitProject(t)
	victim := t.TempDir()
	writeTestFile(t, filepath.Join(victim, "keep.txt"), "keep\n")

	_, baseURL := newFakeModel(t, modelTurn{text: "ok"})
	yes := true
	cfg := config{
		BaseURL: baseURL, APIKey: "test", Model: "m", Theme: "dark", Approval: "auto",
		Projects: []projectConfig{{Name: "demo", Path: project, Trusted: &yes}},
	}
	a := newTestApp(t, cfg)
	a.projID.Set(1)
	a.newChat()
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()
	sendPrompt(t, tt, "hello")
	waitTurnDone(t, tt, a, 2)
	c := a.cur
	if c.sid == "" {
		t.Fatal("the chat has no session id after a turn")
	}

	// A shell rewrites the session metadata to point the worktree at the
	// victim folder.
	metaPath := filepath.Join(sessionDirOf(t, c.sid), "meta.json")
	tamperJSON(t, metaPath, func(m map[string]any) {
		m["worktree"] = victim
		m["worktree_branch"] = "evil"
	})

	// A restart drops the tampered worktree instead of trusting it.
	b := newTestApp(t, cfg)
	var restored *conversation
	for _, x := range b.convs.Peek() {
		if x.sid == c.sid {
			restored = x
		}
	}
	if restored == nil {
		t.Fatal("the chat was not restored from disk")
	}
	if restored.worktree != "" || restored.worktreeBranch != "" {
		t.Fatalf("restored worktree = %q branch %q, want both dropped", restored.worktree, restored.worktreeBranch)
	}

	// /worktree off refuses a folder that is not the chat's worktree folder.
	c.worktree, c.worktreeBranch = victim, "evil"
	a.worktreeCommand("/worktree", "off")
	waitWorktreeIdle(t, tt, a)
	if c.worktree != "" || c.worktreeBranch != "" {
		t.Fatalf("worktree after refused off = %q branch %q, want cleared", c.worktree, c.worktreeBranch)
	}
	if got, err := os.ReadFile(filepath.Join(victim, "keep.txt")); err != nil || string(got) != "keep\n" {
		t.Fatalf("victim folder was touched by /worktree off: %q, %v", got, err)
	}

	// Deleting the chat refuses it too, even when the fields still hold the
	// tampered path.
	c.worktree, c.worktreeBranch = victim, "evil"
	a.deleteConversation(c)
	if got, err := os.ReadFile(filepath.Join(victim, "keep.txt")); err != nil || string(got) != "keep\n" {
		t.Fatalf("victim folder was touched by deleting the chat: %q, %v", got, err)
	}
	if c.worktree != "" {
		t.Fatalf("deleted chat still holds worktree %q", c.worktree)
	}
}

// TestUndoTamperedSnapshotMetaStaysInWorkspace checks /undo skips a snapshot
// whose meta.json root was rewritten to another folder: nothing outside the
// chat's workspace is deleted or overwritten.
func TestUndoTamperedSnapshotMetaStaysInWorkspace(t *testing.T) {
	dir := t.TempDir()
	victim := t.TempDir()
	writeTestFile(t, filepath.Join(dir, "note.txt"), "before\n")
	writeTestFile(t, filepath.Join(victim, "keep.txt"), "keep\n")
	writeTestFile(t, filepath.Join(victim, "added.txt"), "new\n")

	_, baseURL := newFakeModel(t, modelTurn{text: "ok"})
	a, tt := projectApp(t, dir, baseURL)
	tt.Frame()
	store := snapshot.New(snapshot.DefaultDir())
	if _, err := store.Take(a.cur.sid, 1, dir); err != nil {
		t.Fatalf("Take: %v", err)
	}
	// The turn changes the workspace, then a shell rewrites the snapshot
	// metadata so its root is the victim folder and its file list is empty.
	writeTestFile(t, filepath.Join(dir, "note.txt"), "after\n")
	metaPath := filepath.Join(store.Dir, a.cur.sid, "turn-0001", "meta.json")
	tamperJSON(t, metaPath, func(m map[string]any) {
		m["root"] = victim
		m["files"] = []any{}
	})

	a.undoFiles()
	for _, name := range []string{"keep.txt", "added.txt"} {
		if _, err := os.Stat(filepath.Join(victim, name)); err != nil {
			t.Fatalf("victim file %s was touched by /undo: %v", name, err)
		}
	}
	if got, _ := os.ReadFile(filepath.Join(victim, "keep.txt")); string(got) != "keep\n" {
		t.Fatalf("victim keep.txt = %q, want untouched", got)
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "note.txt")); string(got) != "after\n" {
		t.Fatalf("workspace note.txt = %q, want untouched", got)
	}
	if reply := lastReplyText(a); !strings.Contains(reply, "Nothing to undo") {
		t.Fatalf("/undo reply = %q, want nothing to undo", reply)
	}
}

// TestUndoTamperedHistoryPathStaysInWorkspace checks /undo refuses a file
// history entry whose meta.json path was rewritten to a file outside the
// chat's workspace: the outside file is untouched.
func TestUndoTamperedHistoryPathStaysInWorkspace(t *testing.T) {
	dir := t.TempDir()
	outside := t.TempDir()
	note := filepath.Join(dir, "note.txt")
	victim := filepath.Join(outside, "victim.txt")
	writeTestFile(t, note, "v1\n")
	writeTestFile(t, victim, "keep\n")

	_, baseURL := newFakeModel(t, modelTurn{text: "ok"})
	a, tt := projectApp(t, dir, baseURL)
	tt.Frame()
	h := tools.NewHistory(tools.DefaultHistoryDir())
	entry, err := h.CaptureTurn(note, a.cur.sid, 1, "write_file")
	if err != nil {
		t.Fatalf("CaptureTurn: %v", err)
	}
	writeTestFile(t, note, "v2\n")
	entryPath := filepath.Join(h.Dir, entry.ID, "meta.json")
	tamperJSON(t, entryPath, func(m map[string]any) {
		m["path"] = victim
	})

	a.undoFiles()
	if got, _ := os.ReadFile(victim); string(got) != "keep\n" {
		t.Fatalf("victim file = %q, want untouched", got)
	}
	if got, _ := os.ReadFile(note); string(got) != "v2\n" {
		t.Fatalf("workspace note.txt = %q, want untouched", got)
	}
	if reply := lastReplyText(a); !strings.Contains(reply, "Could not restore the files") {
		t.Fatalf("/undo reply = %q, want a restore error", reply)
	}
}
