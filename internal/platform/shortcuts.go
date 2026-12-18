package platform

import (
	"fmt"
	"strings"
)

// GlobalShortcut is one key yy claims system-wide: the label the settings
// show it by, the accelerator, and what it does.
type GlobalShortcut struct {
	EN, ZH string
	Acc    string
	Run    func()
}

// ShortcutIssue is a system-wide shortcut that could not be registered, so
// the settings page can say which key and why.
type ShortcutIssue struct {
	EN, ZH string
	Acc    string
	// Duplicate marks a key another yy shortcut already took; otherwise
	// Reason is what the system said when registering it failed.
	Duplicate bool
	Reason    string
}

// ShortcutIssueText is an issue as the settings page shows it; t translates
// an English/Chinese pair.
func ShortcutIssueText(i ShortcutIssue, t func(en, zh string) string) string {
	name := t(i.EN, i.ZH)
	if i.Duplicate {
		return t(fmt.Sprintf("%s: %s is already used by another yy shortcut", name, i.Acc),
			fmt.Sprintf("%s：%s 已被 yy 的另一个快捷键占用", name, i.Acc))
	}
	return t(fmt.Sprintf("%s: %s could not be registered (%s)", name, i.Acc, i.Reason),
		fmt.Sprintf("%s：%s 无法注册（%s）", name, i.Acc, i.Reason))
}

// PrettyAccelerator writes an accelerator as people read it: Ctrl+Alt+Space.
func PrettyAccelerator(acc string) string {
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

// WindowShouldHide says whether the show/hide key hides the window: only
// when it is on screen, in front and not minimized. A minimized window, or
// one behind others, comes forward instead.
func WindowShouldHide(visible, focused, minimized bool) bool {
	return visible && focused && !minimized
}
