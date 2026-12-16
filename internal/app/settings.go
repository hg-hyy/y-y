package app

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/chart"

	"yy/internal/applog"
	"yy/internal/approval"
	"yy/internal/sandbox"
	"yy/internal/session"
)

// The pages of the settings dialog, in the order of its navigation.
const (
	settingsThemeTab = iota
	settingsLanguageTab
	settingsShortcutsTab
	settingsModelTab
	settingsSecurityTab
	settingsUsageTab
	settingsUpdateTab
)

// choiceOption is one choice of a setting, with the name config.json
// spells it by.
type choiceOption struct {
	key   string
	label string
}

// sendKeyOptions are the send shortcuts the settings offer.
var sendKeyOptions = []choiceOption{
	{shortcutSendEnter, "Enter"},
	{shortcutSendCtrlEnter, "Ctrl+Enter"},
}

// voiceKeyOptions are the voice shortcuts the settings offer.
var voiceKeyOptions = []choiceOption{
	{shortcutVoiceDefault, "Ctrl+Shift+Space"},
	{shortcutVoiceCtrlAltV, "Ctrl+Alt+V"},
	{shortcutVoiceF9, "F9"},
}

// languageOptions are the interface languages the settings offer.
var languageOptions = []choiceOption{
	{languageChinese, "中文"},
	{languageEnglish, "English"},
}

// choiceIndex is the choice a config name stands for, 0 when unknown.
func choiceIndex(options []choiceOption, key string) int {
	for i, o := range options {
		if o.key == key {
			return i
		}
	}
	return 0
}

// choiceLabels are the labels of the choices, for a segmented control.
func choiceLabels(options []choiceOption) []string {
	labels := make([]string, len(options))
	for i, o := range options {
		labels[i] = o.label
	}
	return labels
}

// clampChoice keeps a choice inside its options.
func clampChoice(i, n int) int {
	if i < 0 || i >= n {
		return 0
	}
	return i
}

// settingsTitle is the heading of the page on show.
func (a *app) settingsTitle() string {
	switch a.settingsTab.Get() {
	case settingsLanguageTab:
		return tr("Language", "语言")
	case settingsShortcutsTab:
		return tr("Shortcuts", "快捷键")
	case settingsModelTab:
		return tr("Model", "模型")
	case settingsSecurityTab:
		return tr("Security", "安全")
	case settingsUsageTab:
		return tr("Token usage", "Token 消耗")
	case settingsUpdateTab:
		return tr("Updates", "更新")
	}
	return tr("Theme", "主题")
}

// settingsDialog is the sheet the settings are set in: the pages down the
// left, the page on show to the right.
func (a *app) settingsDialog() {
	ui.Dialog(a.open, func(panel ui.Element) {
		panel.Style(s.Width(720), s.Height(540), s.Padding(0), s.Gap(0), s.Background(bgCard),
			s.Radius(18), s.BorderWidth(1), s.BorderColor(fgLine), s.Overflow(s.Clip))
		ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0)).Children(func() {
			// The navigation: one button per page, the page on show lit.
			ui.Column().Style(s.Width(168), s.Height(s.Fill), s.Padding(14, 10), s.Gap(4),
				s.Background(bgSidebar), s.BorderWidth(0, 1, 0, 0), s.BorderColor(fgLine)).Children(func() {
				ui.Text(tr("Settings", "设置")).Style(s.FontSize(11), s.FontWeight(s.Semibold),
					s.LetterSpacing(0.6), s.TextColor(fgFaint), s.Padding(4, 8))
				a.settingsNav(tr("Theme", "主题"), settingsThemeTab)
				a.settingsNav(tr("Language", "语言"), settingsLanguageTab)
				a.settingsNav(tr("Shortcuts", "快捷键"), settingsShortcutsTab)
				a.settingsNav(tr("Model", "模型"), settingsModelTab)
				a.settingsNav(tr("Security", "安全"), settingsSecurityTab)
				a.settingsNav(tr("Usage", "用量"), settingsUsageTab)
				a.settingsNav(tr("Updates", "更新"), settingsUpdateTab)
			})
			// The page on show, with its heading and the actions.
			ui.Column().Style(s.Grow(1), s.Height(s.Fill), s.MinWidth(0), s.MinHeight(0)).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Height(46), s.Align(s.Center), s.Padding(0, 18),
					s.BorderWidth(0, 0, 1, 0), s.BorderColor(fgLine)).Children(func() {
					ui.Text(func() string { return a.settingsTitle() }).
						Style(s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(fgText))
				})
				ui.TabPanels(a.settingsTab, a.settingsTheme, a.settingsLanguage, a.settingsShortcuts, a.settingsModel, a.settingsSecurity, a.settingsUsage, a.settingsUpdate).
					Style(s.Grow(1), s.MinHeight(0))
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.End), s.Gap(8), s.Padding(12, 18),
					s.BorderWidth(1, 0, 0, 0), s.BorderColor(fgLine)).Children(func() {
					ui.Button(tr("Cancel", "取消")).OnClick(func() { a.open.Set(false) })
					ui.PrimaryButton(tr("Save", "保存")).OnClick(a.saveSettings)
				})
			})
		})
	})
}

