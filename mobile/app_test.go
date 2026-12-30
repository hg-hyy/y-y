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
func (testHost) Models(context.Context, string) (remote.ModelsResult, error) {
	return remote.ModelsResult{Models: []remote.ModelInfo{
		{ID: "m1", Name: "Fast", Model: "fast-1", Active: true},
		{ID: "m2", Name: "Smart", Model: "smart-1"},
	}, Current: "m1"}, nil
}
func (testHost) Cancel(context.Context, string) (bool, error) { return false, nil }
func (testHost) SearchSessions(context.Context, string, int) (remote.SearchResult, error) {
	return remote.SearchResult{}, nil
}
func (testHost) Usage(context.Context, string) (remote.UsageResult, error) {
	return remote.UsageResult{}, nil
}
func (testHost) WSTree(context.Context, string, int) (remote.WSTreeResult, error) {
	return remote.WSTreeResult{}, nil
}
func (testHost) WSGit(context.Context) (remote.WSGitResult, error) {
	return remote.WSGitResult{}, nil
}

func (testHost) PickModel(_ context.Context, _, id string) (string, error) {
	if id == "m2" {
		return "Smart", nil
	}
	return "Fast", nil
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

// TestDarkThemeRenders checks the phone follows the system's dark mode and
// draws in yy's own palettes: the window background is the kit light colour
// in light mode and the kit dark one in dark mode, the screens still show
// their texts, a credential in a reply is masked with a button to show it,
// and a reply still being written breathes a cursor.
func TestDarkThemeRenders(t *testing.T) {
	a := newApp()
	tt := ui.NewTester(a.view, 420, 800)
	defer tt.Close()
	tt.Frame()
	if got := tt.Image().RGBAAt(2, 2); got.R != 0xEF || got.G != 0xEF || got.B != 0xF2 {
		t.Fatalf("light background = %v, want the kit light #EFEFF2", got)
	}
	tt.SetDark(true)
	tt.Frame()
	if got := tt.Image().RGBAAt(2, 2); got.R != 0x08 || got.G != 0x08 || got.B != 0x0A {
		t.Fatalf("dark background = %v, want the kit dark #08080A", got)
	}
	for _, want := range []string{"yy 远程", "外观：跟随系统", "配对并连接"} {
		if !tt.HasText(want) {
			t.Fatalf("dark pair view lacks %q: %q", want, tt.Texts())
		}
	}

	a.screen.Set("chat")
	a.sessionTitle.Set("My chat")
	a.streaming = true
	a.turnBusy.Set(true)
	a.lines.Set([]chatLine{{kind: "yy", text: "use sk-abcdefgh12345678 here"}})
	tt.Frame()
	if !tt.Animating() {
		t.Fatal("the streaming reply shows no cursor")
	}
	if tt.HasText("sk-abcdefgh12345678") {
		t.Fatalf("the key is shown unmasked: %q", tt.Texts())
	}
	if !tt.HasText("显示凭据") {
		t.Fatalf("a reply with a key has no reveal button: %q", tt.Texts())
	}
	if err := tt.Click("显示凭据"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("use sk-abcdefgh12345678 here") || !tt.HasText("隐藏凭据") {
		t.Fatalf("the reveal button did not show the key: %q", tt.Texts())
	}
	// The turn ends: the cursor goes away and the window settles.
	a.turnBusy.Set(false)
	tt.Frame()
	tt.Advance(time.Second)
	if tt.Animating() {
		t.Fatal("the window still animates after the turn ended")
	}
}

// TestThemeChoiceCyclesAndPersists checks the appearance button moves
// through follow-system, light and dark, applies the choice to the app and
// reloads it on the next run.
func TestThemeChoiceCyclesAndPersists(t *testing.T) {
	mygo.App.SetPath(mygo.PathUserData, t.TempDir())
	a := newApp()
	if a.theme.Peek() != "system" || themeSource(a.theme.Peek()) != mygo.ThemeSystem {
		t.Fatalf("new app theme = %q source %q, want system", a.theme.Peek(), themeSource(a.theme.Peek()))
	}
	a.cycleTheme()
	if a.theme.Peek() != "light" || a.save.Theme != "light" || themeSource(a.theme.Peek()) != mygo.ThemeLight {
		t.Fatalf("after one tap: theme %q saved %q, want light", a.theme.Peek(), a.save.Theme)
	}
	a.cycleTheme()
	if a.theme.Peek() != "dark" || a.save.Theme != "dark" || themeSource(a.theme.Peek()) != mygo.ThemeDark {
		t.Fatalf("after two taps: theme %q saved %q, want dark", a.theme.Peek(), a.save.Theme)
	}
	a.cycleTheme()
	if a.theme.Peek() != "system" || a.save.Theme != "" || themeSource(a.theme.Peek()) != mygo.ThemeSystem {
		t.Fatalf("after three taps: theme %q saved %q, want system", a.theme.Peek(), a.save.Theme)
	}
	// Pick dark, then reload from disk as the next run does.
	a.cycleTheme()
	a.cycleTheme()
	b := newApp()
	b.loadState()
	if b.theme.Peek() != "dark" || themeSource(b.theme.Peek()) != mygo.ThemeDark {
		t.Fatalf("reloaded theme = %q, want dark", b.theme.Peek())
	}
	tt := ui.NewTester(b.view, 420, 800)
	defer tt.Close()
	tt.Frame()
	if !tt.HasText("外观：深色") {
		t.Fatalf("the button does not show the saved choice: %q", tt.Texts())
	}
	if err := tt.Click("外观：深色"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if b.theme.Peek() != "system" || !tt.HasText("外观：跟随系统") {
		t.Fatalf("tapping the button moved to %q, want system: %q", b.theme.Peek(), tt.Texts())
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
	if ok, err := srv.SetScopes(first.DeviceID, []string{remote.ScopeRead, remote.ScopeChat, remote.ScopeWrite}); err != nil || !ok {
		t.Fatalf("SetScopes = %v, %v", ok, err)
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
