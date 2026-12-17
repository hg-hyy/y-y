// The hooks part of the security page: the configured hooks by event and
// command hash, and the confirmation of a hooks.json yy did not sign. The
// command text is never shown, since a hook may carry a secret.
package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"yy/internal/applog"
	"yy/internal/audit"
	"yy/internal/hooks"
)

// hookHashLine is one hook as the page lists it: the event and the short hash
// of its command.
func hookHashLine(event, command string) string {
	return event + "  command sha256:" + hooks.CommandHash(command)
}

// hookHashLines lists the configured hooks in a fixed event order.
func hookHashLines(c hooks.Config) []string {
	var out []string
	for _, h := range []struct{ event, command string }{
		{"on_session_start", c.OnSessionStart},
		{"pre_bash", c.PreBash},
		{"post_bash", c.PostBash},
		{"post_turn", c.PostTurn},
	} {
		if h.command != "" {
			out = append(out, hookHashLine(h.event, h.command))
		}
	}
	return out
}

// settingsHooks lists the hooks by command hash and asks the person to confirm
// a hooks.json that yy did not sign before its hooks can run.
func (a *app) settingsHooks() {
	ui.Text(tr("Hooks", "Hooks")).Style(s.FontSize(12), s.TextColor(fgMuted))
	ui.Text(tr("Hooks run shell commands on lifecycle events. hooks.json is signed by yy; a file changed outside yy does not run until you confirm its command hashes here.",
		"Hooks 在生命周期事件上运行 shell 命令。hooks.json 由 yy 签名；在 yy 之外改动的文件不会运行，直到你在此确认其命令哈希。")).
		Style(s.FontSize(11.5), s.TextColor(fgFaint))
	ui.Dynamic(func() {
		_ = a.hooksRev.Get()
		if pending, ok := hooks.Pending(); ok {
			ui.Text(tr("hooks.json was changed outside yy and its hooks are not running. Confirm these hashes to let them run:",
				"hooks.json 在 yy 之外被改动，其中的 hooks 目前不会运行。确认以下哈希后才会运行：")).
				Style(s.FontSize(11.5), s.TextColor(fgDanger))
			for _, line := range hookHashLines(pending) {
				ui.Text(line).Style(s.FontSize(11), s.TextColor(fgMuted), s.MaxLines(1))
			}
			ui.Button(tr("Confirm hooks", "确认 hooks")).OnClick(a.confirmHooks)
			return
		}
		lines := hookHashLines(a.cfg.Hooks)
		if len(lines) == 0 {
			ui.Text(tr("No hooks configured.", "未配置 hooks。")).Style(s.FontSize(11.5), s.TextColor(fgFaint))
			return
		}
		for _, line := range lines {
			ui.Text(line).Style(s.FontSize(11), s.TextColor(fgMuted), s.MaxLines(1))
		}
	})
}

// confirmHooks signs the hooks.json the person just saw, updates the running
// hooks and records the confirmation with the command hashes.
func (a *app) confirmHooks() {
	if err := hooks.Confirm(); err != nil {
		applog.Printf("hooks.json not confirmed: %v", err)
		if a.c != nil {
			a.c.Toast(tr("Could not confirm the hooks: ", "无法确认 hooks：") + err.Error())
		}
		return
	}
	c := hooks.Load()
	a.cfg.Hooks = c
	a.hooksRev.Set(a.hooksRev.Get() + 1)
	detail := "hooks confirmed"
	for _, line := range hookHashLines(c) {
		detail += "; " + line
	}
	a.auditCurrent(audit.TypeHook, "", "confirmed", detail)
	if a.c != nil {
		a.c.Toast(tr("Hooks confirmed.", "已确认 hooks。"))
	}
}

// settingsTrust lists the trusted folders with their state.
func (a *app) settingsTrust() {
	ui.Text(tr("Trusted folders", "信任目录")).Style(s.FontSize(12), s.TextColor(fgMuted))
	if a.projects == nil || len(a.projects.Peek()) == 0 {
		ui.Text(tr("No folders added yet.", "还没有添加文件夹。")).Style(s.FontSize(11.5), s.TextColor(fgFaint))
		return
	}
	for _, p := range a.projects.Peek() {
		ui.Text("· "+p.title()+": "+p.path+" ("+trustStatus(p)+")").
			Style(s.FontSize(11.5), s.TextColor(fgMuted), s.MaxLines(1))
	}
}

// trustStatus says whether a project folder is trusted.
func trustStatus(p *project) string {
	if !p.trustAsked {
		return tr("not asked yet", "尚未询问")
	}
	if p.trusted {
		return tr("trusted", "已信任")
	}
	return tr("not trusted", "未信任")
}
