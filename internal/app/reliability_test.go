package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// TestBackgroundTurnStopsTicker checks a run that finishes while another
// chat is on show still ends its count and stops the 250ms ticker: the
// cleanup must not sit behind the "another chat is open" early return. The
// model call is held behind a gate, so the test acts while it is in flight
// and no wall-clock delay can make the check flaky.
func TestBackgroundTurnStopsTicker(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	gate := make(chan struct{})
	fm, baseURL := newFakeModel(t, modelTurn{text: "background reply", gate: gate})
	yes := true
	a, tt := appInProject(t, dir, baseURL, &yes, nil)
	sendPrompt(t, tt, "hello from chat a")
	background := a.cur
	// Switch away while chat A's run is held at the model call.
	a.newChat()
	tt.Frame()
	if a.running != 1 {
		t.Fatalf("running = %d after starting a run in another chat, want 1", a.running)
	}
	if !a.ticking {
		t.Fatal("the ticker stopped while the background chat is still answering")
	}
	deadline := time.Now().Add(10 * time.Second)
	for fm.requests() == 0 && time.Now().Before(deadline) {
		tt.Frame()
		time.Sleep(10 * time.Millisecond)
	}
	if fm.requests() == 0 {
		t.Fatal("the model call never reached the fake model")
	}
	close(gate)
	deadline = time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		if a.running == 0 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if a.running != 0 {
		t.Fatalf("running = %d after the background turn finished, want 0", a.running)
	}
	if a.ticking {
		t.Fatal("the ticker is still running after the background turn finished")
	}
	if background.busy || a.cancels[background.id] != nil {
		t.Fatalf("the background chat kept busy=%v cancelSet=%v after its turn ended", background.busy, a.cancels[background.id] != nil)
	}
	turns := background.turns
	if len(turns) != 2 || !turns[1].done.Peek() {
		t.Fatalf("the background reply did not finish: %d turns", len(turns))
	}
}

// TestPostQueuesBeforeWindowReady checks updates posted before the window
// context exists are kept in order up to the backlog bound and flushed when
// the window is ready, rather than silently dropped.
func TestPostQueuesBeforeWindowReady(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "m", Theme: "dark"})
	ran := make([]int, 0, maxPostBacklog)
	for i := 0; i < maxPostBacklog+10; i++ {
		i := i
		a.post(func() { ran = append(ran, i) })
	}
	if len(ran) != 0 {
		t.Fatalf("%d updates ran before the window existed", len(ran))
	}
	tt := ui.NewTester(a.view, 900, 600)
	defer tt.Close()
	if len(ran) != maxPostBacklog {
		t.Fatalf("flushed %d updates, want the bounded backlog of %d", len(ran), maxPostBacklog)
	}
	if ran[0] != 10 || ran[len(ran)-1] != maxPostBacklog+9 {
		t.Fatalf("flushed updates = %v..%v, want the newest %d in order", ran[0], ran[len(ran)-1], maxPostBacklog)
	}
	if a.postDropped != 10 {
		t.Errorf("postDropped = %d, want 10", a.postDropped)
	}
	// Once the window is ready an update runs at once on its next post.
	done := make(chan struct{})
	a.post(func() { close(done) })
	tt.Frame()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("a post after the window was ready did not run")
	}
}
