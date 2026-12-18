package app

import (
	"strings"

	"yy/internal/applog"
	"yy/internal/platform"
)

// globalShortcut and shortcutIssue are the platform layer's types; the
// app fills the specs in and records the issues the settings page shows.
type globalShortcut = platform.GlobalShortcut

// shortcutIssue is a system-wide shortcut that could not be registered.
type shortcutIssue = platform.ShortcutIssue

// shortcutIssueText is an issue as the settings page shows it.
func shortcutIssueText(i shortcutIssue) string { return platform.ShortcutIssueText(i, tr) }

// prettyAccelerator writes an accelerator as people read it: Ctrl+Alt+Space.
func prettyAccelerator(acc string) string { return platform.PrettyAccelerator(acc) }

// globalShortcutSpecs are the system-wide keys yy registers: show or hide
// the window, start a chat, the voice key from the settings, and the
// emergency stop that cancels the running task from anywhere.
func (a *app) globalShortcutSpecs() []globalShortcut {
	return []globalShortcut{
		{
			EN:  "Show or hide the window",
			ZH:  "显示/隐藏窗口",
			Acc: a.cfg.Shortcuts.toggleWindowKey(),
			Run: a.toggleWindow,
		},
		{
			EN:  "New chat",
			ZH:  "新建聊天",
			Acc: a.cfg.Shortcuts.newChatKey(),
			Run: func() {
				a.showWindow()
				a.newChat()
			},
		},
		{
			EN:  "Voice input",
			ZH:  "语音输入",
			Acc: a.cfg.Shortcuts.voiceKey(),
			Run: func() {
				a.showWindow()
				a.startVoice()
			},
		},
		{
			EN:  "Stop the running task",
			ZH:  "停止当前任务",
			Acc: a.cfg.Shortcuts.stopKey(),
			Run: a.stop,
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
		if sc.Acc == "" {
			continue
		}
		key := strings.ToLower(strings.TrimSpace(sc.Acc))
		if taken[key] {
			issues = append(issues, shortcutIssue{EN: sc.EN, ZH: sc.ZH, Acc: prettyAccelerator(sc.Acc), Duplicate: true})
			continue
		}
		taken[key] = true
		if err := a.registerShortcut(sc.Acc, sc.Run); err != nil {
			applog.Printf("global shortcut %q (%s) not registered: %v", sc.Acc, sc.EN, err)
			issues = append(issues, shortcutIssue{EN: sc.EN, ZH: sc.ZH, Acc: prettyAccelerator(sc.Acc), Reason: err.Error()})
			continue
		}
		a.globalRegistered = append(a.globalRegistered, sc.Acc)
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

// windowShouldHide says whether the show/hide key hides the window.
func windowShouldHide(visible, focused, minimized bool) bool {
	return platform.WindowShouldHide(visible, focused, minimized)
}

// reportShortcutIssues says, once the window is up, that a system-wide
// shortcut could not be registered; the settings page names which and why.
func (a *app) reportShortcutIssues() {
	if a.c == nil || len(a.shortcutIssues.Peek()) == 0 {
		return
	}
	a.c.Toast(tr("Some system-wide shortcuts could not be registered. See Settings → General.",
		"部分全局快捷键无法注册，请在 设置 → 通用 查看。"))
}
