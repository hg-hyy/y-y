package app

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestWallClockStopsTurn runs the real agent with a one-second wall-clock
// limit: the slow model call is cancelled at the deadline, the turn is kept
// with a note naming what was done (the tool call) and what was left, the
// error says the limit was reached, and the journal records timed_out.
func TestWallClockStopsTurn(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, "note.txt"), "hello\n")
	fm, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "c1", name: "read_file", args: `{"path":"note.txt"}`}},
		modelTurn{text: "late answer", delay: 5 * time.Second},
	)
	yes := true
	a, tt := appInProject(t, dir, baseURL, &yes, func(cfg *config) {
		cfg.Tools.MaxTurnSeconds = 1
	})
	began := time.Now()
	sendPrompt(t, tt, "read note.txt")
	waitTurnDone(t, tt, a, 2)
	if elapsed := time.Since(began); elapsed > 4*time.Second {
		t.Fatalf("turn took %s, want it stopped at the 1s limit", elapsed)
	}
	if got := fm.requests(); got != 2 {
		t.Fatalf("model requests = %d, want 2 (the first answer, then the cancelled slow call)", got)
	}
	turns := a.turns.Peek()
	if len(turns) == 0 {
		t.Fatal("no turn recorded")
	}
	if errText := turns[len(turns)-1].err.Peek(); !strings.Contains(errText, "time limit reached") {
		t.Fatalf("turn error = %q, want the time limit message", errText)
	}
	if got := lastTurnEnd(t, a.cur.store.Dir()); got != string(outcomeTimedOut) {
		t.Fatalf("turn_end = %q, want %q", got, outcomeTimedOut)
	}
	joined := strings.Join(savedTexts(t, a.cur.store.Path()), "\n")
	for _, want := range []string{
		"hit its 1s wall-clock limit",
		"Done: 1 tool call(s), last: read_file",
		"Not done:",
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("transcript missing %q:/n%s", want, joined)
		}
	}
	if got := (config{}).Tools.maxTurn(); got != 0 {
		t.Fatalf("default wall-clock budget = %s, want none", got)
	}
	if got := (toolConfig{MaxTurnSeconds: 90}).maxTurn(); got != 90*time.Second {
		t.Fatalf("configured wall-clock budget = %s, want 90s", got)
	}
}
