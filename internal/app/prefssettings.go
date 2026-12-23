// The General page's preference cards beyond the original ones: the
// window shortcuts (bound to the keys the window itself handles), the
// persona, the user instructions file, the follow-up suggestions switch
// and the file-change steps switch. They sit below Notifications and
// above Updates.
package app

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// prefsFieldStyle is the look of the text fields of the preference cards.
func prefsFieldStyle() s.Attr {
	return s.Of(s.Width(s.Fill), s.Padding(5, 9), s.Radius(8), s.Background(bgCard),
		s.BorderWidth(1), s.BorderColor(fgBorder), s.FontSize(12.5), s.TextColor(fgText))
}

// prefsHintStyle is the look of the one-line hints under the fields.
func prefsHintStyle() s.Attr {
	return s.Of(s.FontSize(11.5), s.TextColor(fgFaint))
}

// settingsWindowShortcuts is the card of the shortcuts that work while yy
// has the focus: a filter over the rows and one recorder per action.
func (a *app) settingsWindowShortcuts() {
	p := a.prefsUI()
	rows := []struct {
		en, zh string
		sig    *ui.Signal[ui.KeyShortcut]
	}{
		{"Stop generating", "停止生成", p.stopRun},
		{"Search in chats", "在聊天中搜索", p.search},
		{"Open settings", "打开设置", p.settings},
		{"Toggle sidebar", "切换侧栏", p.sidebar},
		{"Toggle panel", "切换面板", p.panel},
		{"Full screen", "全屏", p.fullScreen},
		{"Screenshot", "截图", p.screenshot},
		{"Previous chat", "上一个聊天", p.prevChat},
		{"Next chat", "下一个聊天", p.nextChat},
		{"Locate current chat", "定位当前聊天", p.locateChat},
		{"Voice input toggle", "语音输入开关", p.voiceToggle},
	}
	settingsCard(tr("Window shortcuts", "窗口快捷键"), func() {
		ui.TextInput(p.shortcutFilter).
			Placeholder(tr("Filter shortcuts", "筛选快捷键")).
			Label(tr("Filter shortcuts", "筛选快捷键")).
			Style(s.Width(s.Fill), s.Height(30), s.Padding(4, 8), s.Radius(8),
				s.Background(bgCard), s.BorderWidth(1), s.BorderColor(fgBorder),
				s.FontSize(12), s.TextColor(fgText))
		ui.Dynamic(func() {
			q := strings.ToLower(strings.TrimSpace(p.shortcutFilter.Get()))
			for _, row := range rows {
				if q != "" && !strings.Contains(strings.ToLower(row.en), q) && !strings.Contains(row.zh, q) {
					continue
				}
				a.shortcutRecorderRow(tr(row.en, row.zh), row.sig)
			}
		})
		ui.Text(tr("These keys work while yy is focused.", "这些快捷键在 yy 窗口有焦点时生效。")).
			Style(prefsHintStyle())
		ui.Row().Style(s.Width(s.Fill), s.Justify(s.End)).Children(func() {
			ui.Button(tr("Reset to defaults", "恢复默认")).OnClick(a.resetShortcutForm).
				Style(s.FontSize(11.5))
		})
	})
}

// settingsPersona is the card of the persona: free text added to yy's
// instructions in every chat.
func (a *app) settingsPersona() {
	p := a.prefsUI()
	settingsCard(tr("Persona", "人设"), func() {
		ui.TextArea(p.persona).Lines(3, 6).
			Placeholder(tr("How yy should talk and behave", "希望 yy 怎样说话与行事")).
			Label(tr("Persona text", "人设文本")).Style(prefsFieldStyle())
		ui.Text(tr("Added to yy's instructions in every chat; leave empty for the built-in tone.",
			"会追加到每个聊天的指令中；留空则使用内置语气。")).Style(prefsHintStyle())
	})
}

// settingsInstructions is the card of the user instructions file: the
// path of AGENTS.md, its text and a button saving it.
func (a *app) settingsInstructions() {
	p := a.prefsUI()
	settingsCard(tr("Instructions", "用户指令"), func() {
		ui.Dynamic(func() {
			ui.Text(p.agentsPath.Get()).Style(s.FontSize(11.5), s.TextColor(fgMuted), s.MaxLines(1))
		})
		ui.TextArea(p.agentsMD).Lines(4, 10).
			Placeholder(tr("Standing instructions for yy in every chat", "在每个聊天中对 yy 生效的长期指令")).
			Label(tr("Instructions text", "指令文本")).Style(prefsFieldStyle())
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.End), s.Gap(8)).Children(func() {
			ui.Button(tr("Save instructions", "保存指令")).OnClick(a.saveAgentsMD).
				Style(s.FontSize(11.5))
		})
		ui.Text(tr("Saved to the file above and applied to every chat.", "保存到上方文件，对所有聊天生效。")).
			Style(prefsHintStyle())
	})
}

// settingsFollowUps is the card of the follow-up suggestions switch, off
// by default so the prompt stays as it was.
func (a *app) settingsFollowUps() {
	p := a.prefsUI()
	settingsCard(tr("Follow-ups", "后续推荐"), func() {
		settingsToggleRow(tr("Suggest follow-ups", "推荐后续问题"), p.followUps)
		ui.Text(tr("Off by default. When on, yy asks the model for 2-3 next steps and shows them under the reply.",
			"默认关闭。开启后，模型会在回复末尾给出 2–3 条下一步建议，显示为可点击的按钮。")).
			Style(prefsHintStyle())
	})
}

// settingsFileEdits is the card of the file-change steps switch, on by
// default as the steps always were.
func (a *app) settingsFileEdits() {
	p := a.prefsUI()
	settingsCard(tr("File changes", "文件修改"), func() {
		settingsToggleRow(tr("Show file changes in steps", "在步骤中显示文件修改"), p.showFileEdits)
		ui.Text(tr("When off, file edits no longer show as steps and stay in the summary.",
			"关闭后，文件修改不再作为步骤显示，只计入完成摘要。")).Style(prefsHintStyle())
	})
}
