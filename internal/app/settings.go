package app

import (
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"yy/internal/mcp"
)

// The pages of the settings dialog, in the order of its navigation.
const (
	settingsGeneralTab = iota
	settingsModelTab
	settingsSecurityTab
	settingsUsageTab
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

// toolCallsKey is the settings key of a per-turn tool call budget: the
// number as text, or "-1" for unlimited.
func toolCallsKey(n int) string { return strconv.Itoa(n) }

// toolCallOptions are the per-turn tool call budgets the settings offer;
// a configured value outside the tiers is kept as an option of its own.
func (a *app) toolCallOptions() []choiceOption {
	opts := []choiceOption{
		{strconv.Itoa(30), "30"},
		{strconv.Itoa(DefaultToolCallsPerTurn), strconv.Itoa(DefaultToolCallsPerTurn)},
		{strconv.Itoa(120), "120"},
		{strconv.Itoa(toolCallsUnlimited), tr("Unlimited", "不限")},
	}
	if v := a.fToolCalls.Peek(); v != "" {
		known := false
		for _, o := range opts {
			if o.key == v {
				known = true
				break
			}
		}
		if !known {
			opts = append(opts, choiceOption{v, v})
		}
	}
	return opts
}

// settingsTitle is the heading of the page on show.
func (a *app) settingsTitle() string {
	switch a.settingsTab.Get() {
	case settingsModelTab:
		return tr("Model", "模型")
	case settingsSecurityTab:
		return tr("Security", "安全")
	case settingsUsageTab:
		return tr("Token usage", "Token 消耗")
	}
	return tr("General", "通用")
}

// settingsDialog is the sheet the settings are set in: the pages down the
// left, the page on show to the right. Its title bar moves it, its corner
// grip resizes it, and it stays inside the window.
func (a *app) settingsDialog() {
	st := a.settingsState()
	// The window's size as it is now: the sheet is centered and kept
	// inside it at the default size when it has no place of its own yet.
	winSize := func() ui.Size {
		if a.c != nil {
			if sz := a.c.Size().Get(); sz.Width > 0 && sz.Height > 0 {
				return sz
			}
		}
		return ui.Size{Width: 1120, Height: 760}
	}
	box := func() settingsBox { return clampSettingsBox(st.box.Get(), winSize()) }
	ui.DialogBase(a.open, func(back, panel ui.Element) {
		back.Style(s.Background(s.RGBA(0, 0, 0, 0.4)), s.Align(s.Start), s.Justify(s.Start))
		panel.Style(s.Width(func() float32 { return box().W }),
			s.Height(func() float32 { return box().H }),
			s.MarginLeft(func() float32 { return box().X }),
			s.MarginTop(func() float32 { return box().Y }),
			s.Padding(0), s.Gap(0), s.Background(bgCard),
			s.Radius(18), s.BorderWidth(1), s.BorderColor(fgLine), s.Overflow(s.Clip))
		ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0)).Children(func() {
			// The navigation: the search box over one button per page, the
			// page on show lit; a search shows its results in their place.
			ui.Column().Style(s.Width(168), s.Height(s.Fill), s.Padding(14, 10), s.Gap(4),
				s.Background(bgSidebar), s.BorderWidth(0, 1, 0, 0), s.BorderColor(fgLine)).Children(func() {
				ui.Text(tr("Settings", "设置")).Style(s.FontSize(11), s.FontWeight(s.Semibold),
					s.LetterSpacing(0.6), s.TextColor(fgFaint), s.Padding(4, 8))
				a.settingsSearchBox()
				ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
					ui.Dynamic(func() {
						if q := strings.TrimSpace(a.settingsQuery.Get()); q != "" {
							a.settingsResults(q)
							return
						}
						// The buttons are a column of their own: a dynamic
						// block does not pass the outer gap down, so without
						// it the navigation rows touch each other.
						ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
							a.settingsNav(tr("General", "通用"), settingsGeneralTab)
							a.settingsNav(tr("Model", "模型"), settingsModelTab)
							a.settingsNav(tr("Security", "安全"), settingsSecurityTab)
							a.settingsNav(tr("Usage", "用量"), settingsUsageTab)
						})
					})
				})
			})
			// The page on show, with its heading and the actions. The
			// heading row moves the sheet while the pointer holds it.
			ui.Column().Style(s.Grow(1), s.Height(s.Fill), s.MinWidth(0), s.MinHeight(0)).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Height(46), s.Align(s.Center), s.Padding(0, 18),
					s.BorderWidth(0, 0, 1, 0), s.BorderColor(fgLine)).
					OnPointer(func(ev ui.PointerEvent) { st.dragSettings(ev, winSize) }).
					Children(func() {
						ui.Text(func() string { return a.settingsTitle() }).
							Style(s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(fgText))
					})
				ui.TabPanels(a.settingsTab, a.settingsGeneral, a.settingsModel, a.settingsSecurity, a.settingsUsage).
					Style(s.Grow(1), s.MinHeight(0))
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.End), s.Gap(8), s.Padding(12, 18),
					s.BorderWidth(1, 0, 0, 0), s.BorderColor(fgLine)).Children(func() {
					ui.Button(tr("Cancel", "取消")).OnClick(a.cancelSettings)
					ui.PrimaryButton(tr("Save", "保存")).OnClick(a.saveSettings)
				})
			})
		})
		// The corner grip: dragging it resizes the sheet. It draws nothing:
		// only the resize pointer tells the pointer is over it.
		ui.Box().Style(settingsGripStyle()).
			Label(tr("Resize settings", "调整设置窗口大小")).
			OnPointer(func(ev ui.PointerEvent) { st.resizeSettings(ev, winSize) })
	})
}

