package app

import (
	"sync"
	"testing"
	"time"
)

// TestStopTargetsOwnConversation checks stop cancels the run of the chat on
// show and no other: with two chats answering at once, stopping the one on
// show ends its turn while the background chat keeps running and finishes
// with its own answer.
func TestStopTargetsOwnConversation(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	dir2 := t.TempDir()
	yes := true
	gateA := make(chan struct{})
	gateB := make(chan struct{})
	var onceA, onceB sync.Once
	closeA := func() { onceA.Do(func() { close(gateA) }) }
	closeB := func() { onceB.Do(func() { close(gateB) }) }
	fm, baseURL := newFakeModel(t,
		modelTurn{text: "first answer", gate: gateA},
		modelTurn{text: "second answer", gate: gateB},
	)
	// The fake model's handlers wait on the gates: release them before the
	// test server closes, even when an assertion ends the test early.
	t.Cleanup(closeA)
	t.Cleanup(closeB)
	a, tt := appInProject(t, dir, baseURL, &yes, func(c *config) {
		c.Projects = append(c.Projects, projectConfig{Name: "other", Path: dir2, Trusted: &yes})
	})
	// Chat A starts a run that stays in flight in the background.
	sendPrompt(t, tt, "first")
	waitModelRequests(t, tt, fm, 1)
	first := a.cur
	// Chat B, on show, starts a run of its own in another project: a chat in
	// the same folder is refused while chat A's turn holds its workspace
	// lock, and this test needs two runs in flight at once.
	a.projID.Set(2)
	a.newChat()
	tt.Frame()
	sendPrompt(t, tt, "second")
	waitModelRequests(t, tt, fm, 2)
	second := a.cur
	if second == first {
		t.Fatal("chat B is the same chat as chat A")
	}
	if a.running != 2 {
		t.Fatalf("running = %d with two chats answering, want 2", a.running)
	}

	a.stop()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		if !second.busy && a.cancels[second.id] == nil {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	tt.Frame()
	if second.busy || a.cancels[second.id] != nil {
		t.Fatalf("the chat on show did not stop: busy=%v cancelSet=%v", second.busy, a.cancels[second.id] != nil)
	}
	turns := a.turns.Peek()
	last := turns[len(turns)-1]
	if !last.done.Peek() || last.err.Peek() != "" {
		t.Fatalf("the stopped turn: done=%v err=%q, want done and no error", last.done.Peek(), last.err.Peek())
	}
	if !first.busy || a.cancels[first.id] == nil {
		t.Fatalf("stop reached the background chat: busy=%v cancelSet=%v", first.busy, a.cancels[first.id] != nil)
	}
	if a.running != 1 {
		t.Fatalf("running = %d after stopping one of two runs, want 1", a.running)
	}

	// The background chat finishes on its own with its answer.
	closeA()
	deadline = time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		if a.running == 0 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	tt.Frame()
	if a.running != 0 || first.busy {
		t.Fatalf("after the background turn: running=%d busy=%v, want 0 and false", a.running, first.busy)
	}
	if got := first.turns[len(first.turns)-1].text.Peek(); got != "first answer" {
		t.Fatalf("background answer = %q, want %q", got, "first answer")
	}
	closeB()
}
