package main

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"yy/internal/remote"
	"yy/internal/remoteclient"
)

// testHost is a remote.Host for tests: one turn that asks for an approval
// before it finishes.
type testHost struct{}

func (testHost) Ask(ctx context.Context, req remote.AskRequest, io remote.TurnIO) (remote.AskResult, error) {
	go func() {
		io.Publish(remote.Event{Type: remote.EventUser, Text: req.Prompt})
		io.Publish(remote.Event{Type: remote.EventText, Text: "working"})
		allow, _ := io.AskApproval(ctx, remote.ApprovalRequest{Tool: "yy_bash", Summary: "echo hi", Impact: "runs a command"})
		if allow {
			io.Publish(remote.Event{Type: remote.EventText, Text: "working allowed"})
		}
		io.Publish(remote.Event{Type: remote.EventTurnDone})
	}()
	return remote.AskResult{SessionID: "s1"}, nil
}

func (testHost) Sessions(context.Context) ([]remote.SessionInfo, error) { return nil, nil }
func (testHost) Transcript(context.Context, string) ([]remote.Message, error) {
	return nil, nil
}
func (testHost) Screen(context.Context) (remote.ScreenResult, error) {
	return remote.ScreenResult{}, errors.New("no screen in tests")
}

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

// TestPairSendAndApprove drives the app against a real remote server: pair
// with a code, send a prompt, see the approval card, allow once, and read
// the streamed reply.
func TestPairSendAndApprove(t *testing.T) {
	mygo.App.SetPath(mygo.PathUserData, t.TempDir())
	srv, err := remote.New(remote.Options{
		Listen:          "127.0.0.1:0",
		Workspace:       t.TempDir(),
		DevicesPath:     filepath.Join(t.TempDir(), "devices.json"),
		ApprovalTimeout: 3 * time.Second,
		Host:            testHost{},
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
	if a.save.Token == "" || a.save.DeviceID == "" {
		t.Fatalf("saved state = %+v", a.save)
	}

	a.sessionID.Set("s1")
	a.draft.Set("hello")
	a.send()
	waitFor(t, "approval card", func() bool { return a.ap.Peek() != nil })
	ap := a.ap.Peek()
	if ap.Tool != "yy_bash" || ap.Summary != "echo hi" {
		t.Fatalf("approval = %+v", ap)
	}
	a.answerApproval(true)
	waitFor(t, "turn done", func() bool { return !a.turnBusy.Peek() && a.ap.Peek() == nil })

	var texts []string
	for _, ln := range a.lines.Peek() {
		texts = append(texts, ln.kind+":"+ln.text)
	}
	joined := strings.Join(texts, "|")
	for _, want := range []string{"user:hello", "yy:working allowed"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("chat lines = %v, want %q", texts, want)
		}
	}
}

// TestViewsRender checks the three screens draw their key texts: the
// pairing form, a chat with an approval and a question card, and the chat
// list.
func TestViewsRender(t *testing.T) {
	a := newApp()
	tt := ui.NewTester(a.view, 420, 800)
	defer tt.Close()
	tt.Frame()
	for _, want := range []string{"yy 远程", "桌面地址", "配对码", "配对并连接"} {
		if !tt.HasText(want) {
			t.Fatalf("pair view lacks %q: %q", want, tt.Texts())
		}
	}

	a.screen.Set("chat")
	a.sessionTitle.Set("My chat")
	a.lines.Set([]chatLine{{kind: "user", text: "hi"}, {kind: "yy", text: "hello"}, {kind: "tool", text: "· Ran echo"}})
	a.ap.Set(&approvalView{ID: "ap_1", Tool: "yy_bash", Summary: "echo hi", Impact: "runs a command", ExpiresIn: 300})
	a.ask.Set(&askView{ID: "q_1", Question: "Which color?", Options: []string{"red", "blue"}, Multi: true})
	tt.Frame()
	for _, want := range []string{"允许一次", "拒绝", "yy 请求批准 · yy_bash", "远程审批没有「记住允许」", "yy 提问", "Which color?", "red", "发送"} {
		if !tt.HasText(want) {
			t.Fatalf("chat view lacks %q: %q", want, tt.Texts())
		}
	}

	a.screen.Set("sessions")
	a.sessions.Set([]remoteclient.Session{{ID: "s1", Title: "First chat", Updated: "2026-12-20 10:00", Turns: "3 turns"}})
	tt.Frame()
	for _, want := range []string{"First chat", "移除本设备", "刷新"} {
		if !tt.HasText(want) {
			t.Fatalf("sessions view lacks %q: %q", want, tt.Texts())
		}
	}
}

// TestRepairKeepsSameDevice checks the phone remembers its pairing key: when
// it pairs again the desktop updates the existing device (same id, scopes
// kept) and the device list still has one card.
func TestRepairKeepsSameDevice(t *testing.T) {
	mygo.App.SetPath(mygo.PathUserData, t.TempDir())
	srv, err := remote.New(remote.Options{
		Listen:      "127.0.0.1:0",
		Workspace:   t.TempDir(),
		DevicesPath: filepath.Join(t.TempDir(), "devices.json"),
		Host:        testHost{},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := srv.Start(); err != nil {
		t.Fatal(err)
	}
	defer srv.Stop()

	a := newApp()
	a.fAddr.Set("http://" + srv.Listening())
	code, _, _ := srv.PairingInfo()
	a.fCode.Set(code)
	a.fName.Set("我的手机")
	a.doPair()
	waitFor(t, "first pairing", func() bool { return a.client() != nil && a.save.DeviceID != "" })
	first := a.save
	if first.Key == "" {
		t.Fatal("pairing did not save the device key")
	}
	if !srv.SetScopes(first.DeviceID, []string{remote.ScopeRead, remote.ScopeChat, remote.ScopeWrite}) {
		t.Fatal("SetScopes failed")
	}

	// Pair again with a fresh code: same key, so the desktop updates the
	// existing device instead of adding another.
	srv.RegeneratePairingCode()
	code2, _, _ := srv.PairingInfo()
	a.fCode.Set(code2)
	a.fName.Set("我的手机 2")
	a.doPair()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) && !(a.save.Name == "我的手机 2" && !a.busy.Peek()) {
		time.Sleep(20 * time.Millisecond)
	}
	if !(a.save.Name == "我的手机 2" && !a.busy.Peek()) {
		t.Fatalf("second pairing did not finish: busy=%v save=%+v status=%q", a.busy.Peek(), a.save, a.status.Peek())
	}
	if a.save.DeviceID != first.DeviceID {
		t.Fatalf("device id changed on re-pair: %s -> %s", first.DeviceID, a.save.DeviceID)
	}
	if a.save.Key != first.Key {
		t.Fatal("the phone key changed on re-pair")
	}
	devs := srv.Devices()
	if len(devs) != 1 {
		t.Fatalf("devices after re-pair = %d, want 1: %+v", len(devs), devs)
	}
	if devs[0].Name != "我的手机 2" || !remote.HasScope(devs[0].Scopes, remote.ScopeWrite) {
		t.Fatalf("updated device = %+v, want the new name and kept write scope", devs[0])
	}
}