// settingsNav is one button of the settings navigation, the page on show
// filled behind its label.
func (a *app) settingsNav(label string, tab int) {
	ui.ButtonBase().Label(label).OnClick(func() {
		if tab == settingsUsageTab {
			a.refreshUsage()
		}
		if tab == settingsSecurityTab {
			a.securityTab.Set(securityPolicyTab)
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

// settingsModel is the page of the configured models, the speech-to-text
// endpoint, the MCP servers, the skills provider and the long-term memory.
// Auto-compact lives in the context panel under the composer, not here.
func (a *app) settingsModel() {
	settingsPage(func() {
		settingsCard(tr("Models", "模型"), a.settingsModels)
		settingsCard(tr("Speech-to-text", "语音转写"), func() {
			a.modelText(tr("Speech-to-text base URL", "语音转写接口地址"), tr("e.g. https://api.openai.com/v1 · optional", "示例 https://api.openai.com/v1 · 可选"), a.fSTTBase, "https://api.openai.com/v1", false)
			a.modelText(tr("Speech-to-text model", "语音转写模型"), tr("e.g. whisper-1 · optional", "示例 whisper-1 · 可选"), a.fSTTModel, "whisper-1", false)
			a.modelText(tr("Speech-to-text API key", "语音转写 API 密钥"), tr("e.g. sk-… · optional", "示例 sk-… · 可选"), a.fSTTKey, "sk-…", true)
		})
		settingsCard(tr("MCP servers", "MCP 服务"), a.settingsMCP)
		settingsCard(tr("Skills", "技能"), a.settingsSkills)
		settingsCard(tr("Long-term memory", "长期记忆"), a.settingsMemory)
		settingsCard(tr("Tools", "工具"), a.settingsTools)
	})
}

// approvalLogPreview is how many approval records the card lists before
// offering to show the rest.
const approvalLogPreview = 10

// settingsApprovalLog shows the approval records in a card that starts
// folded: its heading holds the count and Clear log, and opening it lists
// the newest records first.
func (a *app) settingsApprovalLog() {
	open := ui.NewSignal(false)
	showAll := ui.NewSignal(false)
	ui.Dynamic(func() {
		recs := a.approvals.Get()
		if len(recs) == 0 {
			settingsCard(tr("Approval log", "审批记录"), func() {
				ui.Text(tr("No approval records yet.", "暂无审批记录。")).Style(s.FontSize(11.5), s.TextColor(fgFaint))
			})
			return
		}
		settingsCardOpen(tr("Approval log", "审批记录"), recordCountText(len(recs)), func() {
			ui.Button(tr("Clear log", "清空记录")).OnClick(a.clearApprovals)
		}, open, func() {
			ui.Dynamic(func() {
				recs := a.approvals.Get()
				shown := recs
				if !showAll.Get() && len(shown) > approvalLogPreview {
					shown = shown[:approvalLogPreview]
				}
				for _, rec := range shown {
					a.approvalRow(rec)
				}
				if len(recs) > approvalLogPreview {
					label := tr("Show all ", "显示全部 ") + itoa(len(recs)) + tr(" records", " 条")
					if showAll.Get() {
						label = tr("Show less", "收起")
					}
					ui.Button(label).OnClick(func() { showAll.Set(!showAll.Peek()) })
				}
			})
		})
	})
}

// settingsAuditLog shows the newest audit trail entries in a card that
// starts folded, with the export button in its heading: each entry is a
// card of its own, the time and the tool above what happened.
func (a *app) settingsAuditLog() {
	open := ui.NewSignal(false)
	items := auditRecentItems(8)
	if len(items) == 0 {
		settingsCard(tr("Audit log", "审计日志"), func() {
			ui.Text(tr("No audit records yet.", "暂无审计记录。")).Style(s.FontSize(11.5), s.TextColor(fgFaint))
		})
		return
	}
	settingsCardOpen(tr("Audit log", "审计日志"), recordCountText(len(items)), func() {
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
	}, open, func() {
		for _, it := range items {
			ui.Column().Style(s.Width(s.Fill), s.Gap(3), s.Padding(8, 10), s.Radius(8),
				s.Background(bgCard), s.BorderWidth(1), s.BorderColor(fgLine)).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Text(it.Time).Style(s.FontSize(12.5), s.FontWeight(s.Medium), s.TextColor(fgText), s.NoShrink(true))
					ui.Text(it.Tool).Style(s.FontSize(12.5), s.TextColor(fgText), s.MaxLines(1), s.MinWidth(0), s.Shrink(1))
				})
				if it.Detail != "" {
					ui.Text(it.Detail).Style(s.FontSize(12), s.TextColor(fgMuted), s.MaxLines(2))
				}
			})
		}
	})
}