// settingsNav is one button of the settings navigation, the page on show
// filled behind its label.
func (a *app) settingsNav(label string, tab int) {
	ui.ButtonBase().Label(label).OnClick(func() {
		if tab == settingsUsageTab {
			a.refreshUsage()
		}
		if tab == settingsUpdateTab {
			// Opening the page asks the feed: the answer is what the page
			// shows.
			a.checkForUpdates(false)
		}
		a.settingsTab.Set(tab)
	}).
		Style(s.Width(s.Fill), s.Height(32), s.Radius(8), s.Padding(0, 10), s.Align(s.Center),
			s.Cursor(s.CursorPointer),
			s.Background(func() s.Color {
				if a.settingsTab.Get() == tab {
					return bgNavActive
				}
				return s.Transparent
			}),
			s.Hover(s.Background(bgNavHover))).
		Children(func() {
			ui.Text(label).Style(s.FontSize(13), s.FontWeight(func() s.Weight {
				if a.settingsTab.Get() == tab {
					return s.Semibold
				}
				return s.Regular
			}), s.TextColor(func() s.Color {
				if a.settingsTab.Get() == tab {
					return fgText
				}
				return fgMuted
			}))
		})
}

// settingsPage is the scrolling body of a page of the settings.
func settingsPage(body func()) {
	ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0)).Children(func() {
		ui.Column().Style(s.Gap(12), s.Padding(16, 18)).Children(body)
	})
}

// settingsTheme is the page of the window's appearance.
func (a *app) settingsTheme() {
	settingsPage(func() {
		ui.Text(tr("Appearance", "外观")).Style(s.FontSize(12), s.TextColor(fgMuted))
		ui.Segmented(a.fTheme, tr("System", "跟随系统"), tr("Light", "浅色"), tr("Dark", "深色")).Label(tr("Theme mode", "主题模式"))
		ui.Text(tr("System follows the appearance of Windows; Light and Dark keep yy as chosen.", "跟随系统会使用 Windows 的外观；浅色和深色固定使用所选主题。")).
			Style(s.FontSize(11.5), s.TextColor(fgFaint))
	})
}

// settingsLanguage is the page of the interface language.
func (a *app) settingsLanguage() {
	settingsPage(func() {
		ui.Text(tr("Interface language", "界面语言")).Style(s.FontSize(12), s.TextColor(fgMuted))
		ui.Segmented(a.fLanguage, choiceLabels(languageOptions)...).Label(tr("Language", "语言"))
		ui.Text(tr("Choose 中文 or English for the interface; saved as language in config.json.", "选择界面的显示语言；保存为 config.json 的 language 字段。")).
			Style(s.FontSize(11.5), s.TextColor(fgFaint))
	})
}

