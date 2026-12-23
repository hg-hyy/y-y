package app

import (
	"sync"
	"testing"
	"time"
)

// TestBackgroundTaskStripShowsRunningChat lists a chat whose turn is still
// running after the person switched to another chat: the strip above the
// composer names it, its stop button cancels the run, and the strip goes
// when the turn ends.
func TestBackgroundTaskStripShowsRunningChat(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	gate := make(chan struct{})
	var once sync.Once
	open := func() { once.Do(func() { close(gate) }) }
	defer open()
	fm, baseURL := newFakeModel(t, modelTurn{text: "done", gate: gate})
	yes := true
	a, tt := appInProject(t, dir, baseURL, &yes, nil)
	header := "Background tasks"
	if tt.HasText(header) {
		t.Fatalf("an idle window shows the background strip: %q", tt.Texts())
	}
	sendPrompt(t, tt, "hello from chat a")
	running := a.cur
	deadline := time.Now().Add(10 * time.Second)
	for fm.requests() == 0 && time.Now().Before(deadline) {
		tt.Frame()
		time.Sleep(10 * time.Millisecond)
	}
	if fm.requests() == 0 {
		t.Fatal("the model call never reached the fake model")
	}
	// The chat on show has its own status in the thread, not in the strip.
	tt.Frame()
	if tt.HasText(header) {
		t.Fatalf("the strip showed the chat on show: %q", tt.Texts())
	}
	a.newChat()
	tt.Frame()
	if !tt.HasText(header) {
		t.Fatalf("no background strip for the running chat: %q", tt.Texts())
	}
	// Folded, the strip shows only its title; the rows come up on click.
	if _, ok := tt.Find("Open background chat: hello from chat a"); ok {
		t.Fatalf("the folded strip lists its rows: %q", tt.Texts())
	}
	if err := tt.Click("Expand background tasks"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if _, ok := tt.Find("Open background chat: hello from chat a"); !ok {
		t.Fatalf("the strip does not name the running chat: %q", tt.Texts())
	}
	if _, ok := tt.Find("Stop background chat: hello from chat a"); !ok {
		t.Fatalf("the strip has no stop button: %q", tt.Texts())
	}
	// The strip's stop button cancels the background run.
	if err := tt.Click("Stop background chat: hello from chat a"); err != nil {
		t.Fatal(err)
	}
	deadline = time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		if a.running == 0 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	tt.Frame()
	if running.isRunning() {
		t.Fatal("the background chat still runs after its stop button was clicked")
	}
	if tt.HasText(header) {
		t.Fatalf("the strip stayed after the run ended: %q", tt.Texts())
	}
}

// TestBackgroundTaskStripOpensChat clicks the row of a chat running in the
// background: the window goes back to it.
func TestBackgroundTaskStripOpensChat(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	gate := make(chan struct{})
	var once sync.Once
	open := func() { once.Do(func() { close(gate) }) }
	defer open()
	fm, baseURL := newFakeModel(t, modelTurn{text: "done", gate: gate})
	yes := true
	a, tt := appInProject(t, dir, baseURL, &yes, nil)
	sendPrompt(t, tt, "hello from chat a")
	running := a.cur
	deadline := time.Now().Add(10 * time.Second)
	for fm.requests() == 0 && time.Now().Before(deadline) {
		tt.Frame()
		time.Sleep(10 * time.Millisecond)
	}
	if fm.requests() == 0 {
		t.Fatal("the model call never reached the fake model")
	}
	a.newChat()
	tt.Frame()
	other := a.cur
	if other == running {
		t.Fatal("the new chat did not open")
	}
	if err := tt.Click("Expand background tasks"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("Open background chat: hello from chat a"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.cur != running {
		t.Fatalf("clicking the strip did not open the running chat: on show %q", a.cur.title.Peek())
	}
	// Back on show, its status is in the thread again and the strip is gone.
	if tt.HasText("Background tasks") {
		t.Fatalf("the strip stayed on the chat's own page: %q", tt.Texts())
	}
	open()
	waitTurnDone(t, tt, a, 2)
}
