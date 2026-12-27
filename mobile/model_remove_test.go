package main

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo"

	"yy/internal/remoteclient"
)

func TestModelsPicker(t *testing.T) {
	srv := startTestServer(t, filepath.Join(t.TempDir(), "devices.json"))
	a := pairTestApp(t, srv)
	waitFor(t, "sessions loaded", func() bool { return a.status.Peek() == "" })

	a.startNewChat()
	waitFor(t, "models loaded", func() bool {
		return a.modelCur.Peek() == "m1" && a.modelName.Peek() == "Fast" && len(a.models.Peek()) == 2
	})

	tt := newTestWindow(t, a)
	tt.Frame()
	if !tt.HasText("模型：Fast") {
		t.Fatalf("chat view lacks the model button: %q", tt.Texts())
	}
	if err := tt.Click("模型：Fast"); err != nil {
		t.Fatalf("click 模型：Fast: %v", err)
	}
	waitForFrame(t, tt, "model picker", func() bool {
		return a.modelOpen.Peek() && !a.modelLoading.Peek() && len(a.models.Peek()) == 2
	})
	tt.Frame()
	for _, want := range []string{"选择模型", "Smart", "当前"} {
		if !tt.HasText(want) {
			t.Fatalf("model picker lacks %q: %q", want, tt.Texts())
		}
	}
	if err := tt.Click("Smart"); err != nil {
		t.Fatalf("click Smart: %v", err)
	}
	waitForFrame(t, tt, "model switched", func() bool {
		return a.modelCur.Peek() == "m2" && a.modelName.Peek() == "Smart" && !a.modelOpen.Peek()
	})
	tt.Frame()
	if !tt.HasText("模型：Smart") {
		t.Fatalf("chat view does not show the new model: %q", tt.Texts())
	}
}

func TestModelPickerFailureShowsRetry(t *testing.T) {
	mygo.App.SetPath(mygo.PathUserData, t.TempDir())
	c, err := remoteclient.New(remoteclient.Options{BaseURL: "http://127.0.0.1:1"})
	if err != nil {
		t.Fatal(err)
	}
	a := newApp()
	a.setClient(c)
	a.screen.Set("chat")
	a.openModelPicker()
	waitFor(t, "model list failure", func() bool { return a.modelErr.Peek() != "" })

	tt := newTestWindow(t, a)
	tt.Frame()
	for _, want := range []string{"选择模型", "读取模型失败", "重试"} {
		if !tt.HasText(want) {
			t.Fatalf("model picker failure view lacks %q: %q", want, tt.Texts())
		}
	}
}

func TestRemoveSelfOnline(t *testing.T) {
	srv := startTestServer(t, filepath.Join(t.TempDir(), "devices.json"))
	a := pairTestApp(t, srv)
	if got := len(srv.Devices()); got != 1 {
		t.Fatalf("devices after pairing = %d, want 1", got)
	}
	a.removeSelfQuiet()
	waitFor(t, "removed", func() bool {
		return a.screen.Peek() == "pair" && a.client() == nil && a.save.Token == "" && a.save.DeviceID == ""
	})
	if got := len(srv.Devices()); got != 0 {
		t.Fatalf("devices after removeSelf = %d, want 0", got)
	}
	if !strings.Contains(a.status.Peek(), "已移除") {
		t.Fatalf("status = %q, want 已移除", a.status.Peek())
	}
}

func TestRemoveSelfOfflineFallsBackToLocal(t *testing.T) {
	mygo.App.SetPath(mygo.PathUserData, t.TempDir())
	c, err := remoteclient.New(remoteclient.Options{BaseURL: "http://127.0.0.1:1", DeviceID: "d1", Token: "t1"})
	if err != nil {
		t.Fatal(err)
	}
	a := newApp()
	a.save = savedState{BaseURL: "http://127.0.0.1:1", DeviceID: "d1", Token: "t1", Fingerprint: "FP", Key: "KEY", Name: "手机"}
	a.fAddr.Set(a.save.BaseURL)
	a.fpLabel.Set(a.save.Fingerprint)
	a.deviceLine.Set("手机 · d1")
	a.setClient(c)
	a.screen.Set("sessions")

	tt := newTestWindow(t, a)
	tt.Frame()
	if err := tt.Click("移除本设备"); err != nil {
		t.Fatalf("click 移除本设备: %v", err)
	}
	tt.Frame()
	for _, want := range []string{"移除本设备？", "确认移除", "取消"} {
		if !tt.HasText(want) {
			t.Fatalf("confirm dialog lacks %q: %q", want, tt.Texts())
		}
	}
	if err := tt.Click("确认移除"); err != nil {
		t.Fatalf("click 确认移除: %v", err)
	}
	waitForFrame(t, tt, "offline removal dialog", func() bool {
		return a.errOpen.Peek() && a.errSig.Peek() != nil && a.errSig.Peek().Title == "无法从桌面移除本设备"
	})
	tt.Frame()
	if !tt.HasText("仅在本机移除") {
		t.Fatalf("offline dialog lacks 仅在本机移除: %q", tt.Texts())
	}
	if err := tt.Click("仅在本机移除"); err != nil {
		t.Fatalf("click 仅在本机移除: %v", err)
	}
	tt.Frame()
	if a.screen.Peek() != "pair" {
		t.Fatalf("screen = %q, want pair", a.screen.Peek())
	}
	if a.save.Token != "" || a.save.DeviceID != "" {
		t.Fatalf("device still paired after local removal: %+v", a.save)
	}
	if a.save.BaseURL != "http://127.0.0.1:1" || a.save.Fingerprint != "FP" || a.save.Key != "KEY" {
		t.Fatalf("form state not kept: %+v", a.save)
	}
	if !strings.Contains(a.status.Peek(), "本机移除") {
		t.Fatalf("status = %q, want 本机移除 note", a.status.Peek())
	}
}