// settingsShortcuts is the page of the keyboard shortcuts: which key sends
// the message, and which starts voice input.
func (a *app) settingsShortcuts() {
	settingsPage(func() {
		ui.Text(tr("Send message", "发送消息")).Style(s.FontSize(12), s.TextColor(fgMuted))
		ui.Segmented(a.fSendKey, choiceLabels(sendKeyOptions)...).Label(tr("Send shortcut", "发送快捷键"))
		ui.Text(func() string {
			if a.fSendKey.Get() == choiceIndex(sendKeyOptions, shortcutSendCtrlEnter) {
				return tr("Ctrl+Enter sends the message; Enter starts a new line.", "Ctrl+Enter 发送消息；Enter 换行。")
			}
			return tr("Enter sends the message; Shift+Enter starts a new line.", "Enter 发送消息；Shift+Enter 换行。")
		}).Style(s.FontSize(11.5), s.TextColor(fgFaint))

		ui.Text(tr("Voice input", "语音输入")).Style(s.FontSize(12), s.TextColor(fgMuted), s.PaddingTop(4))
		ui.Segmented(a.fVoiceKey, choiceLabels(voiceKeyOptions)...).Label(tr("Voice shortcut", "语音快捷键"))
		ui.Text(tr("Starts voice input from anywhere in the window, and from the system-wide key below when yy is in the background.", "在窗口任意位置或 yy 处于后台时触发语音输入。")).
			Style(s.FontSize(11.5), s.TextColor(fgFaint))

		// The keys that work while yy is in the background, as config.json
		// names them; a conflict is named under the list.
		ui.Text(tr("System-wide shortcuts", "全局快捷键")).Style(s.FontSize(12), s.TextColor(fgMuted), s.PaddingTop(4))
		ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
			for _, sc := range a.globalShortcutSpecs() {
				acc := tr("Off", "已关闭")
				if sc.acc != "" {
					acc = prettyAccelerator(sc.acc)
				}
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Text(tr(sc.en, sc.zh)).Style(s.FontSize(12), s.TextColor(fgText))
					ui.Spacer()
					ui.Text(acc).Style(s.FontSize(11.5), s.TextColor(fgMuted))
				})
			}
		})
		for _, issue := range a.shortcutIssues.Get() {
			ui.Text(shortcutIssueText(issue)).Style(s.FontSize(11.5), s.TextColor(fgDanger))
		}
		ui.Text(tr("These keys work while yy is in the background. Change them in config.json under shortcuts (toggleWindow, newChat, voice); \"none\" turns one off.",
			"这些按键在 yy 处于后台时也生效。可在 config.json 的 shortcuts（toggleWindow、newChat、voice）中修改；写 none 可关闭。")).
			Style(s.FontSize(11.5), s.TextColor(fgFaint))
	})
}

// settingsModel is the page of the model endpoints, the MCP servers and the
// skills provider. Auto-compact lives in the context panel under the
// composer, not here.
func (a *app) settingsModel() {
	settingsPage(func() {
		a.selectField(tr("Provider", "服务商"), a.fProvider, []string{"openai"}, func(v string) string { return v })
		a.textField(tr("Base URL", "接口地址"), a.fBase, "https://api.openai.com/v1", false)
		a.textField(tr("API key", "API 密钥"), a.fKey, "sk-…", true)
		a.textField(tr("Model", "模型"), a.fModel, "gpt-4.1-mini", false)
		a.textField(tr("Speech-to-text base URL (optional)", "语音转写接口地址（可选）"), a.fSTTBase, "https://api.openai.com/v1", false)
		a.textField(tr("Speech-to-text model (optional)", "语音转写模型（可选）"), a.fSTTModel, "whisper-1", false)
		a.settingsMCP()
		a.settingsSkills()
	})
}

// settingsSecurity is the page of the approval gate: its mode, the sandbox,
// the trusted folders and the log of what went through it.
func (a *app) settingsSecurity() {
	settingsPage(func() {
		a.selectField(tr("Approval mode", "审批模式"), a.fApproval, []string{"auto", "network", "always"}, approvalName)
		a.selectField(tr("Sandbox", "沙箱"), a.fSandbox, []string{"workspace_write", "off", "danger_full_access"}, sandboxName)
		a.settingsTrust()
		a.settingsApprovalLog()
		a.settingsAuditLog()
	})
}

// settingsAuditLog shows the newest audit trail lines and an export button.
func (a *app) settingsAuditLog() {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.PaddingTop(8)).Children(func() {
		ui.Text(tr("Audit log", "审计日志")).Style(s.FontSize(12), s.TextColor(fgMuted))
		ui.Spacer()
		ui.Button(tr("Export audit log", "导出审计日志")).OnClick(func() {
			go func() {
				path, err := exportAuditLog()
				a.post(func() {
					if a.c == nil {
						return
					}
					if err != nil {
						a.c.Toast(tr("Could not export the audit log: ", "无法导出审计日志：") + err.Error())
						return
					}
					a.c.Toast(tr("Exported audit log to ", "已导出审计日志到 ") + path)
				})
			}()
		})
	})
	ui.Text(tr("Append-only trail of tool calls, approvals, red-line refusals, file changes and hooks; secrets are masked.", "工具调用、审批决定、红线拒绝、文件改动与 hooks 的追加式记录；密钥会打码。")).
		Style(s.FontSize(11.5), s.TextColor(fgFaint))
	lines := auditRecentTexts(8)
	if len(lines) == 0 {
		ui.Text(tr("No audit records yet.", "暂无审计记录。")).Style(s.FontSize(11.5), s.TextColor(fgFaint))
		return
	}
	for _, line := range lines {
		ui.Text(line).Style(s.FontSize(11), s.TextColor(fgMuted), s.MaxLines(2))
	}
}

