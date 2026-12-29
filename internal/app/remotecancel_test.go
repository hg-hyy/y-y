package app

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"yy/internal/remote"
)

// TestRemoteCancelQueuedTurn checks yy_cancel on a prompt waiting in the
// chat's remote slot: it leaves the queue and ends at once with a canceled
// turn_done, without an error and without ever starting.
func TestRemoteCancelQueuedTurn(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "m", Theme: "dark"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()
	host := &appRemoteHost{a: a}
	c := a.newConversationIn(0)
	c.busy = true

	io := newFakeTurnIO()
	io.turnID = "turn_q1"
	var res remote.AskResult
	err := pumpCall(t, tt, func() error {
		var err error
		res, err = host.Ask(context.Background(), remote.AskRequest{Prompt: "queued", SessionID: c.sid, TurnID: "turn_q1"}, io)
		return err
	})
	if err != nil || !res.Queued {
		t.Fatalf("queued Ask = %+v, %v; want Queued", res, err)
	}
	var stopped bool
	err = pumpCall(t, tt, func() error {
		var err error
		stopped, err = host.Cancel(context.Background(), "turn_q1")
		return err
	})
	if err != nil || !stopped {
		t.Fatalf("Cancel queued = %v, %v; want true, nil", stopped, err)
	}
	if !io.turnDoneCanceled() {
		t.Fatalf("queued turn did not end with canceled turn_done: %+v", io.events)
	}
	if io.has(remote.EventError) {
		t.Fatalf("canceled queued turn published an error: %+v", io.events)
	}
	if a.remoteQueued[c.id] != nil {
		t.Fatal("queued prompt still waiting after cancel")
	}
	// Stopping it again is a quiet false.
	err = pumpCall(t, tt, func() error {
		var err error
		stopped, err = host.Cancel(context.Background(), "turn_q1")
		return err
	})
	if err != nil || stopped {
		t.Fatalf("second Cancel queued = %v, %v; want false, nil", stopped, err)
	}
	// An unknown turn reports false without an error.
	err = pumpCall(t, tt, func() error {
		var err error
		stopped, err = host.Cancel(context.Background(), "turn_none")
		return err
	})
	if err != nil || stopped {
		t.Fatalf("Cancel unknown = %v, %v; want false, nil", stopped, err)
	}
}

// TestRemoteCancelRunningTurn checks yy_cancel on a running remote turn:
// the turn stops through the chat's own cancel, ends with a canceled
// turn_done and no error event, and the chat's remote slot is released.
func TestRemoteCancelRunningTurn(t *testing.T) {
	isolateProfile(t)
	release := make(chan struct{})
	var once sync.Once
	unblock := func() { once.Do(func() { close(release) }) }
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		fl, _ := w.(http.Flusher)
		fmt.Fprintf(w, `data: {"id":"1","object":"chat.completion.chunk","created":0,"model":"m","choices":[{"index":0,"delta":{"content":"hi"},"finish_reason":null}]}`+"\n\n")
		if fl != nil {
			fl.Flush()
		}
		select {
		case <-r.Context().Done():
		case <-release:
		}
	}))
	defer srv.Close()
	defer unblock()

	a := newTestApp(t, config{BaseURL: srv.URL + "/v1", APIKey: "test", Model: "m", Theme: "dark"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()
	host := &appRemoteHost{a: a}
	io := newFakeTurnIO()
	io.turnID = "turn_r1"
	var res remote.AskResult
	err := pumpCall(t, tt, func() error {
		var err error
		res, err = host.Ask(context.Background(), remote.AskRequest{Prompt: "slow", TurnID: "turn_r1"}, io)
		return err
	})
	if err != nil || res.SessionID == "" {
		t.Fatalf("Ask = %+v, %v", res, err)
	}
	var conv *conversation
	for _, cv := range a.convs.Peek() {
		if cv != nil && cv.sid == res.SessionID {
			conv = cv
			break
		}
	}
	if conv == nil {
		t.Fatal("the remote chat was not opened")
	}
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) && !io.has(remote.EventText) {
		tt.Frame()
		time.Sleep(10 * time.Millisecond)
	}
	if !io.has(remote.EventText) {
		t.Fatalf("running turn did not start streaming: %+v", io.events)
	}
	var stopped bool
	err = pumpCall(t, tt, func() error {
		var err error
		stopped, err = host.Cancel(context.Background(), "turn_r1")
		return err
	})
	if err != nil || !stopped {
		t.Fatalf("Cancel running = %v, %v; want true, nil", stopped, err)
	}
	deadline = time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) && !io.turnDoneCanceled() {
		tt.Frame()
		time.Sleep(10 * time.Millisecond)
	}
	if !io.turnDoneCanceled() {
		t.Fatalf("running turn did not end with canceled turn_done: %+v", io.events)
	}
	if io.has(remote.EventError) {
		t.Fatalf("canceled turn published an error: %+v", io.events)
	}
	deadline = time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		if _, busyTurn := a.remoteTurns[conv.id]; !busyTurn && !conv.busy {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if _, busyTurn := a.remoteTurns[conv.id]; busyTurn || conv.busy {
		t.Fatalf("chat still busy after cancel: remoteTurns=%v busy=%v", a.remoteTurns, conv.busy)
	}
	// The stopped turn cannot be stopped twice.
	err = pumpCall(t, tt, func() error {
		var err error
		stopped, err = host.Cancel(context.Background(), "turn_r1")
		return err
	})
	if err != nil || stopped {
		t.Fatalf("second Cancel running = %v, %v; want false, nil", stopped, err)
	}
}
