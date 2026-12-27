package app

import (
	"net"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"yy/internal/platform"
	"yy/internal/remote"
)

// remoteForm holds the remote card's live pairing values: whether the server
// is running, and its pairing code, remaining validity, certificate
// fingerprint and pairing URL, each in its own row of the card.
type remoteForm struct {
	running            *ui.Signal[bool]
	code, ttl, fp, url *ui.Signal[string]
	// qr is the pairing URL as a QR bitmap for the phone to scan (nil when
	// the server is not running).
	qr *ui.Signal[*ui.Bitmap]
	// relay is the relay host connection's state line (empty when no relay
	// is configured).
	relay *ui.Signal[string]
}

func newRemoteForm() remoteForm {
	return remoteForm{
		running: ui.NewSignal(false),
		code:    ui.NewSignal(""),
		ttl:     ui.NewSignal(""),
		fp:      ui.NewSignal(""),
		url:     ui.NewSignal(""),
		qr:      ui.NewSignal[*ui.Bitmap](nil),
		relay:   ui.NewSignal(""),
	}
}

// settingsRemote is the remote-control card on the security page's trust and
// records group: the switch (off by default), the listen address, the one
// workspace remote chats and tools are limited to, the approval timeout, the
// keep-awake switch, then — while the server runs — three-column cards for
// the pairing code (with Regenerate on the right), the certificate
// fingerprint and pairing URL (each with Copy on the right) and the firewall
// rule (button with its scope note), followed by the paired devices.
func (a *app) settingsRemote() {
	settingsCard(tr("Remote access", "远程接管"), func() {
		settingsToggleRow(tr("Enable remote access", "启用远程接管"), a.fRemoteOn)
		ui.Text(tr("Off by default. A non-loopback address needs a certificate; a self-signed one is generated under ~/.yy/remote when none is given.",
			"默认关闭。非环回地址必须带证书；不填证书时在 ~/.yy/remote 自动生成自签证书。")).
			Style(s.FontSize(11.5), s.TextColor(fgFaint))
		a.modelText(tr("Listen address", "监听地址"), tr("host:port · default 0.0.0.0:8765 (phones on the LAN can connect)", "主机:端口 · 默认 0.0.0.0:8765（同一局域网的手机可直连）"), a.fRemoteListen, defaultRemoteListen, false)
		ui.Dynamic(func() {
			listen := strings.TrimSpace(a.fRemoteListen.Get())
			if listen == "" {
				listen = defaultRemoteListen
			}
			if remote.IsLoopbackListen(listen) && strings.TrimSpace(a.fRemoteRelayURL.Get()) == "" {
				ui.Text(tr("Loopback only: a phone cannot reach 127.0.0.1; set the listen address to 0.0.0.0:8765 or this computer's LAN IP.",
					"仅监听本机回环：手机无法连接 127.0.0.1；请把监听地址改为 0.0.0.0:8765 或本机局域网 IP。")).
					Style(s.FontSize(11.5), s.TextColor(fgDanger))
			}
		})
		a.modelText(tr("Remote workspace", "远程工作区"), tr("empty: default workspace ~/.yy/workspace", "留空：默认工作区 ~/.yy/workspace"), a.fRemoteWorkspace, tr("default workspace", "默认工作区"), false)
		a.modelText(tr("TLS certificate (PEM)", "TLS 证书（PEM）"), tr("empty: self-signed certificate under ~/.yy/remote", "留空：在 ~/.yy/remote 自动生成自签证书"), a.fRemoteTLSCert, tr("auto self-signed", "自动自签"), false)
		a.modelText(tr("TLS private key (PEM)", "TLS 私钥（PEM）"), tr("the key that matches the certificate", "与证书配对的私钥"), a.fRemoteTLSKey, tr("auto self-signed", "自动自签"), false)
		a.modelText(tr("Relay URL", "中继地址"), tr("optional: https://relay.example.com — lets phones on another network reach this computer through the relay", "可选：https://relay.example.com —— 外网手机通过中继连到这台电脑"), a.fRemoteRelayURL, "https://relay.example.com", false)
		a.modelText(tr("Relay token", "中继令牌"), tr("optional: the relay's shared RELAY_TOKEN, kept sealed in auth.json", "可选：中继的共享 RELAY_TOKEN，密封保存在 auth.json"), a.fRemoteRelayToken, tr("none", "无"), true)
		if addrs := localIPv4s(); len(addrs) > 0 {
			ui.Text(tr("This computer's addresses: ", "本机地址：")+strings.Join(addrs, ", ")+tr(" — 0.0.0.0 listens on all of them and the pairing URL carries a LAN address; you can also type one of them.", " —— 监听 0.0.0.0 时二维码使用其中一个局域网地址；也可以直接填入其中一个。")).
				Style(s.FontSize(11.5), s.TextColor(fgFaint))
		}
		a.modelText(tr("Approval timeout (s)", "审批超时（秒）"), tr("60-900, 0 waits until answered · default 300", "60–900，0 为一直等待 · 默认 300"), a.fRemoteTimeout, "300", false)
		settingsToggleRow(tr("Keep the computer awake while remote", "远程期间阻止休眠"), a.fRemoteKeepAwake)
		ui.Dynamic(func() {
			if txt := a.remoteInfo.Get(); txt != "" {
				ui.Text(txt).Style(s.FontSize(11.5), s.TextColor(fgMuted))
			}
		})
		ui.Dynamic(func() {
			if txt := a.remoteUI.relay.Get(); txt != "" {
				ui.Text(txt).Style(s.FontSize(11.5), s.TextColor(fgMuted))
			}
		})
		ui.DynamicOn(a.remoteUI.running.Get, func(on bool) {
			if !on {
				ui.Show(a.fRemoteOn, func() {
					ui.Text(tr("Save to start the server.", "保存后开始监听。")).Style(s.FontSize(11.5), s.TextColor(fgFaint))
				}, nil)
				return
			}
			// Row 1: Pairing code | code and validity | Regenerate.
			remoteRowCard(tr("Pairing code", "配对码"), func() {
				ui.Text(func() string { return a.remoteUI.code.Get() }).Style(s.FontSize(17), s.FontWeight(s.Bold), s.TextColor(fgText))
				ui.Text(func() string { return a.remoteUI.ttl.Get() }).Style(s.FontSize(11.5), s.TextColor(fgFaint))
			}, func() {
				ui.Button(tr("New pairing code", "重新生成配对码")).OnClick(a.regenerateRemoteCode)
			})
			// The pairing URL as a QR code: the phone scans it to pair.
			ui.Dynamic(func() {
				bmp := a.remoteUI.qr.Get()
				if bmp == nil {
					return
				}
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(14), s.Padding(10), s.Radius(10),
					s.Background(bgCard), s.BorderWidth(1), s.BorderColor(fgLine)).Children(func() {
					ui.Image(bmp).Style(s.Width(148), s.Height(148), s.Radius(8))
					ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
						ui.Text(tr("Scan to pair", "扫码配对")).Style(s.FontSize(12.5), s.FontWeight(s.Medium), s.TextColor(fgText))
						ui.Text(tr("Open yy Remote on the phone and scan this code. It carries the pairing URL, the certificate fingerprint and the relay. Generate a new code after it expires or a device pairs.",
							"在手机端打开 yy 远程，扫描此码即可配对。二维码包含配对地址、证书指纹与中继信息；过期或配对成功后请点『重新生成配对码』。")).
							Style(s.FontSize(11), s.TextColor(fgFaint))
					})
				})
			})
			// Row 2: Certificate | fingerprint | Copy.
			remoteRowCard(tr("Certificate", "证书指纹"), func() {
				ui.Text(func() string { return a.remoteUI.fp.Get() }).Style(s.FontSize(11), s.Font("monospace"),
					s.TextColor(fgText), s.MinWidth(0), s.Shrink(1))
			}, func() {
				ui.Button(tr("Copy", "复制")).Disabled(func() bool { return a.remoteUI.fp.Get() == "" }).
					OnClick(func() {
						a.copyRemoteText(tr("the certificate fingerprint", "证书指纹"), a.remoteUI.fp.Peek())
					})
			})
			// Row 3: Pairing URL | URL | Copy.
			remoteRowCard(tr("Pairing URL", "配对地址"), func() {
				ui.Text(func() string { return a.remoteUI.url.Get() }).Style(s.FontSize(11), s.Font("monospace"),
					s.TextColor(fgMuted), s.MinWidth(0), s.Shrink(1))
			}, func() {
				ui.Button(tr("Copy", "复制")).Disabled(func() bool { return a.remoteUI.url.Get() == "" }).
					OnClick(func() {
						a.copyRemoteText(tr("the pairing URL", "配对地址"), a.remoteUI.url.Peek())
					})
			})
			// Row 4: Firewall | Allow button | scope note.
			remoteRowCard(tr("Firewall", "防火墙配置"), func() {
				ui.Button(tr("Allow through Windows Firewall", "放行 Windows 防火墙")).OnClick(a.addRemoteFirewallRule)
			}, func() {
				ui.Text(tr("private profile, local subnet only; needs an elevated yy", "仅专用网络、仅本地子网；需要管理员权限")).
					Style(s.FontSize(11), s.TextColor(fgFaint), s.MaxWidth(190), s.TextAlign(s.End))
			})
			ui.Dynamic(func() {
				for _, d := range a.remoteDevices.Get() {
					a.remoteDeviceRow(d)
				}
			})
		})
	})
}