// settingsApprovalLog lists the approval records, newest first.
func (a *app) settingsApprovalLog() {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.PaddingTop(4)).Children(func() {
		ui.Text(tr("Approval log", "审批记录")).Style(s.FontSize(12), s.TextColor(fgMuted))
		ui.Spacer()
		ui.Show(func() bool { return len(a.approvals.Get()) > 0 }, func() {
			ui.Button(tr("Clear log", "清空记录")).OnClick(a.clearApprovals)
		}, nil)
	})
	ui.Text(tr("Every tool call that went through the approval gate, newest first.", "所有经过审批校验的工具调用，最新的在前。")).
		Style(s.FontSize(11.5), s.TextColor(fgFaint))
	ui.Dynamic(func() {
		recs := a.approvals.Get()
		if len(recs) == 0 {
			ui.Text(tr("No approval records yet.", "暂无审批记录。")).Style(s.FontSize(11.5), s.TextColor(fgFaint))
			return
		}
		for _, rec := range recs {
			a.approvalRow(rec)
		}
	})
}

// approvalRow is one record of the approval log.
func (a *app) approvalRow(rec approvalRecord) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(2), s.Padding(8, 10), s.Radius(10),
		s.Background(bgField), s.BorderWidth(1), s.BorderColor(fgLine)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Text(rec.Tool).Style(s.FontSize(12.5), s.FontWeight(s.Medium), s.TextColor(fgText),
				s.MaxLines(1), s.MinWidth(0), s.Shrink(1))
			ui.Spacer()
			ui.Text(approvalDecisionText(rec)).
				Style(s.FontSize(11), s.TextColor(approvalDecisionColor(rec.Decision)))
		})
		if rec.Label != "" {
			ui.Text(rec.Label).Style(s.FontSize(11.5), s.TextColor(fgMuted), s.MaxLines(2))
		}
		ui.Text(approvalRecordLine(rec)).Style(s.FontSize(11), s.TextColor(fgFaint), s.MaxLines(1))
	})
}

// approvalDecisionText names what was decided about a record.
func approvalDecisionText(rec approvalRecord) string {
	var b strings.Builder
	switch rec.Decision {
	case approvalDecisionAllowed:
		b.WriteString(tr("Allowed", "已允许"))
	case approvalDecisionDenied:
		b.WriteString(tr("Denied", "已拒绝"))
	case approvalDecisionCancelled:
		b.WriteString(tr("Cancelled", "已取消"))
	case approvalDecisionExpired:
		b.WriteString(tr("Expired", "已过期"))
	default:
		b.WriteString(rec.Decision)
	}
	if rec.Auto {
		b.WriteString(tr(" · auto", " · 自动"))
	}
	if rec.Remembered {
		b.WriteString(tr(" · remembered", " · 已记住"))
	}
	return b.String()
}

// approvalDecisionColor is the color a decision shows in.
func approvalDecisionColor(decision string) s.Color {
	switch decision {
	case approvalDecisionAllowed:
		return fgAccent
	case approvalDecisionDenied:
		return fgDanger
	}
	return fgFaint
}

// approvalRecordLine is the time and the mode of a record.
func approvalRecordLine(rec approvalRecord) string {
	line := rec.Time.Local().Format("2006-01-02 15:04:05")
	if rec.Mode != "" {
		line += " · " + modeTitleName(rec.Mode)
	}
	return line
}

// usageRow is one chat's token use, as the usage page lists it.
type usageRow struct {
	Title           string
	Model           string
	InputTokens     int64
	OutputTokens    int64
	CachedTokens    int64
	ReasoningTokens int64
	CostMicros      int64
	CostKnown       bool
	Turns           int
	UpdatedAt       time.Time
}