// approvalRow is one record of the approval log: the tool, its time, its
// mode and what was decided on the first line, and what the call was on
// the second.
func (a *app) approvalRow(rec approvalRecord) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(3), s.Padding(8, 10), s.Radius(10),
		s.Background(bgCard), s.BorderWidth(1), s.BorderColor(fgLine)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Text(rec.Tool).Style(s.FontSize(12.5), s.FontWeight(s.Medium), s.TextColor(fgText),
				s.MaxLines(1), s.MinWidth(0), s.Shrink(1))
			ui.Text(rec.Time.Local().Format("2006-01-02 15:04:05")).
				Style(s.FontSize(11), s.TextColor(fgFaint), s.NoShrink(true))
			if rec.Mode != "" {
				ui.Text(modeTitleName(rec.Mode)).Style(s.FontSize(11), s.TextColor(fgFaint), s.NoShrink(true))
			}
			ui.Spacer()
			ui.Text(approvalDecisionText(rec)).
				Style(s.FontSize(11), s.TextColor(approvalDecisionColor(rec.Decision)), s.NoShrink(true))
		})
		if rec.Label != "" {
			ui.Text(rec.Label).Style(s.FontSize(11.5), s.TextColor(fgMuted), s.MaxLines(2))
		}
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
	if rec.Standing {
		b.WriteString(tr(" · always", " · 始终允许"))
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

// selectField is a labeled drop-down row of the settings dialog: the name
// at the left and the drop-down at the right.
func (a *app) selectField(label string, value *ui.Signal[string], options []string, name func(string) string) {
	settingsRow(label, func() {
		ui.SelectNamed(value, options, name).Style(s.Width(150), s.Height(32), s.Radius(9), s.Padding(4, 9),
			s.Background(bgCard), s.BorderWidth(1), s.BorderColor(fgBorder), s.FontSize(13),
			s.Justify(s.Center), s.Gap(6))
	})
}

// settingsMCP lists the configured MCP servers, each with its own switch, and
// the mount switch.
func (a *app) settingsMCP() {
	names := mcpServerNames(a.cfg.MCPServers)
	if len(names) == 0 {
		ui.Text(tr("No MCP servers configured.", "尚未配置 MCP 服务。")).
			Style(s.FontSize(11.5), s.TextColor(fgFaint))
	} else {
		for _, name := range names {
			summary := mcpServerSummary(name, a.cfg.MCPServers[name])
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12)).Children(func() {
				ui.Text("· "+summary).
					Style(s.FontSize(11.5), s.TextColor(fgMuted), s.MaxLines(1), s.Grow(1))
				if sig := a.fMCPEnabled[name]; sig != nil {
					settingsSwitch(sig, name)
				}
			})
		}
	}
	ui.Checkbox(a.fMCPMount, tr("Mount MCP tools", "挂载 MCP 工具"))
}

