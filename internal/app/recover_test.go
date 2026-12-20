package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"yy/internal/resilience"
	"yy/internal/session"
)

// TestTurnJournalRecordsToolSteps checks a real turn journals its start and
// every completed tool call, and the state index lists the completed call id
// and closes when the turn ends.
func TestTurnJournalRecordsToolSteps(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	fm, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call-1", name: "write_file", args: `{"path":"note.txt","content":"hello"}`}},
		modelTurn{text: "wrote it"},
	)
	yes := true
	a, tt := appInProject(t, dir, baseURL, &yes, nil)
	sendPrompt(t, tt, "write note.txt")
	waitTurnDone(t, tt, a, 2)
	if got := fm.requests(); got != 2 {
		t.Fatalf("model requests = %d, want 2", got)
	}
	sdir := a.cur.store.Dir()
	evs, err := session.Events(sdir)
	if err != nil {
		t.Fatal(err)
	}
	var start, tool, end bool
	for _, ev := range evs {
		switch ev.Type {
		case "turn_start":
			if ev.Turn == 1 && strings.Contains(ev.Goal, "write note.txt") {
				start = true
			}
		case "tool":
			if ev.CallID == "call-1" && ev.Tool == "write_file" && !ev.Failed && ev.Turn == 1 && ev.Digest != "" {
				tool = true
			}
		case "turn_end":
			if ev.Turn == 1 {
				end = true
			}
		}
	}
	if !start || !tool || !end {
		t.Fatalf("journal turn_start=%v tool=%v turn_end=%v; events = %+v", start, tool, end, evs)
	}
	st, err := session.LoadState(sdir)
	if err != nil || st == nil {
		t.Fatalf("LoadState = %+v, %v", st, err)
	}
	if st.Open || len(st.Completed) != 1 || st.Completed[0].CallID != "call-1" || !st.Completed[0].OK {
		t.Fatalf("state after the turn = %+v, want closed with call-1 completed", st)
	}
}

// TestRecoveryNoteNamesCompletedCalls checks a turn that starts after an
// interrupted one gets a harness note naming the calls the journal recorded,
// the calls only the side-effect ledger recorded, and the calls whose
// outcome is unknown; the next turn after it completes carries no new note.
func TestRecoveryNoteNamesCompletedCalls(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	fm, baseURL := newFakeModel(t,
		modelTurn{text: "first"},
		modelTurn{text: "second"},
		modelTurn{text: "third"},
	)
	yes := true
	a, tt := appInProject(t, dir, baseURL, &yes, nil)
	sendPrompt(t, tt, "start")
	waitTurnDone(t, tt, a, 2)
	sdir := a.cur.store.Dir()
	// An interrupted turn: turn_start and two tool events, no turn_end.
	if err := session.AppendEvent(sdir, session.Event{Type: "turn_start", Turn: 9, Goal: "finish the migration"}); err != nil {
		t.Fatal(err)
	}
	if err := session.AppendEvent(sdir, session.Event{Type: "tool", Turn: 9, CallID: "c7", Tool: "write_file", Digest: "d7"}); err != nil {
		t.Fatal(err)
	}
	if err := session.AppendEvent(sdir, session.Event{Type: "tool", Turn: 9, CallID: "c8", Tool: "bash", Failed: true}); err != nil {
		t.Fatal(err)
	}
	// The ledger adds a call whose outcome was written after the last
	// journal line, an intent-only call (outcome unknown), and an old
	// outcome from an earlier turn that must not be listed.
	led, err := resilience.OpenLedger(filepath.Join(sdir, "sideeffects.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	old := now.Add(-time.Hour)
	if _, err := led.Begin("old-1", "write_file", resilience.Digest(`{"path":"old.txt"}`), old); err != nil {
		t.Fatal(err)
	}
	if err := led.Complete("old-1", "Wrote old.txt", false, old); err != nil {
		t.Fatal(err)
	}
	if _, err := led.Begin("c9", "write_file", resilience.Digest(`{"path":"a.txt"}`), now); err != nil {
		t.Fatal(err)
	}
	if err := led.Complete("c9", "Wrote a.txt", false, now); err != nil {
		t.Fatal(err)
	}
	if _, err := led.Begin("c10", "bash", resilience.Digest(`{"command":"deploy"}`), now); err != nil {
		t.Fatal(err)
	}
	if err := led.Close(); err != nil {
		t.Fatal(err)
	}
	sendPrompt(t, tt, "continue")
	waitTurnDone(t, tt, a, 4)
	req := strings.Join(userTextsOf(fm.bodyAt(1)), "\n")
	for _, want := range []string{
		"[harness] the previous turn (turn 9) was interrupted before it finished",
		"finish the migration",
		"write_file c7 (ok)",
		"bash c8 (failed)",
		"write_file c9 (ok)",
		"bash c10",
		"outcome is unknown",
		"Continue the work from where it stopped.",
	} {
		if !strings.Contains(req, want) {
			t.Fatalf("recovery request missing %q:/n%s", want, req)
		}
	}
	if strings.Contains(req, "old-1") {
		t.Fatalf("recovery note listed an outcome from an earlier turn:/n%s", req)
	}
	st, err := session.LoadState(sdir)
	if err != nil || st == nil || st.Open {
		t.Fatalf("state after the recovered turn = %+v, %v; want closed", st, err)
	}
	if got := a.recoverNote(nil, a.cur.store); got != "" {
		t.Fatalf("recoverNote after a finished turn = %q, want empty", got)
	}
	// The next turn carries no second recovery note (the first one stays in
	// the history).
	sendPrompt(t, tt, "one more")
	waitTurnDone(t, tt, a, 6)
	next := strings.Join(userTextsOf(fm.bodyAt(2)), "\n")
	if n := strings.Count(next, "was interrupted before it finished"); n != 1 {
		t.Fatalf("next turn has %d recovery notes, want 1 (the one already in history):\n%s", n, next)
	}
}

// TestSavePrunedOutputWritesUnderOutputs checks a pruned tool result is saved
// whole as outputs/pruned-<callID>.txt beside the chat's transcript.
func TestSavePrunedOutputWritesUnderOutputs(t *testing.T) {
	dir := t.TempDir()
	content := "line one\n" + strings.Repeat("middle\n", 500) + "line last\n"
	path := savePrunedOutput(dir, "call/1:x", content)
	want := filepath.Join(dir, "outputs", "pruned-call-1-x.txt")
	if path != want {
		t.Fatalf("path = %q, want %q", path, want)
	}
	data, err := os.ReadFile(want)
	if err != nil || string(data) != content {
		t.Fatalf("saved pruned output = %d bytes, %v; want the complete text", len(data), err)
	}
	if got := savePrunedOutput(dir, "", content); got != "" {
		t.Fatalf("savePrunedOutput with no call id = %q, want empty", got)
	}
}