// tokens is what the chat used: the tokens sent plus the tokens generated.
func (r usageRow) tokens() int64 { return r.InputTokens + r.OutputTokens }

// usageTotals adds up the rows the usage page shows.
type usageTotals struct {
	Chats           int
	InputTokens     int64
	OutputTokens    int64
	CachedTokens    int64
	ReasoningTokens int64
	CostMicros      int64
	UnknownCost     bool
}

// collectUsage reads every chat's meta.json and returns one row per chat
// that has used tokens, the chats that used the most first.
func collectUsage(root string) []usageRow {
	infos, err := session.List(root)
	if err != nil {
		applog.Printf("usage: sessions unreadable: %v", err)
		return nil
	}
	rows := make([]usageRow, 0, len(infos))
	for _, info := range infos {
		m := info.Meta
		if m.InputTokens == 0 && m.OutputTokens == 0 && m.CachedTokens == 0 && m.ReasoningTokens == 0 {
			continue
		}
		title := m.Title
		if title == "" {
			title = "New chat"
		}
		updated := m.UpdatedAt
		if updated.IsZero() {
			updated = m.CreatedAt
		}
		cost := m.CostMicros
		if cost == 0 && m.CostKnown && m.CostUSD > 0 {
			cost = int64(math.Round(m.CostUSD * 1e6))
		}
		rows = append(rows, usageRow{
			Title:           title,
			Model:           m.Model,
			InputTokens:     m.InputTokens,
			OutputTokens:    m.OutputTokens,
			CachedTokens:    m.CachedTokens,
			ReasoningTokens: m.ReasoningTokens,
			CostMicros:      cost,
			CostKnown:       m.CostKnown,
			Turns:           m.Turn,
			UpdatedAt:       updated,
		})
	}
	sort.SliceStable(rows, func(i, j int) bool {
		if rows[i].tokens() != rows[j].tokens() {
			return rows[i].tokens() > rows[j].tokens()
		}
		return rows[i].UpdatedAt.After(rows[j].UpdatedAt)
	})
	return rows
}

// totalUsage adds up the rows.
func totalUsage(rows []usageRow) usageTotals {
	var t usageTotals
	t.Chats = len(rows)
	for _, r := range rows {
		t.InputTokens += r.InputTokens
		t.OutputTokens += r.OutputTokens
		t.CachedTokens += r.CachedTokens
		t.ReasoningTokens += r.ReasoningTokens
		if r.CostKnown {
			t.CostMicros += r.CostMicros
		} else {
			t.UnknownCost = true
		}
	}
	return t
}

// refreshUsage loads the chats' token use for the usage page.
func (a *app) refreshUsage() {
	if a.usageRows == nil {
		return
	}
	a.usageRows.Set(collectUsage(a.sessionRoot()))
}

// settingsUsage is the page of token consumption: the totals of every chat
// and one row per chat, the largest use first.
func (a *app) settingsUsage() {
	settingsPage(func() {
		ui.Dynamic(func() {
			rows := a.usageRows.Get()
			if len(rows) == 0 {
				ui.Text(tr("Token usage", "Token 消耗")).Style(s.FontSize(12), s.TextColor(fgMuted))
				ui.Text(tr("No token usage recorded yet.", "暂无 Token 消耗记录。")).Style(s.FontSize(11.5), s.TextColor(fgFaint))
				return
			}
			totals := totalUsage(rows)
			ui.Column().Style(s.Width(s.Fill), s.Gap(2), s.Padding(8, 10), s.Radius(10),
				s.Background(bgField), s.BorderWidth(1), s.BorderColor(fgLine)).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Text(tr("Total tokens", "总 Token")).Style(s.FontSize(12), s.TextColor(fgMuted))
					ui.Spacer()
					ui.Text(fmtTokens(totals.InputTokens+totals.OutputTokens)+tr(" tokens", " Token")).
						Style(s.FontSize(12.5), s.FontWeight(s.Medium), s.TextColor(fgText))
				})
				ui.Text(usageTotalsLine(totals)).Style(s.FontSize(11), s.TextColor(fgFaint), s.MaxLines(2))
			})
			usageChart(rows)
			ui.Text(tr("Chats by tokens used, largest first.", "按 Token 用量从高到低排列的聊天。")).
				Style(s.FontSize(11.5), s.TextColor(fgFaint), s.PaddingTop(4))
			for _, row := range rows {
				usageRowView(row)
			}
		})
	})
}