// remoteRowCard is one three-column line of the remote card: the label on
// the left, the content in the middle, and the action or note on the right.
func remoteRowCard(label string, middle func(), right func()) {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10), s.Padding(8, 10), s.Radius(10),
		s.Background(bgCard), s.BorderWidth(1), s.BorderColor(fgLine)).Children(func() {
		ui.Text(label).Style(s.FontSize(12), s.TextColor(fgMuted), s.Width(76), s.NoShrink(true))
		ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.Gap(6)).Children(middle)
		if right != nil {
			right()
		}
	})
}

// copyRemoteText puts one of the remote card's values on the clipboard and
// says what was copied.
func (a *app) copyRemoteText(what, text string) {
	if a.c == nil || strings.TrimSpace(text) == "" {
		return
	}
	a.c.WriteClipboard(text)
	a.c.Toast(tr("Copied ", "已复制") + what)
}

// remoteDeviceRow shows one paired device: its name and id, a remove button
// and switches for the two scopes that are off by default (write and
// desktop). Read and chat are always on for a paired device.
func (a *app) remoteDeviceRow(d remote.Device) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(5), s.Padding(8, 10), s.Radius(10),
		s.Background(bgCard), s.BorderWidth(1), s.BorderColor(fgLine)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Text(d.Name).Style(s.FontSize(12.5), s.FontWeight(s.Medium), s.TextColor(fgText),
				s.MaxLines(1), s.MinWidth(0), s.Shrink(1))
			ui.Text(d.ID).Style(s.FontSize(11), s.TextColor(fgFaint), s.NoShrink(true))
			ui.Spacer()
			ui.Button(tr("Remove", "移除")).OnClick(func() { a.revokeRemoteDevice(d.ID) })
		})
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
			for _, sc := range []struct{ key, en, zh string }{
				{remote.ScopeWrite, "Write", "写入"},
				{remote.ScopeDesktop, "Desktop control", "桌面控制"},
			} {
				sc := sc
				on := remote.HasScope(d.Scopes, sc.key)
				label := tr(sc.en, sc.zh)
				if on {
					label += tr(": on", "：开")
				} else {
					label += tr(": off", "：关")
				}
				ui.Button(label).OnClick(func() { a.toggleRemoteScope(d, sc.key) })
			}
		})
	})
}

