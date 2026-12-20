package app

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/png"
	"math/rand"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"yy/internal/platform"
	"yy/internal/remote"
	"yy/internal/tools"
)

// fakeTurnIO is a remote.TurnIO for tests: it records published events and
// lets the test answer questions from the phone side.
type fakeTurnIO struct {
	mu        sync.Mutex
	events    []remote.Event
	questions chan remote.QuestionRequest
	answers   chan string
	closedQ   chan string
}

func newFakeTurnIO() *fakeTurnIO {
	return &fakeTurnIO{
		questions: make(chan remote.QuestionRequest, 4),
		answers:   make(chan string, 4),
		closedQ:   make(chan string, 4),
	}
}

func (f *fakeTurnIO) Publish(ev remote.Event) {
	f.mu.Lock()
	f.events = append(f.events, ev)
	f.mu.Unlock()
}

func (f *fakeTurnIO) AskApproval(context.Context, remote.ApprovalRequest) (bool, bool) {
	return false, false
}
func (f *fakeTurnIO) CloseApproval(bool, string) {}
func (f *fakeTurnIO) AskQuestion(ctx context.Context, req remote.QuestionRequest) (string, bool) {
	f.questions <- req
	select {
	case a := <-f.answers:
		return a, true
	case <-ctx.Done():
		return "", false
	}
}
func (f *fakeTurnIO) CloseQuestion(answer, _ string) { f.closedQ <- answer }
func (f *fakeTurnIO) Timeout() time.Duration         { return 0 }

func (f *fakeTurnIO) has(typ string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, ev := range f.events {
		if ev.Type == typ {
			return true
		}
	}
	return false
}

// pumpCall runs fn in a goroutine while the window keeps pumping frames, and
// returns fn's error.
func pumpCall(t *testing.T, tt *ui.Tester, fn func() error) error {
	t.Helper()
	done := make(chan error, 1)
	go func() { done <- fn() }()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		select {
		case err := <-done:
			return err
		default:
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("call did not finish")
	return nil
}

// TestRemoteQueueOneBusyAndRunsNext checks the per-chat remote queue: one
// prompt waits while the chat is busy, a second one is refused with ErrBusy,
// and the queued prompt starts as the same turn once the running turn ends.
func TestRemoteQueueOneBusyAndRunsNext(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "m", Theme: "dark"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()
	enableRemote(t, a, "127.0.0.1:0")
	if a.remoteServer() == nil {
		t.Fatalf("remote server did not start: %s", a.remoteInfo.Peek())
	}
	host := &appRemoteHost{a: a}
	c := a.newConversationIn(0)
	c.busy = true

	io1 := newFakeTurnIO()
	var res remote.AskResult
	err := pumpCall(t, tt, func() error {
		var err error
		res, err = host.Ask(context.Background(), remote.AskRequest{Prompt: "first", SessionID: c.sid}, io1)
		return err
	})
	if err != nil {
		t.Fatalf("queued yy_ask: %v", err)
	}
	if !res.Queued || res.SessionID != c.sid {
		t.Fatalf("queued result = %+v, want Queued with session %s", res, c.sid)
	}
	io2 := newFakeTurnIO()
	err = pumpCall(t, tt, func() error {
		_, err := host.Ask(context.Background(), remote.AskRequest{Prompt: "second", SessionID: c.sid}, io2)
		return err
	})
	if !errors.Is(err, remote.ErrBusy) {
		t.Fatalf("second yy_ask while one is queued = %v, want ErrBusy", err)
	}
	if io2.has(remote.EventTurnDone) {
		t.Fatal("the refused prompt was started")
	}

	// End the running turn: the queued prompt starts and runs (failing on the
	// missing API key), publishing its error and turn_done under its turn.
	mine := a.newTurnIn(c, true)
	reply := a.newTurnIn(c, false)
	a.done(reply)
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) && !io1.has(remote.EventTurnDone) {
		tt.Frame()
		time.Sleep(10 * time.Millisecond)
	}
	if !io1.has(remote.EventTurnDone) {
		t.Fatalf("queued prompt did not run after the chat became free; events=%+v", io1.events)
	}
	if !io1.has(remote.EventError) {
		t.Fatalf("queued prompt without an API key published no error; events=%+v", io1.events)
	}
	_ = mine
}

