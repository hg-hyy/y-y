// The SSH terminal of the right panel: the same terminal view as the local
// shell, connected to another machine through the ssh package. It is the
// person's own session: interactive, with a PTY and resizing, authenticated
// by keys or ssh-agent and checked against known_hosts.
package app

import (
	"context"
	"strings"
	"time"

	"github.com/egoist/mygo/plugins/terminal"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"yy/internal/applog"
	"yy/internal/tools"
)

// sshConnectTimeout bounds connecting and opening the remote shell, so a host
// that accepts the connection and then stops answering does not leave the
// panel stuck on "Connecting…".
const sshConnectTimeout = 30 * time.Second

// sshDialog asks for the host (and an optional identity file) of an SSH
// terminal.
func (a *app) sshDialog() {
	ui.Dialog(a.sshOpen, func(panel ui.Element) {
		panel.Style(s.Width(420), s.Padding(20), s.Gap(12), s.Background(bgCard), s.Radius(16),
			s.BorderWidth(1), s.BorderColor(fgBorder))
		ui.Text(tr("Open an SSH terminal", "打开 SSH 终端")).Style(s.FontSize(15), s.FontWeight(s.Semibold), s.TextColor(fgText))
		a.textField(tr("Host (user@host, host:port or an SSH config alias)", "主机（user@host、host:port 或 ~/.ssh/config 别名）"),
			a.sshHost, "user@example.com", false)
		a.textField(tr("Identity file (optional)", "私钥文件（可选）"), a.sshIdentity, "~/.ssh/id_ed25519", false)
		ui.Text(tr("Keys or ssh-agent are used; the host key is checked against known_hosts. The terminal is yours: it is not a model tool and does not go through approval.", "使用密钥或 ssh-agent，主机密钥按 known_hosts 校验。终端由你操作：它不是模型工具，不经过审批。")).
			Style(s.FontSize(11.5), s.TextColor(fgFaint), s.MaxLines(4))
		ui.Row().Style(s.Justify(s.End), s.Gap(8), s.PaddingTop(2)).Children(func() {
			ui.Button(tr("Cancel", "取消")).OnClick(func() { a.sshOpen.Set(false) })
			ui.PrimaryButton(tr("Connect", "连接")).OnClick(a.connectSSH)
		})
	})
}

// connectSSH opens the connection off the main thread, then puts the SSH
// terminal on show. A failure is reported in the terminal panel and as a
// toast instead of opening an empty tab.
func (a *app) connectSSH() {
	host := strings.TrimSpace(a.sshHost.Peek())
	identity := strings.TrimSpace(a.sshIdentity.Peek())
	if host == "" {
		a.termNote.Set(tr("Enter a host first: user@host or an SSH config alias.", "请先填写主机：user@host 或 ~/.ssh/config 别名。"))
		return
	}
	// Keep what was typed before connecting, so the next dialog starts with
	// it and a failed attempt can be corrected without retyping.
	a.rememberSSH(host, identity)
	a.sshOpen.Set(false)
	a.termNote.Set(tr("Connecting to ", "正在连接 ") + host + "…")
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), sshConnectTimeout)
		defer cancel()
		conn, err := tools.OpenSSHTerminal(ctx, host, identity, 100, 30)
		if err != nil {
			msg := err.Error()
			a.post(func() {
				a.termNote.Set(tr("SSH connection failed: ", "SSH 连接失败：") + msg)
				if a.c != nil {
					a.c.Toast(tr("SSH connection failed", "SSH 连接失败"))
				}
			})
			return
		}
		a.post(func() { a.startSSHTab(conn, host) })
	}()
}

// startSSHTab puts a connected remote shell in its own terminal tab.
func (a *app) startSSHTab(conn *tools.SSHTerminal, target string) {
	a.termSeq++
	name := target
	if addr := conn.Addr(); addr != "" {
		name = addr
	}
	tab := &terminalTab{
		id:    a.termSeq,
		dir:   name,
		title: ui.NewSignal(name),
		dead:  ui.NewSignal(false),
	}
	term, err := terminal.New(terminal.Options{
		Conn: conn,
		Font: terminalFont(),
		OnTitle: func(title string) {
			title = strings.Join(strings.Fields(title), " ")
			if title == "" {
				return
			}
			a.post(func() { tab.title.Set(title) })
		},
		OnExit: func(code int) {
			a.post(func() {
				tab.exitCode = code
				tab.dead.Set(true)
			})
		},
	})
	if err != nil {
		_ = conn.Close()
		a.termNote.Set(tr("The SSH terminal could not start: ", "SSH 终端无法启动：") + err.Error())
		return
	}
	tab.term = term
	a.terms.Update(func(ts []*terminalTab) []*terminalTab { return append(ts, tab) })
	a.focusTerm = tab.id
	a.termSel.Set(tab.id)
	a.termNote.Set("")
	a.panel.Set(true)
	a.panelTab.Set(tabTerm)
}

// rememberSSH keeps the host and identity in config.json, so the next SSH
// terminal dialog opens with them filled in.
func (a *app) rememberSSH(host, identity string) {
	if a.cfg.SSH.Host == host && a.cfg.SSH.Identity == identity {
		return
	}
	a.cfgMu.Lock()
	a.cfg.SSH = sshTerminalConfig{Host: host, Identity: identity}
	a.cfgMu.Unlock()
	if err := a.cfg.save(); err != nil {
		applog.Printf("SSH settings not saved: %v", err)
		if a.c != nil {
			a.c.Toast(tr("Could not save the SSH settings: ", "无法保存 SSH 设置：") + err.Error())
		}
	}
}

// openSSHTerminalDialog shows the SSH host dialog from the terminal panel,
// with the last host and identity filled in.
func (a *app) openSSHTerminalDialog() {
	a.sshHost.Set(a.cfg.SSH.Host)
	a.sshIdentity.Set(a.cfg.SSH.Identity)
	a.sshOpen.Set(true)
}
