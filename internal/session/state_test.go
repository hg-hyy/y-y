package session

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestStateFoldsJournal checks the state index follows the journal: a
// turn_start opens the turn with its goal and plan, each tool event adds a
// completed step, turn_end closes it, a turn_start while open carries the
// completed steps forward, clear resets, and other events leave state.json
// alone.
func TestStateFoldsJournal(t *testing.T) {
	dir := t.TempDir()
	if st, err := LoadState(dir); err != nil || st != nil {
		t.Fatalf("missing state = %+v, %v; want nil, nil", st, err)
	}
	now := time.Unix(7000, 0)
	if err := AppendEvent(dir, Event{At: now, Type: "turn_start", Turn: 1, Goal: "fix the bug", Plan: "read-only plan mode"}); err != nil {
		t.Fatal(err)
	}
	st, err := LoadState(dir)
	if err != nil || st == nil {
		t.Fatalf("LoadState: %+v, %v", st, err)
	}
	if !st.Open || st.Turn != 1 || st.Goal != "fix the bug" || st.Plan != "read-only plan mode" || len(st.Completed) != 0 {
		t.Fatalf("after turn_start: %+v", st)
	}
	if err := AppendEvent(dir, Event{At: now.Add(time.Second), Type: "tool", Turn: 1, CallID: "c1", Tool: "write_file", Digest: "abc"}); err != nil {
		t.Fatal(err)
	}
	if err := AppendEvent(dir, Event{At: now.Add(2 * time.Second), Type: "tool", Turn: 1, CallID: "c2", Tool: "bash", Failed: true}); err != nil {
		t.Fatal(err)
	}
	st, _ = LoadState(dir)
	if len(st.Completed) != 2 || !st.Completed[0].OK || st.Completed[0].CallID != "c1" || st.Completed[0].Digest != "abc" || st.Completed[1].OK || st.Completed[1].Tool != "bash" {
		t.Fatalf("completed = %+v", st.Completed)
	}
	if err := AppendEvent(dir, Event{At: now.Add(3 * time.Second), Type: "turn_end", Turn: 1, Text: "done"}); err != nil {
		t.Fatal(err)
	}
	st, _ = LoadState(dir)
	if st.Open {
		t.Fatalf("turn_end left the state open: %+v", st)
	}
	// A new turn after a closed one starts with no carried steps.
	if err := AppendEvent(dir, Event{At: now.Add(4 * time.Second), Type: "turn_start", Turn: 2, Goal: "next"}); err != nil {
		t.Fatal(err)
	}
	if err := AppendEvent(dir, Event{At: now.Add(5 * time.Second), Type: "tool", Turn: 2, CallID: "c3", Tool: "read_file"}); err != nil {
		t.Fatal(err)
	}
	st, _ = LoadState(dir)
	if !st.Open || st.Turn != 2 || len(st.Completed) != 1 || st.Completed[0].CallID != "c3" {
		t.Fatalf("turn 2 state = %+v", st)
	}
	// A turn_start while the previous turn is still open carries its
	// completed steps forward (the interrupted turn's list is not lost).
	if err := AppendEvent(dir, Event{At: now.Add(6 * time.Second), Type: "turn_start", Turn: 3, Goal: "resume"}); err != nil {
		t.Fatal(err)
	}
	st, _ = LoadState(dir)
	if st.Turn != 3 || !st.Open || len(st.Completed) != 1 || st.Completed[0].CallID != "c3" {
		t.Fatalf("carried state = %+v", st)
	}
	// An event that is not folded leaves state.json as it is.
	if err := AppendEvent(dir, Event{At: now.Add(7 * time.Second), Type: "rename", Text: "new title"}); err != nil {
		t.Fatal(err)
	}
	again, _ := LoadState(dir)
	if again.Turn != 3 || len(again.Completed) != 1 {
		t.Fatalf("rename changed the state: %+v", again)
	}
	// clear resets the state.
	if err := AppendEvent(dir, Event{At: now.Add(8 * time.Second), Type: "clear"}); err != nil {
		t.Fatal(err)
	}
	st, _ = LoadState(dir)
	if st.Open || st.Turn != 0 || len(st.Completed) != 0 {
		t.Fatalf("clear state = %+v", st)
	}
}

// TestStateSurvivesCorruptFile checks a damaged state.json does not stop the
// journal: the next folded event rebuilds the state from scratch.
func TestStateSurvivesCorruptFile(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(StatePath(dir), []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadState(dir); err == nil {
		t.Fatal("LoadState accepted a corrupt state file")
	}
	if err := AppendEvent(dir, Event{Type: "turn_start", Turn: 4, Goal: "recover"}); err != nil {
		t.Fatalf("AppendEvent after a corrupt state: %v", err)
	}
	st, err := LoadState(dir)
	if err != nil || st == nil || !st.Open || st.Turn != 4 || st.Goal != "recover" {
		t.Fatalf("rebuilt state = %+v, %v", st, err)
	}
	// SaveState is atomic: no temp file is left behind.
	if _, err := os.Stat(StatePath(dir) + ".tmp"); !os.IsNotExist(err) {
		t.Fatalf("temp state file left behind: %v", err)
	}
	if st.SessionID != filepath.Base(dir) {
		t.Fatalf("SessionID = %q, want the folder name", st.SessionID)
	}
	if raw, _ := os.ReadFile(StatePath(dir)); !strings.Contains(string(raw), `"goal": "recover"`) {
		t.Fatalf("state.json = %s", raw)
	}
}
