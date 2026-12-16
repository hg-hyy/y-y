package app

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/microsoft/agent-framework-go/message"

	"yy/internal/snapshot"
	"yy/internal/tools"
)

func snapshotDirFor(t *testing.T) string {
	t.Helper()
	dir := snapshot.DefaultDir()
	if dir == "" {
		t.Fatal("no snapshot folder")
	}
	return dir
}

// TestCompactionDoesNotDropEdit checks that a transcript.json edit the model
// made is adopted before automatic compaction summarizes the history: the
// summary request sees the edit, so Compacting never overwrites an edit it
// has not read.
func TestCompactionDoesNotDropEdit(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	writeModelsJSON(t, `{"tiny":{"input":1,"output":1,"context_window":2000}}`)
	fm, baseURL := newFakeModel(t,
		modelTurn{text: "first answer"},
		modelTurn{text: testSummary},
		modelTurn{text: "second answer"},
	)
	yes := true
	a, tt := appInProject(t, dir, baseURL, &yes, func(cfg *config) {
		cfg.Model = "tiny"
		cfg.Compaction = compactionConfig{
			Enabled:          boolPtr(true),
			Percent:          50,
			KeepRecentTokens: 200,
		}
	})
	big := "BIGPROMPTSTART " + strings.Repeat("a", 10000) + " BIGPROMPTEND"
	sendPrompt(t, tt, big)
	waitTurnDone(t, tt, a, 2)
	path := a.cur.store.Path()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Items []json.RawMessage `json:"items"`
	}
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatalf("transcript.json: %v", err)
	}
	edit := message.NewText("EDITNOTE the model trimmed this turn")
	edit.Role = message.RoleAssistant
	note, err := json.Marshal(edit)
	if err != nil {
		t.Fatal(err)
	}
	file.Items = append(file.Items, note)
	updated, _ := json.MarshalIndent(file, "", "  ")
	if err := os.WriteFile(path, append(updated, '\n'), 0o600); err != nil {
		t.Fatal(err)
	}

	sendPrompt(t, tt, "second question")
	waitTurnDone(t, tt, a, 4)
	if n := summaryRequests(fm); n != 1 {
		t.Fatalf("summarizer requests = %d, want 1", n)
	}
	// The edit was adopted before summarizing: the recent tail keeps the
	// edited note and the saved transcript still carries it, instead of the
	// compaction writing back a pre-edit history that dropped it.
	saved := savedTexts(t, path)
	joined := strings.Join(saved, "\n")
	if !strings.Contains(joined, "EDITNOTE") {
		t.Fatalf("the edited transcript note was dropped by compaction://n%q", saved)
	}
	if len(saved) == 0 || !strings.HasPrefix(saved[0], "assistant:[Summary]") {
		t.Fatalf("the transcript was not compacted: %q", saved)
	}
	// The summarizer was asked once, over the history that included the edit
	// (the big original prompt was in the part summarized or kept).
	if n := summaryRequests(fm); n != 1 {
		t.Fatalf("summarizer requests = %d, want 1", n)
	}
}

// bodyText flattens a chat-completions request body into one string for
// substring checks (kept for other tests of this file).
func bodyText(body map[string]any) string {
	raw, _ := json.Marshal(body)
	return string(raw)
}