func TestReconnectWithFormToNewAddress(t *testing.T) {
	devicesPath := filepath.Join(t.TempDir(), "devices.json")
	srvA := startTestServer(t, devicesPath)
	a := pairTestApp(t, srvA)
	waitFor(t, "sessions loaded", func() bool { return a.status.Peek() == "" })
	oldToken := a.save.Token

	srvB := startTestServer(t, devicesPath)
	a.reconnectForm()
	if a.screen.Peek() != "pair" {
		t.Fatalf("screen after reconnectForm = %q, want pair", a.screen.Peek())
	}
	if a.save.Token != oldToken || a.client() != nil {
		t.Fatalf("reconnectForm lost credentials: save=%+v client=%v", a.save, a.client() != nil)
	}
	a.fAddr.Set("http://" + srvB.Listening())
	a.reconnectWithForm()
	waitFor(t, "reconnected to new address", func() bool {
		return !a.busy.Peek() && a.client() != nil && a.screen.Peek() == "sessions" &&
			a.save.BaseURL == "http://"+srvB.Listening()
	})
	if a.save.Token != oldToken {
		t.Fatalf("token changed on reconnect: %q -> %q", oldToken, a.save.Token)
	}
	waitFor(t, "sessions loaded through new address", func() bool { return a.status.Peek() == "" })
}

func TestReconnectFailureKeepsCredentials(t *testing.T) {
	mygo.App.SetPath(mygo.PathUserData, t.TempDir())
	a := newApp()
	a.save = savedState{BaseURL: "http://127.0.0.1:1", DeviceID: "d1", Token: "t1", Name: "手机"}
	a.fAddr.Set(a.save.BaseURL)
	a.screen.Set("pair")

	tt := newTestWindow(t, a)
	tt.Frame()
	if err := tt.Click("用已保存的设备重连"); err != nil {
		t.Fatalf("click 用已保存的设备重连: %v", err)
	}
	waitForFrame(t, tt, "reconnect failure dialog", func() bool {
		return !a.busy.Peek() && a.errOpen.Peek() && a.errSig.Peek() != nil && a.errSig.Peek().Title == "无法重连"
	})
	tt.Frame()
	for _, want := range []string{"重试", "使用新配对码", "知道了"} {
		if !tt.HasText(want) {
			t.Fatalf("reconnect failure dialog lacks %q: %q", want, tt.Texts())
		}
	}
	if a.save.Token != "t1" || a.save.DeviceID != "d1" || a.screen.Peek() != "pair" {
		t.Fatalf("credentials or screen lost: save=%+v screen=%q", a.save, a.screen.Peek())
	}
}

func TestPairErrors(t *testing.T) {
	mygo.App.SetPath(mygo.PathUserData, t.TempDir())
	srv := startTestServer(t, filepath.Join(t.TempDir(), "devices.json"))
	code, _, _ := srv.PairingInfo()
	addr := "http://" + srv.Listening()

	// Wrong code.
	a := newApp()
	a.fAddr.Set(addr)
	a.fName.Set("phone")
	wrong := "000000"
	if code == wrong {
		wrong = "111111"
	}
	a.fCode.Set(wrong)
	a.doPair()
	waitFor(t, "bad code error", func() bool { return !a.busy.Peek() && a.errOpen.Peek() })
	if info := a.errSig.Peek(); info == nil || info.Title != "配对码不正确" {
		t.Fatalf("bad code dialog = %+v", info)
	}
	if a.client() != nil {
		t.Fatal("bad code left a client")
	}

	// Correct code pairs and consumes it.
	a.fCode.Set(code)
	a.doPair()
	waitFor(t, "paired", func() bool { return a.client() != nil && a.screen.Peek() == "sessions" })

	// The used code is expired for another phone.
	b := newApp()
	b.fAddr.Set(addr)
	b.fCode.Set(code)
	b.fName.Set("phone 2")
	b.doPair()
	waitFor(t, "expired code error", func() bool { return !b.busy.Peek() && b.errOpen.Peek() })
	if info := b.errSig.Peek(); info == nil || info.Title != "配对码已过期" {
		t.Fatalf("expired code dialog = %+v", info)
	}
	if !strings.Contains(b.status.Peek(), "过期") {
		t.Fatalf("expired status = %q", b.status.Peek())
	}

	// A code that is not 6 digits is refused before connecting.
	c := newApp()
	c.fAddr.Set(addr)
	c.fCode.Set("12")
	c.doPair()
	if !c.errOpen.Peek() || c.errSig.Peek() == nil || c.errSig.Peek().Title != "无法配对" {
		t.Fatalf("short code dialog = %v %+v", c.errOpen.Peek(), c.errSig.Peek())
	}
	if !strings.Contains(c.errSig.Peek().Text, "6 位数字") {
		t.Fatalf("short code message = %q", c.errSig.Peek().Text)
	}
	if c.busy.Peek() || c.client() != nil {
		t.Fatal("short code started a pairing")
	}
}
