// The General page's preference cards beyond the original ones: the
// shortcuts card (the system-wide keys and the window keys under one
// filter), the persona, the user instructions file, the follow-up
// suggestions switch and the file-change steps switch. They sit below
// Notifications and above Updates.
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

// settingsShortcuts is the card of every shortcut yy takes: the ones the
// settings pick from a list, the system-wide ones and the keys that work
// while yy has the focus, all under one filter.
func (a *app) settingsShortcuts() {
	p := a.prefsUI()
	// shortcutRow is one line of the card: a drop-down of choices, or a
	// recorder of any key; both languages of the name feed the filter.
	type shortcutRow struct {
		en, zh  string
		choice  *ui.Signal[string]
		options []choiceOption
		key     *ui.Signal[ui.KeyShortcut]
	}
	rows := []shortcutRow{
		{"Send message", "发送消息", a.fSendKey, sendKeyOptions, nil},
		{"Voice input", "语音输入", a.fVoiceKey, voiceKeyOptions, nil},
		{"Show window", "显示窗口", nil, nil, a.fToggleKey},
		{"New chat", "新建聊天", nil, nil, a.fNewChatKey},
		{"Stop task", "停止任务", nil, nil, a.fStopKey},
		{"Stop generating", "停止生成", nil, nil, p.stopRun},
		{"Search in chats", "在聊天中搜索", nil, nil, p.search},
		{"Open settings", "打开设置", nil, nil, p.settings},
		{"Toggle sidebar", "切换侧栏", nil, nil, p.sidebar},
		{"Toggle panel", "切换面板", nil, nil, p.panel},
		{"Full screen", "全屏", nil, nil, p.fullScreen},
		{"Screenshot", "截图", nil, nil, p.screenshot},
		{"Previous chat", "上一个聊天", nil, nil, p.prevChat},
		{"Next chat", "下一个聊天", nil, nil, p.nextChat},
		{"Locate current chat", "定位当前聊天", nil, nil, p.locateChat},
		{"Voice input toggle", "语音输入开关", nil, nil, p.voiceToggle},
	}
	settingsCard(tr("Shortcuts", "快捷键"), func() {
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
				label := tr(row.en, row.zh)
				if row.options != nil {
					settingsRow(label, func() { a.settingsSelect(row.choice, row.options, label) })
					continue
				}
				a.shortcutRecorderRow(label, row.key)
			}
		})
		for _, issue := range a.shortcutIssues.Get() {
			ui.Text(shortcutIssueText(issue)).Style(s.FontSize(11.5), s.TextColor(fgDanger))
		}
		ui.Text(tr("Show window, New chat, Voice input and Stop task work anywhere; the other keys work while yy is focused.",
			"显示窗口、新建聊天、语音输入与停止任务在任何地方生效；其余快捷键在 yy 窗口有焦点时生效。")).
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
