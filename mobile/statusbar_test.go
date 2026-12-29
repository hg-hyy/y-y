package main

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo"

	"yy/internal/remote"
	"yy/internal/remoteclient"
)

// TestStatusBarShowsTaskStateAboveComposer checks the status line above the
// composer is always present: idle, running (with a breathing dot), queued,
// waiting for an approval or an answer, and idle again; it sits above the
// send button of the composer.
func TestStatusBarShowsTaskStateAboveComposer(t *testing.T) {
	a := newApp()
	tt := newTestWindow(t, a)
	a.screen.Set("chat")
	a.sessionTitle.Set("My chat")
	tt.Frame()
	if !tt.HasText("空闲") {
		t.Fatalf("idle chat lacks 空闲 above the composer: %q", tt.Texts())
	}
	if tt.Animating() {
		t.Fatal("idle chat still animates")
	}
	sr, ok := tt.Find("空闲")
	br, okBtn := tt.Find("发送")
	if !ok || !okBtn {
		t.Fatalf("missing status or send: status=%v send=%v", ok, okBtn)
	}
	if sr.Y+sr.H > br.Y+1 {
		t.Fatalf("status line at %+v is not above the send button at %+v", sr, br)
	}

	a.turnBusy.Set(true)
	a.status.Set("yy 正在思考…")
	tt.Frame()
	if !tt.HasText("运行中 · yy 正在思考…") {
		t.Fatalf("running chat lacks the running status: %q", tt.Texts())
	}
	if !tt.Animating() {
		t.Fatal("running chat shows no breathing dot")
	}

	// A queued turn already says 排队中; it is not prefixed twice.
	a.status.Set("排队中：等当前任务结束后开始…")
	tt.Frame()
	if !tt.HasText("排队中：等当前任务结束后开始…") || tt.HasText("运行中 · 排队中") {
		t.Fatalf("queued status = %q", tt.Texts())
	}

	// Waiting for the person wins over running.
	a.ap.Set(&approvalView{ID: "ap1", Tool: "yy_bash", Summary: "echo hi"})
	tt.Frame()
	if !tt.HasText("等待你批准 · yy_bash") {
		t.Fatalf("approval pending lacks the waiting status: %q", tt.Texts())
	}
	a.ap.Set(nil)
	a.ask.Set(&askView{ID: "q1", Question: "Which?"})
	tt.Frame()
	if !tt.HasText("等待你回答问题") {
		t.Fatalf("question pending lacks the waiting status: %q", tt.Texts())
	}

	a.ask.Set(nil)
	a.turnBusy.Set(false)
	a.status.Set("")
	tt.Frame()
	if !tt.HasText("空闲") {
		t.Fatalf("finished chat did not return to 空闲: %q", tt.Texts())
	}
	if tt.Animating() {
		t.Fatal("finished chat still animates")
	}
}

// TestPassiveTurnEventsMarkRunning checks events of a turn the phone did
// not start put the chat in the running state and back to idle on
// turn_done, so a chat followed from the desktop shows its status too.
func TestPassiveTurnEventsMarkRunning(t *testing.T) {
	a := newApp()
	a.sessionID.Set("s1")
	if a.turnBusy.Peek() {
		t.Fatal("new app starts busy")
	}
	a.handleEvent(remoteclient.Event{Type: remoteclient.EventStatus, Phase: "running", Text: "yy 正在处理…"})
	if !a.turnBusy.Peek() {
		t.Fatal("a status event did not mark the turn running")
	}
	if st := a.currentTaskState(); !st.active || st.text != "运行中 · yy 正在处理…" {
		t.Fatalf("running state = %+v", st)
	}
	a.handleEvent(remoteclient.Event{Type: remoteclient.EventTurnDone})
	if a.turnBusy.Peek() {
		t.Fatal("turn_done left the chat running")
	}
	if st := a.currentTaskState(); st.text != "空闲" {
		t.Fatalf("idle state = %+v", st)
	}

	// A turn started on another device may replay its text before its
	// status; that marks running too, and an error clears it.
	a.handleEvent(remoteclient.Event{Type: remoteclient.EventUser, Text: "from desktop"})
	if !a.turnBusy.Peek() {
		t.Fatal("an event of another device's turn did not mark running")
	}
	a.handleEvent(remoteclient.Event{Type: remoteclient.EventError, Err: "boom"})
	if a.turnBusy.Peek() {
		t.Fatal("a turn error left the chat running")
	}
	a.closeErr()
}

// blockingHost is a remote.Host whose single turn announces it is running
// and then waits to be released.
type blockingHost struct {
	testHost
	started chan struct{}
	release chan struct{}
}

func (h *blockingHost) Ask(ctx context.Context, req remote.AskRequest, io remote.TurnIO) (remote.AskResult, error) {
	go func() {
		io.Publish(remote.Event{Type: remote.EventUser, Text: req.Prompt})
		io.Publish(remote.Event{Type: remote.EventStatus, Phase: "running", Text: "yy 正在处理…"})
		close(h.started)
		<-h.release
		io.Publish(remote.Event{Type: remote.EventText, Text: "finished"})
		io.Publish(remote.Event{Type: remote.EventTurnDone})
	}()
	return remote.AskResult{SessionID: "s1"}, nil
}

