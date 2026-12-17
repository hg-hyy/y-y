package app

import (
	"fmt"
	"strings"

	"yy/internal/applog"
)

// globalShortcut is one key yy claims system-wide: the label the settings
// show it by, the accelerator, and what it does.
type globalShortcut struct {
	en, zh string
	acc    string
	run    func()
}

// shortcutIssue is a system-wide shortcut that could not be registered, so
// the settings page can say which key and why.
type shortcutIssue struct {
	en, zh string
	acc    string
	// duplicate marks a key another yy shortcut already took; otherwise
	// reason is what the system said when registering it failed.
	duplicate bool
	reason    string
}

// shortcutIssueText is an issue as the settings page shows it.
func shortcutIssueText(i shortcutIssue) string {
	name := tr(i.en, i.zh)
	if i.duplicate {
		return tr(fmt.Sprintf("%s: %s is already used by another yy shortcut", name, i.acc),
			fmt.Sprintf("%s：%s 已被 yy 的另一个快捷键占用", name, i.acc))
	}
	return tr(fmt.Sprintf("%s: %s could not be registered (%s)", name, i.acc, i.reason),
		fmt.Sprintf("%s：%s 无法注册（%s）", name, i.acc, i.reason))
}

// prettyAccelerator writes an accelerator as people read it: Ctrl+Alt+Space.
func prettyAccelerator(acc string) string {
	parts := strings.Split(acc, "+")
	for i, p := range parts {
		p = strings.TrimSpace(p)
		switch strings.ToLower(p) {
		case "ctrl", "control", "cmdorctrl":
			p = "Ctrl"
		case "alt":
			p = "Alt"
		case "shift":
			p = "Shift"
		case "cmd", "command", "super", "win":
			p = "Win"
		default:
			if r := []rune(p); len(r) == 1 {
				p = strings.ToUpper(p)
			} else if p != "" {
				p = strings.ToUpper(p[:1]) + p[1:]
			}
		}
		parts[i] = p
	}
	return strings.Join(parts, "+")
}

// globalShortcutSpecs are the system-wide keys yy registers: show or hide
// the window, start a chat, the voice key from the settings, and the
// emergency stop that cancels the running task from anywhere.
func (a *app) globalShortcutSpecs() []globalShortcut {
	return []globalShortcut{
		{
			en:  "Show or hide the window",
			zh:  "显示/隐藏窗口",
			acc: a.cfg.Shortcuts.toggleWindowKey(),
			run: a.toggleWindow,
		},
		{
			en:  "New chat",
			zh:  "新建聊天",
			acc: a.cfg.Shortcuts.newChatKey(),
			run: func() {
				a.showWindow()
				a.newChat()
			},
		},
		{
			en:  "Voice input",
			zh:  "语音输入",
			acc: a.cfg.Shortcuts.voiceKey(),
			run: func() {
				a.showWindow()
				a.startVoice()
			},
		},
		{
			en:  "Stop the running task",
			zh:  "停止当前任务",
			acc: a.cfg.Shortcuts.stopKey(),
			run: a.stop,
		},
	}
}

// applyGlobalShortcuts registers the system-wide shortcuts the settings
// name. The keys yy held before are let go first, so a changed key takes
// effect at once. A key another program owns, or one yy already gave to
// another action, is recorded in shortcutIssues for the settings page
// instead of failing silently.
func (a *app) applyGlobalShortcuts() {
	if a.registerShortcut == nil {
		return
	}
	a.releaseGlobalShortcuts()
	var issues []shortcutIssue
	taken := map[string]bool{}
	for _, sc := range a.globalShortcutSpecs() {
		if sc.acc == "" {
			continue
		}
		key := strings.ToLower(strings.TrimSpace(sc.acc))
		if taken[key] {
			issues = append(issues, shortcutIssue{en: sc.en, zh: sc.zh, acc: prettyAccelerator(sc.acc), duplicate: true})
			continue
		}
		taken[key] = true
		if err := a.registerShortcut(sc.acc, sc.run); err != nil {
			applog.Printf("global shortcut %q (%s) not registered: %v", sc.acc, sc.en, err)
			issues = append(issues, shortcutIssue{en: sc.en, zh: sc.zh, acc: prettyAccelerator(sc.acc), reason: err.Error()})
			continue
		}
		a.globalRegistered = append(a.globalRegistered, sc.acc)
	}
	a.shortcutIssues.Set(issues)
}

// releaseGlobalShortcuts lets go of the system-wide keys yy holds.
func (a *app) releaseGlobalShortcuts() {
	if a.unregisterShortcut != nil {
		for _, acc := range a.globalRegistered {
			a.unregisterShortcut(acc)
		}
	}
	a.globalRegistered = nil
}

// toggleWindow hides the window when it is in front, and brings it forward
// otherwise: what the show/hide key does.
func (a *app) toggleWindow() {
	if a.win == nil {
		return
	}
	if windowShouldHide(a.win.IsVisible(), a.win.IsFocused(), a.win.IsMinimized()) {
		a.win.Hide()
		return
	}
	a.showWindow()
}

// windowShouldHide says whether the show/hide key hides the window: only
// when it is on screen, in front and not minimized. A minimized window, or
// one behind others, comes forward instead.
func windowShouldHide(visible, focused, minimized bool) bool {
	return visible && focused && !minimized
}

// reportShortcutIssues says, once the window is up, that a system-wide
// shortcut could not be registered; the settings page names which and why.
func (a *app) reportShortcutIssues() {
	if a.c == nil || len(a.shortcutIssues.Peek()) == 0 {
		return
	}
	a.c.Toast(tr("Some system-wide shortcuts could not be registered. See Settings → Shortcuts.",
		"部分全局快捷键无法注册，请在 设置 → 快捷键 查看。"))
}