// usageRowView is one chat's line in the usage list.
func usageRowView(row usageRow) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(2), s.Padding(8, 10), s.Radius(10),
		s.Background(bgField), s.BorderWidth(1), s.BorderColor(fgLine)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Text(convTitle(row.Title)).Style(s.FontSize(12.5), s.FontWeight(s.Medium), s.TextColor(fgText),
				s.MaxLines(1), s.MinWidth(0), s.Shrink(1))
			ui.Spacer()
			ui.Text(fmtTokens(row.tokens())+tr(" tok", " Token")).Style(s.FontSize(11.5), s.TextColor(fgText))
		})
		ui.Text(usageRowTokens(row)).Style(s.FontSize(11.5), s.TextColor(fgMuted), s.MaxLines(1))
		ui.Text(usageRowMeta(row)).Style(s.FontSize(11), s.TextColor(fgFaint), s.MaxLines(1))
	})
}

// usageRowTokens is the in/out/cached line of a usage row.
func usageRowTokens(row usageRow) string {
	parts := []string{
		tr("in ", "输入 ") + fmtTokens(row.InputTokens),
		tr("out ", "输出 ") + fmtTokens(row.OutputTokens),
		tr("cached ", "缓存 ") + fmtTokens(row.CachedTokens),
	}
	if row.ReasoningTokens > 0 {
		parts = append(parts, tr("reasoning ", "推理 ")+fmtTokens(row.ReasoningTokens))
	}
	return strings.Join(parts, " · ")
}

// usageRowMeta is the cost, model, turns and time line of a usage row.
func usageRowMeta(row usageRow) string {
	parts := []string{tr("cost unknown", "费用未知")}
	if row.CostKnown {
		parts[0] = fmtUsageCost(row.CostMicros)
	}
	if row.Model != "" {
		parts = append(parts, row.Model)
	}
	if row.Turns > 0 {
		parts = append(parts, turnsText(row.Turns))
	}
	if !row.UpdatedAt.IsZero() {
		parts = append(parts, row.UpdatedAt.Local().Format("2006-01-02 15:04"))
	}
	return strings.Join(parts, " · ")
}

// usageTotalsLine is the breakdown under the total.
func usageTotalsLine(t usageTotals) string {
	parts := []string{
		tr("in ", "输入 ") + fmtTokens(t.InputTokens),
		tr("out ", "输出 ") + fmtTokens(t.OutputTokens),
		tr("cached ", "缓存 ") + fmtTokens(t.CachedTokens),
	}
	if t.ReasoningTokens > 0 {
		parts = append(parts, tr("reasoning ", "推理 ")+fmtTokens(t.ReasoningTokens))
	}
	switch {
	case t.UnknownCost && t.CostMicros > 0:
		parts = append(parts, fmtUsageCost(t.CostMicros)+tr(" + unknown", " + 未知"))
	case t.UnknownCost:
		parts = append(parts, tr("cost unknown", "费用未知"))
	default:
		parts = append(parts, fmtUsageCost(t.CostMicros))
	}
	parts = append(parts, chatsText(t.Chats))
	return strings.Join(parts, " · ")
}

// fmtUsageCost formats a cost in micro-dollars as the meter shows it.
func fmtUsageCost(micros int64) string {
	usd := float64(micros) / 1e6
	if usd > 0 && usd < 0.01 {
		return fmt.Sprintf("$%.4f", usd)
	}
	return fmt.Sprintf("$%.2f", usd)
}

// turnsText names a turn count.
func turnsText(n int) string {
	if n == 1 {
		return tr("1 turn", "1 轮")
	}
	return itoa(n) + tr(" turns", " 轮")
}

// chatsText names a chat count.
func chatsText(n int) string {
	if n == 1 {
		return tr("1 chat", "1 个聊天")
	}
	return itoa(n) + tr(" chats", " 个聊天")
}

// selectField is a labeled drop-down of the settings dialog.
func (a *app) selectField(label string, value *ui.Signal[string], options []string, name func(string) string) {
	ui.Column().Style(s.Gap(6)).Children(func() {
		ui.Text(label).Style(s.FontSize(12), s.TextColor(fgMuted))
		ui.SelectNamed(value, options, name).Style(s.Height(32), s.Radius(9), s.Padding(4, 9),
			s.Background(bgField), s.BorderWidth(1), s.BorderColor(fgBorder), s.FontSize(13))
	})
}

