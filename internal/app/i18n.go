package app

import (
	"sync/atomic"

	"yy/internal/approval"
	"yy/internal/sandbox"
)

// appLanguage is the interface language the app shows right now, as
// config's language() names it: "en" or "zh". newApp and saveSettings set
// it, so the helpers below work from any goroutine, the view's and the
// agent's alike.
var appLanguage atomic.Value

// setInterfaceLanguage records the language the interface shows.
func setInterfaceLanguage(lang string) {
	if lang == languageChinese {
		appLanguage.Store(languageChinese)
		return
	}
	appLanguage.Store(languageEnglish)
}

// interfaceLanguage is the language the interface shows: "zh" when the
// settings chose Chinese, "en" otherwise.
func interfaceLanguage() string {
	if v, ok := appLanguage.Load().(string); ok && v != "" {
		return v
	}
	return languageEnglish
}

// isChinese reports whether the interface is shown in Chinese.
func isChinese() bool { return interfaceLanguage() == languageChinese }

// t returns the English form en, or the Chinese form zh when the interface
// is Chinese.
func tr(en, zh string) string {
	if isChinese() {
		return zh
	}
	return en
}

// convTitle is a chat's title as the interface shows it: the default title
// is translated, while the stored title stays "New chat" for the logic that
// looks for an unnamed chat.
func convTitle(title string) string {
	if title == "New chat" {
		return tr("New chat", "新聊天")
	}
	return title
}

// modeTitle is an approval mode's name in the interface language.
func modeTitle(m approval.Mode) string {
	switch m {
	case approval.Network:
		return tr("Ask network", "询问联网")
	case approval.Always:
		return tr("Ask all", "全部询问")
	case approval.Unsafe:
		return tr("Unsafe", "无限制")
	}
	return tr("Auto", "自动")
}

// modeTitleName translates an approval mode's English name, as the
// approval log and the dialog store it.
func modeTitleName(title string) string {
	switch title {
	case "Ask network":
		return tr("Ask network", "询问联网")
	case "Ask all":
		return tr("Ask all", "全部询问")
	case "Unsafe":
		return tr("Unsafe", "无限制")
	case "Auto":
		return tr("Auto", "自动")
	}
	return title
}

// modeHint is an approval mode's one-line explanation in the menu.
func modeHint(m approval.Mode) string {
	switch m {
	case approval.Network:
		return tr("Ask before a tool reaches the network", "工具联网前询问")
	case approval.Always:
		return tr("Ask before every tool call", "每次工具调用都询问")
	case approval.Unsafe:
		return tr("No prompts in this chat; red lines are still refused", "本会话不再弹窗，红线命令仍会拒绝")
	}
	return tr("Ask only for dangerous tool calls", "只在危险工具调用前询问")
}

// approvalName is the human name of an approval mode for the settings dialog.
func approvalName(v string) string {
	m := approval.ParseMode(v)
	if m == approval.Unsafe {
		m = approval.Default
	}
	return modeTitle(m)
}

// sandboxName is the human name of a sandbox mode for the settings dialog.
func sandboxName(v string) string {
	switch sandbox.ParseMode(v) {
	case sandbox.Off:
		return tr("Off", "关闭")
	case sandbox.DangerFullAccess:
		return tr("Full access", "完全访问")
	default:
		return tr("Workspace write", "仅写工作区")
	}
}