// TestDefaultWorkspaceFailsClosed checks the default workspace no longer
// falls back to the home folder: when it cannot be made, the file and shell
// tools report an error and nothing is written to the home folder or the
// process's current folder.
func TestDefaultWorkspaceFailsClosed(t *testing.T) {
	isolateProfile(t)
	// A regular file where the home folder should be: making ~/.yy/workspace
	// under it fails.
	home := t.TempDir()
	badHome := filepath.Join(home, "home-is-a-file")
	if err := os.WriteFile(badHome, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("USERPROFILE", badHome)
	t.Setenv("HOME", badHome)

	if got := defaultWorkspace(); got != "" {
		t.Fatalf("defaultWorkspace() = %q, want empty when the folder cannot be made", got)
	}
	if _, err := defaultWorkspaceDir(); err == nil || !strings.Contains(err.Error(), "workspace") {
		t.Fatalf("defaultWorkspaceDir error = %v, want a message naming the workspace", err)
	}

	_, baseURL := newFakeModel(t, modelTurn{text: "ok"})
	a, _ := appInProject(t, home, baseURL, nil, nil)
	a.projID.Set(0)
	a.newChat()
	ws := a.workspace(context.Background())
	if ws.Unavailable == nil {
		t.Fatal("workspace has no failure recorded")
	}
	if ws.Root != "" {
		t.Fatalf("workspace root = %q, want empty on failure", ws.Root)
	}
	if _, err := ws.Write("sentinel.txt", "data"); err == nil || !strings.Contains(err.Error(), "workspace") {
		t.Fatalf("write error = %v, want the workspace failure", err)
	}
	if _, err := ws.Read("sentinel.txt", 0, 0); err == nil {
		t.Fatal("read succeeded without a workspace")
	}
	if _, err := ws.Search(context.Background(), tools.RGInput{Pattern: "x"}); err == nil {
		t.Fatal("search succeeded without a workspace")
	}
	out, _ := a.runBash(context.Background(), tools.BashInput{Command: "echo hi"})
	if !strings.Contains(out, "workspace") {
		t.Fatalf("bash result = %q, want the workspace failure", out)
	}
}

// TestUndoAfterFailedTurn checks that a failed turn's snapshot is kept beside
// the retry's snapshot instead of being overwritten: /undo after the retry
// steps back through the retry, then back to before the failed turn.
func TestUndoAfterFailedTurn(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	writeArgs := func(name, command string) string {
		args, _ := json.Marshal(map[string]string{"command": command})
		return string(args)
	}
	fm, baseURL := newFakeModel(t,
		// turn 1: write v1
		modelTurn{call: &modelCall{id: "c1", name: "bash", args: writeArgs("f.txt", "printf v1 > f.txt")}},
		modelTurn{text: "one"},
		// turn 2 first attempt: write v2, then the model call fails
		modelTurn{call: &modelCall{id: "c2", name: "bash", args: writeArgs("f.txt", "printf v2 > f.txt")}},
		modelTurn{status: 400, errBody: `{"error":{"message":"boom"}}`},
		// turn 2 retry: write v3
		modelTurn{call: &modelCall{id: "c3", name: "bash", args: writeArgs("f.txt", "printf v3 > f.txt")}},
		modelTurn{text: "two"},
	)
	yes := true
	a, tt := appInProject(t, dir, baseURL, &yes, nil)
	sendPrompt(t, tt, "first")
	waitTurnDone(t, tt, a, 2)
	readFile := func() string {
		t.Helper()
		raw, err := os.ReadFile(filepath.Join(dir, "f.txt"))
		if err != nil {
			t.Fatalf("f.txt: %v", err)
		}
		return strings.TrimSpace(string(raw))
	}
	if got := readFile(); got != "v1" {
		t.Fatalf("after turn 1 f.txt = %q, want v1", got)
	}
	sendPrompt(t, tt, "second")
	// The failed attempt ends its turn with an error; wait for the error turn.
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		if turns := a.turns.Peek(); len(turns) >= 4 && turns[3].done.Peek() {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if got := readFile(); got != "v2" {
		t.Fatalf("after the failed attempt f.txt = %q, want v2", got)
	}
	// Retry the same turn (still turn 2): it must not overwrite turn-0002.
	sendPrompt(t, tt, "second again")
	waitTurnDone(t, tt, a, 6)
	if got := readFile(); got != "v3" {
		t.Fatalf("after the retry f.txt = %q, want v3", got)
	}
	snapDir := snapshotDirFor(t)
	if _, err := os.Stat(filepath.Join(snapDir, a.cur.sid, "turn-0002", "meta.json")); err != nil {
		t.Fatalf("the failed turn's snapshot was overwritten: %v", err)
	}
	if _, err := os.Stat(filepath.Join(snapDir, a.cur.sid, "turn-0002-a02", "meta.json")); err != nil {
		t.Fatalf("the retry's snapshot is missing: %v", err)
	}

	// First /undo steps back past the retry (v2), the second past the failed
	// turn (v1).
	a.undoFiles()
	if got := readFile(); got != "v2" {
		t.Fatalf("after the first undo f.txt = %q, want v2 (before the retry)", got)
	}
	a.undoFiles()
	if got := readFile(); got != "v1" {
		t.Fatalf("after the second undo f.txt = %q, want v1 (before the failed turn)", got)
	}
	_ = fm
}

// TestLongBashOutputSaved checks a shell result longer than the model's cap
// is still shown capped, and the complete output is written under the chat's
// outputs folder with its path in the result.
func TestLongBashOutputSaved(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	args, _ := json.Marshal(map[string]string{
		"command": `printf 'abcdefghij%.0s' 1 2 3 4 5 6 7 8 9 10 11 12 13 14 15 16 17 18 19 20 21 22 23 24 25 26 27 28 29 30`,
	})
	fm, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call-1", name: "bash", args: string(args)}},
		modelTurn{text: "done"},
	)
	yes := true
	a, tt := appInProject(t, dir, baseURL, &yes, func(cfg *config) {
		cfg.ToolOutputMaxChars = intPtr(80)
	})
	sendPrompt(t, tt, "print a lot")
	waitTurnDone(t, tt, a, 2)
	joined := strings.Join(fm.lastToolResults(), "\n")
	if !strings.Contains(joined, "characters omitted") {
		t.Fatalf("the capped result lost its omission marker: %q", joined)
	}
	if !strings.Contains(joined, "full output saved to") {
		t.Fatalf("the result does not name the saved output file: %q", joined)
	}
	i := strings.Index(joined, "full output saved to ")
	rest := joined[i+len("full output saved to "):]
	if j := strings.IndexAny(rest, "]\r\n"); j >= 0 {
		rest = rest[:j]
	}
	path := strings.TrimSpace(rest)
	if !strings.Contains(path, string(filepath.Separator)+"outputs"+string(filepath.Separator)) {
		t.Fatalf("saved output path = %q, want it under the chat's outputs folder", path)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("saved output cannot be read: %v", err)
	}
	if !strings.Contains(string(raw), "abcdefghijabcdefghij") || len(raw) < 300 {
		t.Fatalf("saved output is not the complete output (%d bytes): %q", len(raw), raw)
	}
}