// mcpEnabledSignals makes one switch per configured server, set from the
// config: a missing enabled field means on.
func mcpEnabledSignals(servers map[string]mcp.Server) map[string]*ui.Signal[bool] {
	out := make(map[string]*ui.Signal[bool], len(servers))
	for name, srv := range servers {
		out[name] = ui.NewSignal(srv.EnabledOn())
	}
	return out
}

// syncMCPEnabledSignals fills the per-server switches from the config when
// the settings dialog opens, including servers added while yy runs.
func (a *app) syncMCPEnabledSignals() {
	if a.fMCPEnabled == nil {
		a.fMCPEnabled = map[string]*ui.Signal[bool]{}
	}
	for name, srv := range a.cfg.MCPServers {
		sig := a.fMCPEnabled[name]
		if sig == nil {
			a.fMCPEnabled[name] = ui.NewSignal(srv.EnabledOn())
			continue
		}
		sig.Set(srv.EnabledOn())
	}
}

// settingsSkills is the skills provider switch.
func (a *app) settingsSkills() {
	ui.Checkbox(a.fSkillsProv, tr("Use the skills provider", "使用技能提供器"))
}

// textField is a labeled input of the settings dialog.
func (a *app) textField(label string, value *ui.Signal[string], placeholder string, password bool) {
	ui.Column().Style(s.Gap(6)).Children(func() {
		ui.Text(label).Style(s.FontSize(12), s.TextColor(fgMuted))
		input := ui.TextInput(value).Placeholder(placeholder)
		if password {
			input.Password(true)
		}
		input.Style(s.Height(32), s.Padding(4, 9), s.Radius(9), s.Background(bgCard),
			s.BorderWidth(1), s.BorderColor(fgBorder), s.FontSize(13), s.TextColor(fgText))
	})
}

// modelField is one three-column row of the model page: the name, the control
// and a hint with an example and whether the value is required.
func modelField(label, hint string, control func()) {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12)).Children(func() {
		ui.Text(label).Style(s.FontSize(12.5), s.TextColor(fgText), s.Width(160), s.NoShrink(true), s.MaxLines(2))
		ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(control)
		ui.Text(hint).Style(s.FontSize(11.5), s.TextColor(fgFaint), s.Width(200), s.NoShrink(true), s.MaxLines(2))
	})
}

// modelText is an input row of the model page.
func (a *app) modelText(label, hint string, value *ui.Signal[string], placeholder string, password bool) {
	modelField(label, hint, func() {
		input := ui.TextInput(value).Placeholder(placeholder)
		if password {
			input.Password(true)
		}
		input.Style(s.Width(s.Fill), s.Height(32), s.Padding(4, 9), s.Radius(9), s.Background(bgCard),
			s.BorderWidth(1), s.BorderColor(fgBorder), s.FontSize(13), s.TextColor(fgText))
	})
}
