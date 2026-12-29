package main

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"errors"
	"os"
	"strings"
	"time"

	"yy/internal/remoteclient"
)

// connectSaved reconnects with the saved device when there is one; it
// returns false when the app has to show the pairing screen.
func (a *app) connectSaved() bool {
	if a.save.Token == "" || a.save.BaseURL == "" || a.save.DeviceID == "" {
		return false
	}
	c, err := remoteclient.New(remoteclient.Options{
		BaseURL:      a.save.BaseURL,
		Fingerprint:  a.save.Fingerprint,
		DeviceID:     a.save.DeviceID,
		Token:        a.save.Token,
		RelayURL:     a.save.RelayURL,
		RelayHostKey: a.save.RelayHostKey,
		RelayToken:   a.save.RelayToken,
	})
	if err != nil {
		a.status.Set("无法使用已保存的连接：" + a.friendlyErrText(err) + " 请检查桌面地址或重新配对。")
		return false
	}
	a.setClient(c)
	a.fAddr.Set(a.save.BaseURL)
	a.fpLabel.Set(a.save.Fingerprint)
	name := a.save.Name
	if name == "" {
		name = "我的手机"
	}
	a.fName.Set(name)
	a.deviceLine.Set(name + " · " + a.save.DeviceID)
	a.screen.Set("sessions")
	a.refreshSessions()
	return true
}

// clearPair forgets the paired device and returns to the pairing screen. The
// address, key, relay route and appearance stay in the form so pairing again
// keeps the same device and the same route.
func (a *app) clearPair(msg string) {
	a.stopFollow()
	a.bumpGen()
	a.releaseKeep()
	a.stopScan()
	a.closeOverlays()
	a.setClient(nil)
	a.pendingSid = ""
	a.save = savedState{
		Fingerprint:  a.save.Fingerprint,
		BaseURL:      a.save.BaseURL,
		Key:          a.save.Key,
		RelayURL:     a.save.RelayURL,
		RelayHostKey: a.save.RelayHostKey,
		RelayToken:   a.save.RelayToken,
		Theme:        a.save.Theme,
	}
	if p := stateFile(); p != "" {
		_ = os.Remove(p)
	}
	a.sessions.Set(nil)
	a.ap.Set(nil)
	a.ask.Set(nil)
	a.shot.Set(nil)
	a.shotNote.Set("")
	a.turnBusy.Set(false)
	a.turnID.Set("")
	a.streaming = false
	a.pendingUserEcho = ""
	a.screen.Set("pair")
	a.status.Set(msg)
}

// pairPinFor is the certificate fingerprint to pin while pairing with addr:
// one carried by a scanned or pasted link, or the saved desktop's own
// fingerprint when the address is unchanged.
func (a *app) pairPinFor(addr string) string {
	if a.pinFP != "" {
		return a.pinFP
	}
	if a.save.Fingerprint == "" || a.save.BaseURL == "" {
		return ""
	}
	nb, e1 := remoteclient.NormalizeBase(addr)
	sb, e2 := remoteclient.NormalizeBase(a.save.BaseURL)
	if e1 == nil && e2 == nil && strings.EqualFold(nb, sb) {
		return a.save.Fingerprint
	}
	return ""
}

// pairFailed shows why pairing did not complete and what to do next.
func (a *app) pairFailed(err error) {
	msg := a.friendlyErrText(err)
	a.status.Set(msg)
	title := "配对失败"
	switch {
	case errors.Is(err, remoteclient.ErrPairExpired):
		title = "配对码已过期"
	case errors.Is(err, remoteclient.ErrPairBadCode):
		title = "配对码不正确"
	case errors.Is(err, remoteclient.ErrPairLocked):
		title = "配对已锁定"
	case errors.Is(err, remoteclient.ErrPairBusy):
		title = "另一台手机正在配对"
	}
	a.showErr(title, msg, errAction{Label: "知道了"})
}