// toggleRemoteScope flips one device's write or desktop scope and refreshes
// the card. The change takes effect on the device's next request.
func (a *app) toggleRemoteScope(d remote.Device, scope string) {
	srv := a.remoteServer()
	if srv == nil {
		return
	}
	next := make([]string, 0, len(d.Scopes)+1)
	for _, sc := range d.Scopes {
		if sc != scope {
			next = append(next, sc)
		}
	}
	if !remote.HasScope(d.Scopes, scope) {
		next = append(next, scope)
	}
	if _, err := srv.SetScopes(d.ID, next); err != nil {
		a.c.Toast(tr("Could not save device settings: ", "保存设备设置失败：") + err.Error())
	}
	a.refreshRemoteInfo()
}

// revokeRemoteDevice removes a paired device: its token answers 401 from the
// next request on and its streams close.
func (a *app) revokeRemoteDevice(id string) {
	srv := a.remoteServer()
	if srv == nil {
		return
	}
	if _, err := srv.Revoke(id); err != nil {
		a.c.Toast(tr("Could not remove the device: ", "移除设备失败：") + err.Error())
	}
	a.refreshRemoteInfo()
}

// regenerateRemoteCode mints a new pairing code and clears a lockout.
func (a *app) regenerateRemoteCode() {
	srv := a.remoteServer()
	if srv == nil {
		return
	}
	srv.RegeneratePairingCode()
	a.refreshRemoteInfo()
}

// localIPv4s lists this computer's non-loopback IPv4 addresses, so the card
// can show which addresses the listen field may name (a machine often has
// several adapters).
func localIPv4s() []string {
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil
	}
	var out []string
	for _, ifc := range ifaces {
		if ifc.Flags&net.FlagUp == 0 || ifc.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := ifc.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			ip, _, err := net.ParseCIDR(a.String())
			if err != nil || ip == nil || ip.IsLoopback() || ip.To4() == nil {
				continue
			}
			out = append(out, ip.String())
		}
	}
	return out
}

// remoteListenPort is the port of the listen field (8765 when unset or
// unparseable), used for the firewall rule.
func (a *app) remoteListenPort() int {
	listen := strings.TrimSpace(a.fRemoteListen.Peek())
	if listen == "" {
		listen = defaultRemoteListen
	}
	if _, p, err := net.SplitHostPort(listen); err == nil {
		if n, err := strconv.Atoi(p); err == nil && n > 0 && n < 65536 {
			return n
		}
	}
	return 8765
}

// addRemoteFirewallRule adds the inbound rule for the remote port (private
// profile, local subnet only). Without elevation netsh fails; the toast then
// shows the command to run by hand.
func (a *app) addRemoteFirewallRule() {
	port := a.remoteListenPort()
	if err := platform.AddFirewallRule(port); err != nil {
		msg := tr("Could not add the firewall rule (run yy as administrator, or run this by hand): ", "无法添加防火墙规则（请以管理员身份运行 yy，或手动执行）：") +
			platform.FirewallRuleCommand(port)
		if a.c != nil {
			a.c.Toast(msg)
		}
		return
	}
	if a.c != nil {
		a.c.Toast(tr("Firewall rule added: private networks, local subnet only.", "已添加防火墙规则：仅专用网络、仅本地子网。"))
	}
}