// TestOpeningRunningChatShowsRunningStatus opens a chat on the phone while
// another device's turn is still running: the phone follows it, shows the
// running status above the composer, and goes back to idle when it ends.
func TestOpeningRunningChatShowsRunningStatus(t *testing.T) {
	mygo.App.SetPath(mygo.PathUserData, t.TempDir())
	host := &blockingHost{started: make(chan struct{}), release: make(chan struct{})}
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

	pair := func(code, name string) *app {
		t.Helper()
		ph := newApp()
		ph.fAddr.Set("http://" + srv.Listening())
		ph.fCode.Set(code)
		ph.fName.Set(name)
		ph.doPair()
		waitFor(t, name+" pairing", func() bool { return ph.client() != nil && ph.screen.Peek() == "sessions" })
		return ph
	}
	code, _, _ := srv.PairingInfo()
	phone := pair(code, "phone")
	defer phone.stopFollow()

	code2, _ := srv.RegeneratePairingCode()
	other := pair(code2, "other")
	defer other.stopFollow()
	if _, err := other.client().Ask(context.Background(), "long task", "s1", "cid-1"); err != nil {
		t.Fatalf("other Ask: %v", err)
	}
	<-host.started

	// The phone opens the chat while the turn is still running: the chat's
	// transcript loaded and the follower replayed the running turn.
	phone.screen.Set("chat")
	phone.sessionID.Set("s1")
	phone.sessionTitle.Set("Long task")
	phone.status.Set("")
	tt := newTestWindow(t, phone)
	gen := phone.bumpGen()
	phone.startFollowFor(phone.client(), "s1", "", gen)
	waitForFrame(t, tt, "phone sees the running turn", func() bool { return phone.turnBusy.Peek() })
	if !tt.HasText("运行中 · yy 正在处理…") {
		t.Fatalf("opened running chat lacks the running status: %q", tt.Texts())
	}
	if !tt.Animating() {
		t.Fatal("opened running chat shows no breathing dot")
	}

	close(host.release)
	waitForFrame(t, tt, "phone sees the turn finish", func() bool {
		return !phone.turnBusy.Peek() && phone.status.Peek() == ""
	})
	if !tt.HasText("空闲") {
		t.Fatalf("finished chat did not return to 空闲: %q", tt.Texts())
	}
	if tt.Animating() {
		t.Fatal("finished chat still animates")
	}
}

// localTurnServer starts a remote server with a blocking host and pairs a
// phone to it, for tests that drive local turn events directly.
func localTurnServer(t *testing.T) (*remote.Server, *app) {
	t.Helper()
	mygo.App.SetPath(mygo.PathUserData, t.TempDir())
	host := &blockingHost{started: make(chan struct{}), release: make(chan struct{})}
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
	t.Cleanup(srv.Stop)
	ph := newApp()
	code, _, _ := srv.PairingInfo()
	ph.fAddr.Set("http://" + srv.Listening())
	ph.fCode.Set(code)
	ph.fName.Set("phone")
	ph.doPair()
	waitFor(t, "pairing", func() bool { return ph.client() != nil && ph.screen.Peek() == "sessions" })
	t.Cleanup(ph.stopFollow)
	return srv, ph
}

// TestLocalTurnAfterPreviousStillShowsRunning checks a phone following a
// chat that already has a finished turn still sees the next turn started on
// the desktop as running, and idle again when it ends.
func TestLocalTurnAfterPreviousStillShowsRunning(t *testing.T) {
	srv, ph := localTurnServer(t)
	first := srv.LocalTurn("s1")
	first.Publish(remote.Event{Type: remote.EventUser, Text: "old"})
	first.Publish(remote.Event{Type: remote.EventText, Text: "done before"})
	first.Publish(remote.Event{Type: remote.EventTurnDone})

	ph.screen.Set("chat")
	ph.sessionID.Set("s1")
	ph.sessionTitle.Set("Chat")
	ph.status.Set("")
	tt := newTestWindow(t, ph)
	gen := ph.bumpGen()
	ph.startFollowFor(ph.client(), "s1", "", gen)
	time.Sleep(400 * time.Millisecond)

	pub := srv.LocalTurn("s1")
	pub.Publish(remote.Event{Type: remote.EventUser, Text: "from desktop"})
	pub.Publish(remote.Event{Type: remote.EventStatus, Phase: "running", Text: "yy 正在处理…"})
	waitForFrame(t, tt, "phone sees local running", func() bool { return ph.turnBusy.Peek() })
	if !tt.HasText("运行中 · yy 正在处理…") {
		t.Fatalf("no running status: %q", tt.Texts())
	}
	pub.Publish(remote.Event{Type: remote.EventTurnDone})
	waitForFrame(t, tt, "phone sees local done", func() bool { return !ph.turnBusy.Peek() })
	if !tt.HasText("空闲") {
		t.Fatalf("did not return to 空闲: %q", tt.Texts())
	}
}

// TestOpenWhileLocalRunningShowsRunningStatus opens a chat on the phone
// while a desktop local turn is already running: the replay marks the chat
// running with the breathing status until turn_done.
func TestOpenWhileLocalRunningShowsRunningStatus(t *testing.T) {
	srv, ph := localTurnServer(t)
	pub := srv.LocalTurn("s1")
	pub.Publish(remote.Event{Type: remote.EventUser, Text: "from desktop"})
	pub.Publish(remote.Event{Type: remote.EventStatus, Phase: "running", Text: "yy 正在处理…"})
	pub.Publish(remote.Event{Type: remote.EventText, Text: "partial"})

	ph.screen.Set("chat")
	ph.sessionID.Set("s1")
	ph.sessionTitle.Set("Chat")
	ph.status.Set("")
	tt := newTestWindow(t, ph)
	gen := ph.bumpGen()
	ph.startFollowFor(ph.client(), "s1", "", gen)
	waitForFrame(t, tt, "phone sees running", func() bool { return ph.turnBusy.Peek() })
	if !tt.HasText("运行中 · yy 正在处理…") {
		t.Fatalf("no running text: %q", tt.Texts())
	}
	pub.Publish(remote.Event{Type: remote.EventTurnDone})
	waitForFrame(t, tt, "phone sees done", func() bool { return !ph.turnBusy.Peek() })
}
