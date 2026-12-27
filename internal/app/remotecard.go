package app

import (
	"time"

	"github.com/egoist/mygo/ui"

	"yy/internal/applog"
	"yy/internal/remote"
)

// remoteChanged refreshes the settings card after a device is paired,
// revoked or has its scopes changed (the callback comes from a server
// goroutine, so the window update is posted).
func (a *app) remoteChanged() {
	if a.c != nil {
		a.post(a.refreshRemoteInfo)
		return
	}
	a.refreshRemoteInfo()
}

// remoteFailed reports why the remote server did not start and shows it on
// the settings card.
func (a *app) remoteFailed(err error) {
	applog.Printf("remote server not started: %v", err)
	a.remoteCardMu.Lock()
	a.clearRemotePairing()
	a.setRemoteInfo(tr("Remote access could not start: ", "远程接管无法启动：")+err.Error(), nil)
	a.remoteCardMu.Unlock()
	if a.c != nil {
		a.c.Toast(tr("Remote access could not start: ", "远程接管无法启动：") + err.Error())
	}
}

// setRemoteInfo writes the card's message and device list; the caller holds
// remoteCardMu.
func (a *app) setRemoteInfo(text string, devices []remote.Device) {
	if a.remoteInfo != nil {
		a.remoteInfo.Set(text)
	}
	if a.remoteDevices != nil {
		a.remoteDevices.Set(devices)
	}
}

// clearRemotePairing blanks the card's pairing rows (the server is not
// running); the caller holds remoteCardMu.
func (a *app) clearRemotePairing() {
	if a.remoteUI.running == nil {
		return
	}
	a.remoteUI.running.Set(false)
	a.remoteUI.code.Set("")
	a.remoteUI.ttl.Set("")
	a.remoteUI.fp.Set("")
	a.remoteUI.url.Set("")
	a.remoteUI.qr.Set(nil)
	a.remoteUI.relay.Set("")
}

// remoteCardView is a locked copy of the card's live values, for tests and
// headless callers that read them while a server or relay goroutine may
// refresh the card.
type remoteCardView struct {
	running                         bool
	code, ttl, fp, url, relay, info string
	qr                              *ui.Bitmap
	devices                         []remote.Device
}

// remoteCard reads the card's values under remoteCardMu.
func (a *app) remoteCard() remoteCardView {
	a.remoteCardMu.Lock()
	defer a.remoteCardMu.Unlock()
	v := remoteCardView{
		running: a.remoteUI.running.Peek(),
		code:    a.remoteUI.code.Peek(),
		ttl:     a.remoteUI.ttl.Peek(),
		fp:      a.remoteUI.fp.Peek(),
		url:     a.remoteUI.url.Peek(),
		qr:      a.remoteUI.qr.Peek(),
		relay:   a.remoteUI.relay.Peek(),
	}
	if a.remoteInfo != nil {
		v.info = a.remoteInfo.Peek()
	}
	if a.remoteDevices != nil {
		v.devices = a.remoteDevices.Peek()
	}
	return v
}

// refreshRemoteInfo updates the settings card's pairing code, validity,
// fingerprint, URL and device list from the running server. It holds
// remoteCardMu so the relay and server callbacks cannot write the card
// beside the caller.
func (a *app) refreshRemoteInfo() {
	a.remoteCardMu.Lock()
	defer a.remoteCardMu.Unlock()
	a.refreshRemoteInfoLocked()
}

func (a *app) refreshRemoteInfoLocked() {
	srv := a.remoteServer()
	if srv == nil {
		a.clearRemotePairing()
		a.setRemoteInfo("", nil)
		return
	}
	code, expires, url := srv.PairingInfo()
	secs := int(time.Until(expires).Seconds())
	if secs < 0 {
		secs = 0
	}
	a.remoteUI.running.Set(true)
	a.remoteUI.code.Set(code)
	a.remoteUI.ttl.Set(tr("valid for ", "有效期 ") + itoa(secs) + tr(" s", " 秒"))
	a.remoteUI.fp.Set(srv.Fingerprint())
	a.remoteUI.url.Set(url)
	if a.remoteUI.qr != nil {
		a.remoteUI.qr.Set(pairQRCode(url))
	}
	if relay := a.remoteRelayHost(); relay != nil {
		state, detail := relay.State()
		txt := tr("Relay: ", "中继：") + state
		if detail != "" {
			txt += " — " + detail
		}
		txt += tr(" · host key ", " · 主机密钥 ") + relay.KeyHash()
		if n := relay.ActiveStreams(); n > 0 {
			txt += tr(" · streams ", " · 连接 ") + itoa(n)
		}
		a.remoteUI.relay.Set(txt)
	} else {
		a.remoteUI.relay.Set("")
	}
	info := ""
	if srv.Tampered() {
		info = tr("devices.json failed its signature check: every device was ignored.", "devices.json 签名校验失败：已忽略全部已配对设备。")
	}
	a.setRemoteInfo(info, srv.Devices())
}
