package main

import (
	"context"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo"

	"yy/internal/remote"
	"yy/internal/remoteclient"
)

// cancelHost is testHost whose turn runs until the desktop is asked to
// stop it (yy_cancel -> Host.Cancel), then publishes turn_done marked
// canceled, as the desktop's host does.
type cancelHost struct {
	testHost
	stop     chan struct{} // closed by Cancel; Ask waits on it
	stopOnce sync.Once
	canceled chan string // turn ids yy_cancel stopped
}

func newCancelHost() *cancelHost {
	return &cancelHost{stop: make(chan struct{}), canceled: make(chan string, 1)}
}

func (h *cancelHost) Ask(ctx context.Context, req remote.AskRequest, io remote.TurnIO) (remote.AskResult, error) {
	go func() {
		io.Publish(remote.Event{Type: remote.EventUser, Text: req.Prompt})
		io.Publish(remote.Event{Type: remote.EventText, Text: "working"})
		io.Publish(remote.Event{Type: remote.EventStatus, Phase: "running"})
		select {
		case <-h.stop:
			io.Publish(remote.Event{Type: remote.EventTurnDone, Canceled: true})
		case <-ctx.Done():
		case <-time.After(15 * time.Second):
			io.Publish(remote.Event{Type: remote.EventTurnDone})
		}
	}()
	return remote.AskResult{SessionID: "s1"}, nil
}

func (h *cancelHost) Cancel(_ context.Context, turnID string) (bool, error) {
	h.stopOnce.Do(func() { close(h.stop) })
	select {
	case h.canceled <- turnID:
	default:
	}
	return true, nil
}

// TestPairSendThenStopTurn drives the phone against a real remote server:
// the phone starts a turn, the send button turns into the stop button
// (only because the desktop offers yy_cancel), tapping it calls yy_cancel
// for this phone's own turn, and the canceled turn_done restores the send
// button and says 已停止本轮.
func TestPairSendThenStopTurn(t *testing.T) {
	mygo.App.SetPath(mygo.PathUserData, t.TempDir())
	host := newCancelHost()
	srv, err := remote.New(remote.Options{
		Listen:          "127.0.0.1:0",
		Workspace:       t.TempDir(),
		DevicesPath:     filepath.Join(t.TempDir(), "devices.json"),
		ApprovalTimeout: 3 * time.Second,
		Host:            host,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := srv.Start(); err != nil {
		t.Fatal(err)
	}
	defer srv.Stop()
	code, _, _ := srv.PairingInfo()

	a := newApp()
	a.fAddr.Set("http://" + srv.Listening())
	a.fCode.Set(code)
	a.fName.Set("test phone")
	a.doPair()
	waitFor(t, "pairing", func() bool { return a.client() != nil && a.screen.Peek() == "sessions" })
	waitFor(t, "capabilities", func() bool { return a.hasTool("yy_cancel") })

	a.sessionID.Set("s1")
	a.draft.Set("long task")
	a.send()
	waitFor(t, "turn running", func() bool { return a.turnBusy.Peek() && a.turnID.Peek() != "" })
	if !a.canStopTurn() {
		t.Fatalf("own running turn should offer stop: busy=%v turn=%q caps=%v",
			a.turnBusy.Peek(), a.turnID.Peek(), a.caps.Peek())
	}
	turn := a.turnID.Peek()

	a.stopTurn()
	waitFor(t, "turn canceled", func() bool { return !a.turnBusy.Peek() })
	if got := <-host.canceled; got != turn {
		t.Fatalf("yy_cancel stopped turn %q, want %q", got, turn)
	}
	if a.status.Peek() != "已停止本轮" {
		t.Fatalf("status = %q, want 已停止本轮", a.status.Peek())
	}
	if a.turnID.Peek() != "" {
		t.Fatalf("turnID = %q after cancel, want empty", a.turnID.Peek())
	}
	if a.canStopTurn() {
		t.Fatal("stop button should be gone after the turn ended")
	}
}

// TestStopTurnHiddenWithoutCapabilityAndForOtherDevices covers the two
// states where the stop button must not appear: a desktop that does not
// offer yy_cancel, and a turn this phone did not start (turnID empty).
func TestStopTurnHiddenWithoutCapabilityAndForOtherDevices(t *testing.T) {
	a := newApp()
	a.turnBusy.Set(true)
	a.turnID.Set("turn_mine")
	if a.canStopTurn() {
		t.Fatal("no capability: stop must stay hidden")
	}
	a.caps.Set([]string{"yy_cancel"})
	if !a.canStopTurn() {
		t.Fatal("own turn with yy_cancel should offer stop")
	}
	a.turnID.Set("")
	if a.canStopTurn() {
		t.Fatal("another device's turn must not offer stop")
	}
}

// TestProtoChatStopButtonWhileOwnTurnRuns pins the composer dock: while
// this phone's turn runs and the desktop offers yy_cancel the send button
// is replaced by the stop button; when the capability is missing or the
// turn ends the send button returns.
func TestProtoChatStopButtonWhileOwnTurnRuns(t *testing.T) {
	mygo.App.SetPath(mygo.PathUserData, t.TempDir())
	a := newApp()
	a.screen.Set("chat")
	a.sessionTitle.Set("My chat")
	a.modelName.Set("Fast")
	a.caps.Set([]string{"yy_cancel"})
	a.turnBusy.Set(true)
	a.turnID.Set("turn_1")
	tt := newTestWindow(t, a)
	tt.Frame()
	if !tt.HasText("停止") {
		t.Fatalf("running own turn lacks the stop button: %q", tt.Texts())
	}
	if tt.HasText("发送") {
		t.Fatalf("stop button should replace send while running: %q", tt.Texts())
	}

	// An older desktop without yy_cancel keeps the (disabled) send button.
	a.caps.Set(nil)
	tt.Frame()
	if !tt.HasText("发送") || tt.HasText("停止") {
		t.Fatalf("without yy_cancel the send button should stay: %q", tt.Texts())
	}

	// Once the turn is done the send button returns.
	a.caps.Set([]string{"yy_cancel"})
	a.turnBusy.Set(false)
	tt.Frame()
	if !tt.HasText("发送") || tt.HasText("停止") {
		t.Fatalf("after the turn ended the send button should return: %q", tt.Texts())
	}
}

// TestTurnDoneCanceledKeepsLinesAndSaysStopped checks that a canceled
// turn_done clears the running state, keeps what was already streamed, and
// leaves the notice instead of a completion notification.
func TestTurnDoneCanceledKeepsLinesAndSaysStopped(t *testing.T) {
	a := newApp()
	a.sessionID.Set("s1")
	a.handleEvent(remoteclient.Event{Type: remoteclient.EventUser, Text: "long task"})
	a.handleEvent(remoteclient.Event{Type: remoteclient.EventText, Text: "partial answer"})
	a.turnBusy.Set(true)
	a.turnID.Set("turn_1")
	a.status.Set("yy 正在处理…")

	a.handleEvent(remoteclient.Event{Type: remoteclient.EventTurnDone, Canceled: true})
	if a.turnBusy.Peek() {
		t.Fatal("canceled turn_done should clear turnBusy")
	}
	if a.turnID.Peek() != "" {
		t.Fatalf("turnID = %q after canceled turn_done, want empty", a.turnID.Peek())
	}
	if a.status.Peek() != "已停止本轮" {
		t.Fatalf("status = %q, want 已停止本轮", a.status.Peek())
	}
	if n := len(a.lines.Peek()); n != 2 {
		t.Fatalf("lines = %d, want the user line and the partial reply kept", n)
	}
}
