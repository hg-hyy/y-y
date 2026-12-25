package app

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"yy/internal/runtime"
)

// TestFailedTurnKeepsProgress checks that a model failure part way through a
// turn keeps the prompt, the completed tool calls and a harness note in the
// transcript, so the next message continues from them instead of starting
// over and paying for the same work again.
func TestFailedTurnKeepsProgress(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	args, _ := json.Marshal(map[string]string{"command": "echo kept-progress"})
	fm, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "c1", name: "bash", args: string(args)}},
		modelTurn{status: 400, errBody: `{"error":{"message":"boom"}}`},
		modelTurn{text: "continued"},
	)
	yes := true
	a, tt := appInProject(t, dir, baseURL, &yes, nil)
	sendPrompt(t, tt, "do the work")
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		if turns := a.turns.Peek(); len(turns) >= 2 && turns[1].done.Peek() {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if turns := a.turns.Peek(); len(turns) < 2 || !turns[1].done.Peek() {
		t.Fatalf("the failed turn did not finish: %d turns", len(turns))
	}
	kept, _ := json.Marshal(a.cur.store.ItemsCopy())
	if !strings.Contains(string(kept), "kept-progress") {
		t.Fatalf("the failed turn's tool result was discarded: %s", kept)
	}
	if !strings.Contains(string(kept), runtime.FailedTurnNote) {
		t.Fatalf("the failed turn carries no harness note: %s", kept)
	}
	// The next message is sent with the kept work in its context.
	sendPrompt(t, tt, "go on")
	waitTurnDone(t, tt, a, 4)
	next, _ := json.Marshal(fm.bodyAt(2))
	if !strings.Contains(string(next), "kept-progress") || !strings.Contains(string(next), "model request failed before this turn finished") {
		t.Fatalf("the next request lacks the kept turn: %s", next)
	}
}
