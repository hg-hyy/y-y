package app

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"yy/internal/transcript"
)

// TestConvMeterCachesMetaWithoutStore checks that a chat without an open
// store reads its meta.json once and then keeps it: the sidebar meter asks
// for it on every render and on every clock tick, and reading and verifying
// the file each time froze the window for seconds as a turn started.
func TestConvMeterCachesMetaWithoutStore(t *testing.T) {
	isolateProfile(t)
	_, baseURL := newFakeModel(t, modelTurn{text: "hi", usage: &modelUsage{prompt: 1200, completion: 80}})
	cfg := config{BaseURL: baseURL, APIKey: "test", Model: "gpt-4.1-mini", Theme: "dark", Approval: "auto"}
	a := newTestApp(t, cfg)
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()

	sendPrompt(t, tt, "hello")
	waitTurnDone(t, tt, a, 2)
	tt.Frame()
	meter := a.convMeter(a.cur)
	if meter == "" {
		t.Fatal("meter is empty after the turn")
	}
	// A chat without a store reads meta.json on the first ask.
	lazy := &conversation{id: 99, sid: a.cur.sid, title: ui.NewSignal("hello"), began: time.Now()}
	if lazy.store != nil {
		t.Fatal("the fresh conversation should not have a store")
	}
	if got := a.convMeter(lazy); got != meter {
		t.Fatalf("meter from disk = %q, want %q", got, meter)
	}
	// Every later ask is served from the copy kept on the chat, so the
	// meter stays the same even after the file is gone.
	dir, err := transcript.SessionDir(a.cur.sid)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(dir, "meta.json")); err != nil {
		t.Fatal(err)
	}
	if got := a.convMeter(lazy); got != meter {
		t.Fatalf("meter after meta.json was removed = %q, want the cached %q", got, meter)
	}
}

// TestGetWindowDoesNotWaitForPrepare checks that reading the model's window
// never waits on the model's lock: the sidebar meter asks for it on every
// render and tick while a run starting holds the lock for the whole of
// prepare, which asks each MCP server for its tools over the network.
func TestGetWindowDoesNotWaitForPrepare(t *testing.T) {
	var m model
	m.window.Store(300000)
	m.mu.Lock()
	defer m.mu.Unlock()
	done := make(chan int, 1)
	go func() { done <- m.getWindow() }()
	select {
	case got := <-done:
		if got != 300000 {
			t.Fatalf("getWindow = %d, want 300000", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("getWindow blocked while the model's lock was held")
	}
}