// TestRemoteAskUserDualSource checks a remote turn's ask_user: the desktop
// dialog and the phone card appear together and the first answer wins,
// whether it comes from the desktop or from the phone.
func TestRemoteAskUserDualSource(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "m", Theme: "dark"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()

	t.Run("desktop answers", func(t *testing.T) {
		io := newFakeTurnIO()
		got := make(chan string, 1)
		go func() {
			out, _ := a.askUser(remote.WithTurnIO(context.Background(), io), tools.AskUserInput{Question: "Which color?", Options: []string{"red", "blue"}})
			got <- out
		}()
		deadline := time.Now().Add(10 * time.Second)
		for time.Now().Before(deadline) && !a.userAskOpen.Peek() {
			tt.Frame()
			time.Sleep(10 * time.Millisecond)
		}
		if !a.userAskOpen.Peek() {
			t.Fatalf("desktop dialog did not open: %q", tt.Texts())
		}
		select {
		case req := <-io.questions:
			if req.Question != "Which color?" || !req.Multi {
				t.Fatalf("phone question = %+v", req)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("the phone was not asked")
		}
		if err := tt.Click("red"); err != nil {
			t.Fatal(err)
		}
		if err := tt.Click("Send answer"); err != nil {
			t.Fatal(err)
		}
		select {
		case out := <-got:
			if out != userAskAnswered+"red" {
				t.Fatalf("ask_user result = %q, want %q", out, userAskAnswered+"red")
			}
		case <-time.After(10 * time.Second):
			t.Fatal("ask_user did not return after the desktop answered")
		}
		select {
		case closed := <-io.closedQ:
			if closed != "red" {
				t.Fatalf("phone card closed with %q, want red", closed)
			}
		default:
			t.Fatal("the phone card was not closed")
		}
		for i := 0; i < 5; i++ {
			tt.Frame()
			time.Sleep(10 * time.Millisecond)
		}
		if a.userAskOpen.Peek() {
			t.Fatal("the desktop dialog stayed open")
		}
	})

	t.Run("phone answers", func(t *testing.T) {
		io := newFakeTurnIO()
		got := make(chan string, 1)
		go func() {
			out, _ := a.askUser(remote.WithTurnIO(context.Background(), io), tools.AskUserInput{Question: "Which color?", Options: []string{"red", "blue"}})
			got <- out
		}()
		deadline := time.Now().Add(10 * time.Second)
		for time.Now().Before(deadline) && !a.userAskOpen.Peek() {
			tt.Frame()
			time.Sleep(10 * time.Millisecond)
		}
		if !a.userAskOpen.Peek() {
			t.Fatalf("desktop dialog did not open: %q", tt.Texts())
		}
		io.answers <- "blue"
		select {
		case out := <-got:
			if out != userAskAnswered+"blue" {
				t.Fatalf("ask_user result = %q, want %q", out, userAskAnswered+"blue")
			}
		case <-time.After(10 * time.Second):
			t.Fatal("ask_user did not return after the phone answered")
		}
		for i := 0; i < 10; i++ {
			tt.Frame()
			if !a.userAskOpen.Peek() {
				break
			}
			time.Sleep(10 * time.Millisecond)
		}
		if a.userAskOpen.Peek() {
			t.Fatal("the desktop dialog stayed open after the phone answered")
		}
	})
}

// TestFitScreenPNG checks yy_screen's size limit: a picture over 200 KB is
// scaled down until it fits, and one under the limit is returned unchanged.
func TestFitScreenPNG(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 1200, 800))
	rng := rand.New(rand.NewSource(1))
	rng.Read(img.Pix)
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	if buf.Len() <= remoteScreenMaxBytes {
		t.Fatalf("test picture is %d bytes, want over %d", buf.Len(), remoteScreenMaxBytes)
	}
	out, w, h, err := fitScreenPNG(buf.Bytes(), 1200, 800, remoteScreenMaxBytes)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) > remoteScreenMaxBytes || w >= 1200 || h >= 800 {
		t.Fatalf("scaled picture = %d bytes %dx%d, want <= %d bytes and smaller than 1200x800", len(out), w, h, remoteScreenMaxBytes)
	}
	if _, err := png.Decode(bytes.NewReader(out)); err != nil {
		t.Fatalf("scaled picture is not a PNG: %v", err)
	}
	small := image.NewRGBA(image.Rect(0, 0, 8, 8))
	var sb bytes.Buffer
	if err := png.Encode(&sb, small); err != nil {
		t.Fatal(err)
	}
	out2, w2, h2, err := fitScreenPNG(sb.Bytes(), 8, 8, remoteScreenMaxBytes)
	if err != nil || len(out2) != sb.Len() || w2 != 8 || h2 != 8 {
		t.Fatalf("small picture changed: %d bytes %dx%d err=%v", len(out2), w2, h2, err)
	}
	// A very wide screen is scaled to the 1280 edge cap even when its PNG is
	// small, so the phone never receives a huge picture.
	wide := image.NewRGBA(image.Rect(0, 0, 2560, 1440))
	var wb bytes.Buffer
	if err := png.Encode(&wb, wide); err != nil {
		t.Fatal(err)
	}
	out3, w3, h3, err := fitScreenPNG(wb.Bytes(), 2560, 1440, remoteScreenMaxBytes)
	if err != nil || w3 != remoteScreenMaxEdge || h3 != 720 || len(out3) > remoteScreenMaxBytes {
		t.Fatalf("wide picture = %d bytes %dx%d err=%v, want 1280x720", len(out3), w3, h3, err)
	}
}

