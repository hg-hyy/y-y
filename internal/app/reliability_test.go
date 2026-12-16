package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// TestBackgroundTurnStopsTicker checks a run that finishes while another
// chat is on show still ends its count and stops the 250ms ticker: the
// cleanup must not sit behind the "another chat is open" early return.
func TestBackgroundTurnStopsTicker(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	_, baseURL := newFakeModel(t, modelTurn{text: "background reply", delay: 300 * time.Millisecond})
	yes := true
	a, tt := appInProject(t, dir, baseURL, &yes, nil)
	sendPrompt(t, tt, "hello from chat a")
	// Switch away while chat A's run is still in flight.
	a.newChat()
	tt.Frame()
	if a.running != 1 {
		t.Fatalf("running = %d after starting a run in another chat, want 1", a.running)
	}
	deadline := time.Now().Add(10 * time.Second)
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
