package app

import (
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"yy/internal/session"
)

// TestRecoveryNoteQuotesCheckpoint checks the recovery note quotes the
// interrupted turn's original prompt and partial answer from the checkpoint,
// and that a finished turn removes the checkpoint.
func TestRecoveryNoteQuotesCheckpoint(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	_, baseURL := newFakeModel(t, modelTurn{text: "ok"})
	yes := true
	a, tt := appInProject(t, dir, baseURL, &yes, nil)
	sendPrompt(t, tt, "hello")
	waitTurnDone(t, tt, a, 2)
	sdir := a.cur.store.Dir()
	if _, err := os.Stat(session.CheckpointPath(sdir)); !os.IsNotExist(err) {
		t.Fatalf("finished turn left a checkpoint behind: %v", err)
	}
	if err := session.AppendEvent(sdir, session.Event{Type: "turn_start", Turn: 5, Goal: "fix the parser"}); err != nil {
		t.Fatal(err)
	}
	if err := session.AppendEvent(sdir, session.Event{Type: "tool", Turn: 5, CallID: "c1", Tool: "write_file", Digest: "d1"}); err != nil {
		t.Fatal(err)
	}
	if err := session.SaveCheckpoint(sdir, &session.Checkpoint{
		Turn: 5, Prompt: "fix the parser and add a test", Text: "I changed the parser, next I will add the test", ToolCalls: 1, UpdatedAt: time.Now(),
	}); err != nil {
		t.Fatal(err)
	}
	note := a.recoverNote(nil, a.cur.store)
	for _, want := range []string{
		"fix the parser",
		"fix the parser and add a test",
		"I changed the parser, next I will add the test",
		"write_file c1 (ok)",
	} {
		if !strings.Contains(note, want) {
			t.Fatalf("recovery note missing %q:\n%s", want, note)
		}
	}
	// A long partial answer is clipped, not copied whole into the note.
	long := strings.Repeat("x", 5000)
	if err := session.SaveCheckpoint(sdir, &session.Checkpoint{Turn: 5, Prompt: "p", Text: long}); err != nil {
		t.Fatal(err)
	}
	if got := a.recoverNote(nil, a.cur.store); len([]rune(got)) > 5000 {
		t.Fatalf("recovery note with a long checkpoint is %d runes, want it clipped", len([]rune(got)))
	}
}

// TestCheckpointWrittenWhileTurnRuns checks a turn in flight leaves
// turn-checkpoint.json holding the prompt being answered, so a process killed
// mid-turn can still tell the next start what was asked, and that the file is
// removed once the turn finishes.
func TestCheckpointWrittenWhileTurnRuns(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	gate := make(chan struct{})
	_, baseURL := newFakeModel(t, modelTurn{text: "late reply", gate: gate})
	var once sync.Once
	open := func() { once.Do(func() { close(gate) }) }
	defer open()
	yes := true
	a, tt := appInProject(t, dir, baseURL, &yes, nil)
	sendPrompt(t, tt, "finish the migration")
	sdir := a.cur.store.Dir()
	var cp *session.Checkpoint
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		if got, err := session.LoadCheckpoint(sdir); err == nil && got != nil {
			cp = got
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if cp == nil {
		t.Fatal("no checkpoint written while the turn is in flight")
	}
	if !strings.Contains(cp.Prompt, "finish the migration") {
		t.Errorf("checkpoint prompt = %q, want the prompt being answered", cp.Prompt)
	}
	open()
	waitTurnDone(t, tt, a, 2)
	if _, err := os.Stat(session.CheckpointPath(sdir)); !os.IsNotExist(err) {
		t.Fatalf("finished turn left a checkpoint behind: %v", err)
	}
}

// TestInterruptedTurnOffersContinueOnReopen checks a chat whose last turn is
// still open in state.json shows an interrupted notice with the Continue
// outcome when its turns are rebuilt, and that the notice goes away once a
// turn closes the state.
func TestInterruptedTurnOffersContinueOnReopen(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	_, baseURL := newFakeModel(t, modelTurn{text: "ok"})
	yes := true
	a, tt := appInProject(t, dir, baseURL, &yes, nil)
	sendPrompt(t, tt, "hello")
	waitTurnDone(t, tt, a, 2)
	c := a.cur
	if c == nil || c.store == nil {
		t.Fatal("no chat store after the turn")
	}
	sdir := c.store.Dir()
	if err := session.AppendEvent(sdir, session.Event{Type: "turn_start", Turn: 3, Goal: "finish the migration"}); err != nil {
		t.Fatal(err)
	}
	if err := session.AppendEvent(sdir, session.Event{Type: "tool", Turn: 3, CallID: "c1", Tool: "write_file"}); err != nil {
		t.Fatal(err)
	}
	turns := a.turnsFromStore(c, c.store)
	if len(turns) == 0 {
		t.Fatal("no turns rebuilt")
	}
	last := turns[len(turns)-1]
	if last.note == nil || !strings.Contains(last.note.Peek(), "interrupted") {
		t.Fatalf("last rebuilt turn note = %v, want an interrupted notice", last.note)
	}
	if last.outcome == nil || last.outcome.Peek() != string(outcomeInterrupted) {
		t.Fatalf("last rebuilt turn outcome = %v, want %q", last.outcome, outcomeInterrupted)
	}
	if got := continueTextFor(last); got != "Please continue the task from where you stopped." {
		t.Fatalf("continue text = %q", got)
	}
	// Closing the turn removes the notice from the rebuilt chat.
	if err := session.AppendEvent(sdir, session.Event{Type: "turn_end", Turn: 3}); err != nil {
		t.Fatal(err)
	}
	turns = a.turnsFromStore(c, c.store)
	for _, trn := range turns {
		if trn.outcome != nil && trn.outcome.Peek() == string(outcomeInterrupted) {
			t.Fatalf("closed turn still offers Continue: %+v", trn)
		}
	}
}