// TestRemoteSettingsCertAndFirewall checks the remote card's certificate
// fields round-trip through config.json and the firewall command only opens
// the private local subnet.
func TestRemoteSettingsCertAndFirewall(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "m", Theme: "dark"})
	a.openSettings()
	a.fRemoteTLSCert.Set(`C:\certs\yy.crt`)
	a.fRemoteTLSKey.Set(`C:\certs\yy.key`)
	a.saveSettings()
	cfg := loadConfig()
	if cfg.Remote.TLSCert != `C:\certs\yy.crt` || cfg.Remote.TLSKey != `C:\certs\yy.key` {
		t.Fatalf("config.json remote cert/key = %q / %q", cfg.Remote.TLSCert, cfg.Remote.TLSKey)
	}
	a.openSettings()
	if a.fRemoteTLSCert.Peek() != `C:\certs\yy.crt` || a.fRemoteTLSKey.Peek() != `C:\certs\yy.key` {
		t.Fatalf("reopened card = %q / %q", a.fRemoteTLSCert.Peek(), a.fRemoteTLSKey.Peek())
	}
	cmd := platform.FirewallRuleCommand(8765)
	for _, want := range []string{"advfirewall", "dir=in", "action=allow", "protocol=TCP", "localport=8765", "profile=private", "remoteip=localsubnet"} {
		if !strings.Contains(cmd, want) {
			t.Errorf("firewall command %q lacks %q", cmd, want)
		}
	}
	if strings.Contains(strings.ToLower(cmd), "public") {
		t.Errorf("firewall command %q mentions public networks", cmd)
	}
}

// TestRemoteCardRows checks the three-column rows of the remote card: the
// pairing code with Regenerate on the right, the certificate fingerprint and
// pairing URL each with Copy, and the firewall rule with its scope note.
func TestRemoteCardRows(t *testing.T) {
	isolateProfile(t)
	_, baseURL := newFakeModel(t, modelTurn{text: "ok"})
	a := newTestApp(t, config{BaseURL: baseURL, APIKey: "test", Model: "m", Theme: "dark"})
	tt := ui.NewTester(a.view, 1200, 900)
	defer tt.Close()
	tt.Frame()
	enableRemote(t, a, "127.0.0.1:0")
	srv := a.remoteServer()
	if srv == nil {
		t.Fatalf("remote server did not start: %s", a.remoteInfo.Peek())
	}
	code, _, url := srv.PairingInfo()
	fp := srv.Fingerprint()
	if !a.remoteUI.running.Peek() || a.remoteUI.code.Peek() != code || a.remoteUI.fp.Peek() != fp || a.remoteUI.url.Peek() != url {
		t.Fatalf("card values = running %v code %q fp %q url %q", a.remoteUI.running.Peek(), a.remoteUI.code.Peek(), a.remoteUI.fp.Peek(), a.remoteUI.url.Peek())
	}
	a.openSettingsOn(settingsSecurityTab)
	a.securityTab.Set(securityRecordsTab)
	tt.Frame()
	for _, want := range []string{"Pairing code", code, "New pairing code", "Certificate", fp, "Pairing URL", url, "Firewall", "Allow through Windows Firewall"} {
		if !tt.HasText(want) {
			t.Fatalf("remote card lacks %q: %q", want, tt.Texts())
		}
	}
	copies := 0
	for _, txt := range tt.Texts() {
		if txt == "Copy" {
			copies++
		}
	}
	if copies < 2 {
		t.Fatalf("remote card has %d Copy buttons, want 2 (fingerprint and URL)", copies)
	}
	// Copy puts the fingerprint on the clipboard.
	clickInSettings(t, tt, "Copy")
	if got := tt.Clipboard(); got != fp {
		t.Fatalf("clipboard after Copy = %q, want the fingerprint %q", got, fp)
	}
	// Regenerate mints a new code and the card shows it.
	clickInSettings(t, tt, "New pairing code")
	tt.Frame()
	if next := a.remoteUI.code.Peek(); next == "" || next == code {
		t.Fatalf("code after regenerate = %q, still %q", next, code)
	}
}
