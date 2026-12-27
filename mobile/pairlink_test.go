package main

import (
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"yy/internal/remote"
)

// waitForFrame keeps drawing the test window until cond holds, so callbacks
// posted to the window's thread by background calls run.
func waitForFrame(t *testing.T, tt *ui.Tester, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	tt.Frame()
	t.Fatalf("timed out waiting for %s (texts: %q)", what, tt.Texts())
}

// noteLog captures local notifications in tests.
type noteLog struct {
	mu    sync.Mutex
	notes []note
}

func (l *noteLog) fn(n note) {
	l.mu.Lock()
	l.notes = append(l.notes, n)
	l.mu.Unlock()
}

func (l *noteLog) all() []note {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := make([]note, len(l.notes))
	copy(out, l.notes)
	return out
}

func (l *noteLog) find(kind string) (note, bool) {
	for _, n := range l.all() {
		if n.kind == kind {
			return n, true
		}
	}
	return note{}, false
}

// startTestServer starts a remote server for tests and stops it when the
// test ends.
func startTestServer(t *testing.T, devicesPath string) *remote.Server {
	t.Helper()
	srv, err := remote.New(remote.Options{
		Listen:          "127.0.0.1:0",
		Workspace:       t.TempDir(),
		DevicesPath:     devicesPath,
		ApprovalTimeout: 3 * time.Second,
		Host:            testHost{},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := srv.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(srv.Stop)
	return srv
}

// testPairURL builds the pairing link the desktop card's QR code holds for a
// test server.
func testPairURL(srv *remote.Server, code string) string {
	u := "http://" + srv.Listening() + "/pair#code=" + code
	if fp := srv.Fingerprint(); fp != "" {
		u += "&fp=" + url.QueryEscape(fp)
	}
	return u
}

// pairTestApp pairs a fresh app with srv and returns it on the chat list.
func pairTestApp(t *testing.T, srv *remote.Server) *app {
	t.Helper()
	mygo.App.SetPath(mygo.PathUserData, t.TempDir())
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
	return a
}

func TestParsePairLink(t *testing.T) {
	link, err := parsePairLink("https://192.168.1.3:8765/pair#code=123456&fp=AA%3ABB&relay=" +
		url.QueryEscape("https://relay.example.com/") + "&host=HOSTKEY")
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if link.Addr != "https://192.168.1.3:8765" || link.Code != "123456" || link.Fingerprint != "AA:BB" ||
		link.RelayURL != "https://relay.example.com/" || link.RelayHostKey != "HOSTKEY" {
		t.Fatalf("parsed link = %+v", link)
	}

	// Surrounding text, quotes and spaces as a forwarded message holds it.
	link, err = parsePairLink("请用 yy 扫码：<http://10.0.0.5:8765/pair#code=654321> 谢谢")
	if err != nil {
		t.Fatalf("parse with surrounding text: %v", err)
	}
	if link.Addr != "http://10.0.0.5:8765" || link.Code != "654321" {
		t.Fatalf("parsed link = %+v", link)
	}

	for _, raw := range []string{
		"",
		"   ",
		"hello world",
		"ftp://10.0.0.5:8765/pair#code=123456",
		"https://10.0.0.5:8765/other#code=123456",
		"https://10.0.0.5:8765/pair",
		"https://10.0.0.5:8765/pair#code=12345",
		"https://10.0.0.5:8765/pair#code=abcdef",
		"https://10.0.0.5:8765/pair#fp=AA:BB",
		"https:///pair#code=123456",
	} {
		if got, err := parsePairLink(raw); err == nil {
			t.Fatalf("parsePairLink(%q) = %+v, want an error", raw, got)
		}
	}
}

func TestPastePairLinkAndPair(t *testing.T) {
	srv := startTestServer(t, filepath.Join(t.TempDir(), "devices.json"))
	code, _, _ := srv.PairingInfo()
	mygo.App.SetPath(mygo.PathUserData, t.TempDir())
	a := newApp()
	tt := ui.NewTester(a.view, 420, 800)
	defer tt.Close()
	tt.Frame()
	tt.SetClipboard(testPairURL(srv, code))
	if err := tt.Click("粘贴配对链接"); err != nil {
		t.Fatalf("click 粘贴配对链接: %v", err)
	}
	waitForFrame(t, tt, "paired from pasted link", func() bool {
		return a.client() != nil && a.screen.Peek() == "sessions"
	})
	if a.save.Token == "" || a.save.DeviceID == "" {
		t.Fatalf("saved state = %+v", a.save)
	}
	if a.fCode.Peek() != "" {
		t.Fatalf("pairing code still in the form: %q", a.fCode.Peek())
	}
	if want := "http://" + srv.Listening(); a.save.BaseURL != want {
		t.Fatalf("saved base = %q, want %q", a.save.BaseURL, want)
	}
}

func TestPastePairLinkEmptyClipboard(t *testing.T) {
	mygo.App.SetPath(mygo.PathUserData, t.TempDir())
	a := newApp()
	tt := ui.NewTester(a.view, 420, 800)
	defer tt.Close()
	tt.Frame()
	if err := tt.Click("粘贴配对链接"); err != nil {
		t.Fatalf("click 粘贴配对链接: %v", err)
	}
	tt.Frame()
	if !a.errOpen.Peek() || a.errSig.Peek() == nil || a.errSig.Peek().Title != "无法粘贴" {
		t.Fatalf("err dialog = %v %+v", a.errOpen.Peek(), a.errSig.Peek())
	}
	if a.screen.Peek() != "pair" {
		t.Fatalf("screen = %q, want pair", a.screen.Peek())
	}
}

func TestApplyPairLinkRejectsGarbage(t *testing.T) {
	a := newApp()
	if a.applyPairLink("not a yy link") {
		t.Fatal("applyPairLink accepted garbage")
	}
	if !a.errOpen.Peek() || a.errSig.Peek().Title != "无法识别配对二维码" {
		t.Fatalf("err dialog = %v %+v", a.errOpen.Peek(), a.errSig.Peek())
	}
	if a.client() != nil || a.busy.Peek() {
		t.Fatal("garbage pairing link started a connection")
	}
}

func TestScanFlowFallsBackAndPairs(t *testing.T) {
	srv := startTestServer(t, filepath.Join(t.TempDir(), "devices.json"))
	code, _, _ := srv.PairingInfo()
	mygo.App.SetPath(mygo.PathUserData, t.TempDir())
	a := newApp()
	tt := ui.NewTester(a.view, 420, 800)
	defer tt.Close()
	tt.Frame()
	if err := tt.Click("扫码连接"); err != nil {
		t.Fatalf("click 扫码连接: %v", err)
	}
	tt.Frame()
	if a.screen.Peek() != "scan" {
		t.Fatalf("screen after 扫码连接 = %q, want scan", a.screen.Peek())
	}
	for _, want := range []string{"扫码连接", "粘贴配对链接", "手动输入", "无法打开相机扫码"} {
		if !tt.HasText(want) {
			t.Fatalf("scan view lacks %q: %q", want, tt.Texts())
		}
	}
	// A code that is not a pairing link keeps the scanner open and says why.
	a.enqueueScanCode("https://example.com/hello")
	waitForFrame(t, tt, "invalid scan note", func() bool {
		return len(a.scanNote.Peek()) > 0
	})
	tt.Frame()
	if a.screen.Peek() != "scan" {
		t.Fatalf("screen after invalid code = %q, want scan", a.screen.Peek())
	}
	if note := a.scanNote.Peek(); !strings.Contains(note, "无法识别") {
		t.Fatalf("scan note = %q, want 无法识别", note)
	}
	// A valid pairing link fills the form, pairs and moves to the chat list.
	a.enqueueScanCode(testPairURL(srv, code))
	waitForFrame(t, tt, "paired from scanned code", func() bool {
		return a.client() != nil && a.screen.Peek() == "sessions"
	})
	if a.save.Token == "" {
		t.Fatalf("saved state = %+v", a.save)
	}
}

func TestScanStartWithoutCameraAndClose(t *testing.T) {
	a := newApp()
	a.startScan()
	if a.screen.Peek() != "scan" || !strings.Contains(a.scanNote.Peek(), "无法打开相机扫码") {
		t.Fatalf("startScan without window: screen=%q note=%q", a.screen.Peek(), a.scanNote.Peek())
	}
	a.closeScan()
	if a.screen.Peek() != "pair" || a.scanNote.Peek() != "" {
		t.Fatalf("closeScan: screen=%q note=%q", a.screen.Peek(), a.scanNote.Peek())
	}
}

func newTestWindow(t *testing.T, a *app) *ui.Tester {
	t.Helper()
	tt := ui.NewTester(a.view, 420, 800)
	t.Cleanup(tt.Close)
	return tt
}

func TestPairViewShowsScanControls(t *testing.T) {
	a := newApp()
	tt := newTestWindow(t, a)
	tt.Frame()
	for _, want := range []string{"扫码连接", "粘贴配对链接", "配对并连接"} {
		if !tt.HasText(want) {
			t.Fatalf("pair view lacks %q: %q", want, tt.Texts())
		}
	}
}