// doPair pairs with the desktop using the form and moves to the chat list.
func (a *app) doPair() {
	if a.busy.Peek() {
		return
	}
	addr := strings.TrimSpace(a.fAddr.Peek())
	code := strings.TrimSpace(a.fCode.Peek())
	name := strings.TrimSpace(a.fName.Peek())
	relayURL := strings.TrimSpace(a.fRelayURL.Peek())
	relayHostKey := strings.TrimSpace(a.fRelayHostKey.Peek())
	relayToken := strings.TrimSpace(a.fRelayToken.Peek())
	if addr == "" {
		a.showErr("无法配对", "请填写桌面地址，例如 192.168.1.3:8765，或点「扫码连接」扫描桌面端的二维码。", errAction{Label: "知道了"})
		a.status.Set("请填写桌面地址，例如 192.168.1.3:8765")
		return
	}
	if len(code) != 6 {
		a.showErr("无法配对", "配对码是 6 位数字，显示在桌面端「远程接管」卡片上；也可以直接扫描卡片上的二维码。", errAction{Label: "知道了"})
		a.status.Set("配对码是 6 位数字，显示在桌面端「远程接管」卡片上")
		return
	}
	if name == "" {
		name = "我的手机"
	}
	pin := a.pairPinFor(addr)
	a.pinFP = ""
	key := savedKey(a.save.Key)
	a.closeErr()
	a.busy.Set(true)
	a.status.Set("正在连接桌面…")
	go func() {
		c, err := remoteclient.New(remoteclient.Options{
			BaseURL:      addr,
			Fingerprint:  pin,
			Key:          key,
			RelayURL:     relayURL,
			RelayHostKey: relayHostKey,
			RelayToken:   relayToken,
		})
		if err != nil {
			a.post(func() {
				a.busy.Set(false)
				a.pairFailed(err)
			})
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
		defer cancel()
		ver, err := c.Health(ctx)
		if err != nil {
			a.post(func() {
				a.busy.Set(false)
				a.pairFailed(err)
			})
			return
		}
		res, err := c.Pair(ctx, code, name, "android")
		if err != nil {
			a.post(func() {
				a.busy.Set(false)
				a.pairFailed(err)
			})
			return
		}
		// The desktop may answer with a relay route: keep what it sent.
		keepRelay, keepHost := res.RelayURL, res.HostKey
		if keepRelay == "" {
			keepRelay, keepHost = relayURL, relayHostKey
		}
		a.post(func() {
			a.setClient(c)
			key := ""
			if priv := c.PrivateKey(); len(priv) == ed25519.PrivateKeySize {
				key = base64.StdEncoding.EncodeToString(priv.Seed())
			}
			fp := res.Fingerprint
			if fp == "" {
				fp = c.ServerFingerprint()
			}
			a.save = savedState{
				BaseURL:      c.BaseURL(),
				DeviceID:     res.DeviceID,
				Token:        res.Token,
				Fingerprint:  fp,
				Name:         name,
				Key:          key,
				RelayURL:     keepRelay,
				RelayHostKey: keepHost,
				RelayToken:   relayToken,
				Theme:        a.save.Theme,
			}
			a.persistState()
			a.fAddr.Set(a.save.BaseURL)
			a.fRelayURL.Set(keepRelay)
			a.fRelayHostKey.Set(keepHost)
			a.busy.Set(false)
			a.fCode.Set("")
			a.fpLabel.Set(fp)
			a.deviceLine.Set(name + " · " + res.DeviceID)
			via := ""
			if keepRelay != "" {
				via = "（中继 " + keepRelay + "）"
			}
			a.status.Set("已连接 yy " + ver + via + "；证书指纹 " + fp)
			a.screen.Set("sessions")
			a.refreshSessions()
		})
	}()
}

// reconnectForm leaves the current connection (keeping the saved device
// credentials in the form) so the person can change the desktop address, or
// pair again with a fresh code.
func (a *app) reconnectForm() {
	if a.busy.Peek() {
		return
	}
	a.stopFollow()
	a.bumpGen()
	a.releaseKeep()
	a.stopScan()
	a.closeOverlays()
	a.setClient(nil)
	if a.save.BaseURL != "" {
		a.fAddr.Set(a.save.BaseURL)
	}
	if a.save.Fingerprint != "" {
		a.fpLabel.Set(a.save.Fingerprint)
	}
	a.screen.Set("pair")
	a.status.Set("已保留设备凭据：修改桌面地址后点「用已保存的设备重连」，或输入桌面端的新配对码重新配对。")
}

// reconnectWithForm rebuilds the connection to the (possibly changed) address
// with the saved device credentials, without pairing again. It returns to the
// chat list through the same path connectSaved uses.
func (a *app) reconnectWithForm() {
	if a.busy.Peek() {
		return
	}
	if a.save.Token == "" || a.save.DeviceID == "" {
		a.doPair()
		return
	}
	addr := strings.TrimSpace(a.fAddr.Peek())
	if addr == "" {
		a.showErr("无法重连", "请填写桌面地址，例如 192.168.1.3:8765。", errAction{Label: "知道了"})
		return
	}
	pin := strings.TrimSpace(a.fpLabel.Peek())
	if pin == "" {
		pin = a.save.Fingerprint
	}
	relayURL := strings.TrimSpace(a.fRelayURL.Peek())
	relayHostKey := strings.TrimSpace(a.fRelayHostKey.Peek())
	relayToken := strings.TrimSpace(a.fRelayToken.Peek())
	devID, token, name := a.save.DeviceID, a.save.Token, a.save.Name
	if name == "" {
		name = "我的手机"
	}
	a.closeErr()
	a.busy.Set(true)
	a.status.Set("正在重连桌面…")
	go func() {
		c, err := remoteclient.New(remoteclient.Options{
			BaseURL:      addr,
			Fingerprint:  pin,
			DeviceID:     devID,
			Token:        token,
			RelayURL:     relayURL,
			RelayHostKey: relayHostKey,
			RelayToken:   relayToken,
		})
		if err != nil {
			a.post(func() {
				a.busy.Set(false)
				msg := a.friendlyErrText(err)
				a.status.Set(msg)
				a.showErr("无法重连", msg, errAction{Label: "知道了"})
			})
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		ver, err := c.Health(ctx)
		cancel()
		if err != nil {
			a.post(func() {
				a.busy.Set(false)
				msg := a.friendlyErrText(err)
				a.status.Set(msg)
				a.showErr("无法重连", msg,
					errAction{Label: "重试", Fn: a.reconnectWithForm},
					errAction{Label: "使用新配对码", Fn: func() { a.status.Set("请输入桌面端新的配对码，再点「配对并连接」。") }},
					errAction{Label: "知道了"})
			})
			return
		}
		a.post(func() {
			a.setClient(c)
			a.save.BaseURL = c.BaseURL()
			if fp := c.ServerFingerprint(); fp != "" {
				a.save.Fingerprint = fp
			}
			a.save.RelayURL = relayURL
			a.save.RelayHostKey = relayHostKey
			a.save.RelayToken = relayToken
			if a.save.Name == "" {
				a.save.Name = name
			}
			a.persistState()
			a.fAddr.Set(a.save.BaseURL)
			a.fpLabel.Set(a.save.Fingerprint)
			a.fRelayURL.Set(relayURL)
			a.fRelayHostKey.Set(relayHostKey)
			a.busy.Set(false)
			a.deviceLine.Set(name + " · " + devID)
			via := ""
			if relayURL != "" {
				via = "（中继 " + relayURL + "）"
			}
			a.status.Set("已重连 yy " + ver + via + "；证书指纹 " + a.save.Fingerprint)
			a.screen.Set("sessions")
			a.refreshSessions()
		})
	}()
}

// requestRemove asks before removing this device.
func (a *app) requestRemove() {
	if a.rmBusy.Peek() {
		return
	}
	a.rmOpen.Set(true)
}

// removeSelf revokes this device on the desktop and forgets the pairing.
// When the desktop cannot be reached it offers to remove the pairing on the
// phone alone instead of leaving the button without an effect.
func (a *app) removeSelf() {
	c := a.client()
	if c == nil || a.rmBusy.Peek() {
		return
	}
	a.rmBusy.Set(true)
	a.status.Set("正在移除本设备…")
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		err := c.RevokeSelf(ctx)
		a.post(func() {
			a.rmBusy.Set(false)
			a.rmOpen.Set(false)
			if err == nil || errors.Is(err, remoteclient.ErrUnauthorized) {
				a.closeErr()
				a.clearPair("本设备已移除，请重新配对。")
				return
			}
			msg := a.friendlyErrText(err)
			a.status.Set("无法通知桌面移除本设备：" + msg)
			a.showErr("无法从桌面移除本设备",
				"桌面端没有响应或拒绝了请求：\n"+msg+"\n\n你仍然可以只在本机移除配对；桌面端的设备列表可能还会保留这台手机，可在桌面端「远程接管」里手动移除。",
				errAction{Label: "仅在本机移除", Fn: func() {
					a.clearPair("已在本机移除配对；桌面端设备列表可能仍保留此设备，可在桌面端移除。")
				}},
				errAction{Label: "重试", Fn: a.removeSelf},
				errAction{Label: "取消"})
		})
	}()
}

// removeSelfQuiet is used by tests and internal callers to remove the device
// without the confirmation dialog.
func (a *app) removeSelfQuiet() { a.removeSelf() }

// applyPairLink fills the pairing form from a scanned or pasted link and
// starts pairing.
func (a *app) applyPairLink(raw string) bool {
	link, err := parsePairLink(raw)
	if err != nil {
		a.showErr("无法识别配对二维码", err.Error(), errAction{Label: "知道了"})
		return false
	}
	a.fAddr.Set(link.Addr)
	a.fCode.Set(link.Code)
	if link.Fingerprint != "" {
		a.fpLabel.Set(link.Fingerprint)
		a.pinFP = link.Fingerprint
	}
	if link.RelayURL != "" {
		a.fRelayURL.Set(link.RelayURL)
		a.fRelayHostKey.Set(link.RelayHostKey)
	}
	if a.screen.Peek() != "pair" {
		a.screen.Set("pair")
	}
	a.status.Set("已读取配对信息，正在连接…")
	a.doPair()
	return true
}

// pastePairLink reads a pairing link from the clipboard and pairs with it.
func (a *app) pastePairLink() {
	text := ""
	if a.ctx != nil {
		text = a.ctx.Clipboard().Text()
	}
	if strings.TrimSpace(text) == "" {
		a.showErr("无法粘贴", "剪贴板里没有配对链接。也可以在桌面端「远程接管」卡片上复制配对地址发到手机，再粘贴到这里。", errAction{Label: "知道了"})
		return
	}
	if a.screen.Peek() == "scan" {
		a.stopScan()
	}
	if !a.applyPairLink(text) {
		a.status.Set("剪贴板里的内容不是 yy 的配对链接")
	}
}