// settingsMCP lists the configured MCP servers and the mount switch.
func (a *app) settingsMCP() {
	ui.Text(tr("MCP servers", "MCP 服务")).Style(s.FontSize(12), s.TextColor(fgMuted))
	names := mcpServerNames(a.cfg.MCPServers)
	if len(names) == 0 {
		ui.Text(tr("No MCP servers configured — add one with yy mcp add.", "尚未配置 MCP 服务 — 可用 yy mcp add 添加。")).
			Style(s.FontSize(11.5), s.TextColor(fgFaint))
	} else {
		for _, name := range names {
			ui.Text("· "+mcpServerSummary(name, a.cfg.MCPServers[name])).
				Style(s.FontSize(11.5), s.TextColor(fgMuted), s.MaxLines(1))
		}
	}
	ui.Checkbox(a.fMCPMount, tr("Mount MCP tools", "挂载 MCP 工具"))
}

// settingsSkills is the skills provider switch.
func (a *app) settingsSkills() {
	ui.Text(tr("Skills", "技能")).Style(s.FontSize(12), s.TextColor(fgMuted))
	ui.Checkbox(a.fSkillsProv, tr("Use the skills provider", "使用技能提供器"))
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

// textField is a labeled input of the settings dialog.
func (a *app) textField(label string, value *ui.Signal[string], placeholder string, password bool) {
	ui.Column().Style(s.Gap(6)).Children(func() {
		ui.Text(label).Style(s.FontSize(12), s.TextColor(fgMuted))
		input := ui.TextInput(value).Placeholder(placeholder)
		if password {
			input.Password(true)
		}
		input.Style(s.Height(32), s.Padding(4, 9), s.Radius(9), s.Background(bgField),
			s.BorderWidth(1), s.BorderColor(fgBorder), s.FontSize(13), s.TextColor(fgText))
	})
}

// openSettings fills the form with what the app uses, and shows it.
func (a *app) openSettings() {
	a.fBase.Set(a.cfg.BaseURL)
	a.fKey.Set(a.cfg.APIKey)
	a.fModel.Set(a.cfg.Model)
	a.fSTTBase.Set(a.cfg.STT.BaseURL)
	a.fSTTModel.Set(a.cfg.STT.Model)
	a.fProvider.Set(a.cfg.provider())
	a.fApproval.Set(a.baseMode.String())
	a.fSandbox.Set(a.cfg.sandboxMode().String())
	a.fMCPMount.Set(a.cfg.MCP.mountTools())
	a.fSkillsProv.Set(a.cfg.Skills.provider())
	a.fTheme.Set(themeMode(a.cfg.Theme))
	a.fLanguage.Set(choiceIndex(languageOptions, a.cfg.language()))
	a.fSendKey.Set(choiceIndex(sendKeyOptions, a.cfg.Shortcuts.sendKey()))
	a.fVoiceKey.Set(choiceIndex(voiceKeyOptions, a.cfg.Shortcuts.voiceKey()))
	a.refreshUsage()
	a.open.Set(true)
}

// openSettingsOn shows the settings at a page.
func (a *app) openSettingsOn(tab int) {
	a.settingsTab.Set(tab)
	if tab == settingsUpdateTab {
		a.checkForUpdates(false)
	}
	a.openSettings()
}

// saveSettings keeps what the dialog holds, and restarts the conversation
// under it.
func (a *app) saveSettings() {
	a.cfg.Provider = strings.TrimSpace(a.fProvider.Peek())
	if a.cfg.Provider == "" {
		a.cfg.Provider = "openai"
	}
	a.cfg.BaseURL = strings.TrimSpace(a.fBase.Peek())
	a.cfg.APIKey = strings.TrimSpace(a.fKey.Peek())
	a.cfg.Model = strings.TrimSpace(a.fModel.Peek())
	a.cfg.STT.BaseURL = strings.TrimSpace(a.fSTTBase.Peek())
	a.cfg.STT.Model = strings.TrimSpace(a.fSTTModel.Peek())
	if a.cfg.BaseURL == "" {
		a.cfg.BaseURL = "https://api.openai.com/v1"
	}
	if a.cfg.Model == "" {
		a.cfg.Model = "gpt-4.1-mini"
	}
	a.cfg.Theme = themeName(a.fTheme.Peek())
	a.cfg.Language = languageOptions[clampChoice(a.fLanguage.Peek(), len(languageOptions))].key
	a.cfg.Shortcuts.Send = sendKeyOptions[clampChoice(a.fSendKey.Peek(), len(sendKeyOptions))].key
	a.cfg.Shortcuts.Voice = voiceKeyOptions[clampChoice(a.fVoiceKey.Peek(), len(voiceKeyOptions))].key
	mode := approval.ParseMode(a.fApproval.Peek())
	if mode == approval.Unsafe {
		mode = approval.Default
	}
	a.cfg.Approval = mode.String()
	a.baseMode = mode
	if a.mode() != approval.Unsafe {
		a.approval.Set(int(mode))
	}
	a.cfg.Sandbox = sandbox.ParseMode(a.fSandbox.Peek()).String()
	mount := a.fMCPMount.Peek()
	a.cfg.MCP.MountTools = &mount
	prov := a.fSkillsProv.Peek()
	a.cfg.Skills.Provider = &prov
	a.model.reset(a.cfg)
	a.modelName.Set(a.cfg.Model)
	a.open.Set(false)
	if err := saveAuthKey(a.cfg.APIKey); err != nil {
		applog.Printf("auth.json not saved: %v", err)
		if a.c != nil {
			a.c.Toast(tr("Could not save the API key: ", "无法保存 API 密钥：") + err.Error())
		}
		return
	}
	if err := a.cfg.save(); err != nil {
		applog.Printf("settings not saved: %v", err)
		if a.c != nil {
			a.c.Toast(tr("Could not save the settings: ", "无法保存设置：") + err.Error())
		}
		return
	}
	a.voiceHotkey.Set(a.cfg.Shortcuts.voiceKey())
	// The system-wide keys follow the settings: a new voice key takes over
	// at once, and a key that could not be registered is named below.
	a.applyGlobalShortcuts()
	// A language change makes the view again in the new language.
	if lang := a.cfg.language(); a.lang.Peek() != lang {
		setInterfaceLanguage(lang)
		a.lang.Set(lang)
		a.refreshTray()
	}
	if a.c != nil {
		a.applyTheme()
	}
	if a.c == nil {
		return
	}
	if len(a.shortcutIssues.Peek()) > 0 {
		a.c.Toast(tr("Saved. Some system-wide shortcuts could not be registered; see the shortcuts page.", "已保存。部分全局快捷键无法注册，请查看快捷键页。"))
		return
	}
	if a.cfg.APIKey == "" {
		a.c.Toast(tr("Saved. Add an API key in the settings to talk to a model.", "已保存。请在设置中填写 API 密钥后开始对话。"))
		return
	}
	a.c.Toast(tr("Saved. yy now asks ", "已保存。yy 现在使用 ") + a.cfg.Model)
}

// usageChart draws the top chats' total tokens as bars: input and output
// tokens stacked, so the largest users stand out at a glance.
func usageChart(rows []usageRow) {
	n := len(rows)
	if n > 8 {
		n = 8
	}
	if n == 0 {
		return
	}
	labels := make([]string, n)
	values := make([]float64, n)
	var maxV float64
	for i := 0; i < n; i++ {
		labels[i] = shortUsageLabel(rows[i].Title)
		values[i] = float64(rows[i].tokens())
		if values[i] > maxV {
			maxV = values[i]
		}
	}
	if maxV <= 0 {
		return
	}
	x := chart.NewBand(labels...).Padding(0.3, 0.1)
	y := chart.NewLinear(0, maxV).Nice(4)
	chart.Plot(chart.Axes{Left: y.Ticks(4), Bottom: x.Ticks(), Gap: 4}, func(area ui.Element) {
		for i := 0; i < n; i++ {
			chart.Rect(x.Band(i), y.Span(0, values[i])).
				Style(s.Background(fgAccent), s.Radius(3))
		}
	}).Style(s.Height(150), s.Width(s.Fill))
	ui.Text(tr("Top chats by tokens.", "Token 用量最高的聊天。")).
		Style(s.FontSize(11), s.TextColor(fgFaint))
}

// shortUsageLabel cuts a chat title for a chart axis label.
func shortUsageLabel(title string) string {
	title = convTitle(title)
	if strings.TrimSpace(title) == "" {
		title = tr("New chat", "新聊天")
	}
	if r := []rune(title); len(r) > 8 {
		return string(r[:8]) + "…"
	}
	return title
}
