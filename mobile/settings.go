package main

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// settingsTabs are the four tabs of the phone's settings dialog.
var settingsTabs = []struct{ Key, Label string }{
	{"general", "通用"},
	{"model", "模型"},
	{"security", "安全"},
	{"usage", "用量"},
}

// remoteToolWhitelist is the set of remote tools the desktop registers
// (remote.ToolScopes()); the security tab shows it read-only and the
// archtest gate keeps it equal to that single source. A device still only
// reaches the tools its own scopes allow.
var remoteToolWhitelist = []string{
	"yy_ask",
	"yy_turn",
	"yy_approve",
	"yy_answer",
	"yy_cancel",
	"yy_screen",
	"yy_llm_list",
	"yy_llm_pick",
	"yy_list_sessions",
	"yy_read_session",
	"yy_search_sessions",
	"yy_read_file",
	"yy_search",
	"yy_now",
	"yy_write_file",
	"yy_edit_file",
	"yy_bash",
}

// openSettings opens the settings dialog on its general tab.
func (a *app) openSettings() {
	a.closeErr()
	a.settingsTab.Set("general")
	a.settingsOpen.Set(true)
}

// closeSettings closes the settings dialog. Appearance and other choices
// apply as they are made, so there is nothing to save on close.
func (a *app) closeSettings() {
	a.settingsOpen.Set(false)
}

// settingsDialog is the phone's settings: general (appearance, device,
// workspace), models (read-only list), security (read-only red lines) and
// usage (not wired to a remote endpoint, so no numbers are shown).
func (a *app) settingsDialog() {
	ui.Dialog(a.settingsOpen, func(panel ui.Element) {
		ui.Column().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Text("设置").Style(s.FontSize(17), s.FontWeight(s.Bold), s.TextColor(s.Palette.Text))
				ui.Spacer()
				ui.Button("完成").OnClick(a.closeSettings).Style(s.Height(34), s.Padding(0, 12), s.Radius(9),
					s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
					s.TextColor(s.Palette.Text), s.FontSize(12.5))
			})
			ui.Dynamic(func() {
				ui.Row().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
					for _, tab := range settingsTabs {
						tab := tab
						a.settingsTabButton(tab.Key, tab.Label)
					}
				})
			})
			ui.ScrollView().Style(s.Width(s.Fill), s.MaxHeight(430)).Children(func() {
				ui.DynamicOn(a.settingsTab.Get, func(tab string) {
					switch tab {
					case "model":
						a.settingsModelPane()
					case "security":
						a.settingsSecurityPane()
					case "usage":
						a.settingsUsagePane()
					default:
						a.settingsGeneralPane()
					}
				})
			})
		})
	})
}

// settingsTabButton is one tab of the settings dialog.
func (a *app) settingsTabButton(key, label string) {
	on := a.settingsTab.Get() == key
	ui.ButtonBase().Label("页签"+label).OnClick(func() { a.settingsTab.Set(key) }).
		Style(s.Grow(1), s.Height(34), s.Radius(9), s.Align(s.Center), s.Justify(s.Center),
			s.Background(func() s.Color {
				if on {
					return s.Palette.SurfaceHover
				}
				return s.Palette.Surface
			}),
			s.BorderWidth(1), s.BorderColor(func() s.Color {
				if on {
					return s.Palette.Accent
				}
				return s.Palette.Border
			}), s.Cursor(s.CursorPointer)).Children(func() {
		ui.Text(label).Style(s.FontSize(12.5), s.FontWeight(s.Medium), s.TextColor(func() s.Color {
			if on {
				return s.Palette.Text
			}
			return s.Palette.TextMuted
		}))
	})
}

// settingsSection is a small heading inside a settings pane.
func (a *app) settingsSection(label string) {
	ui.Text(label).Style(s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(s.Palette.TextMuted))
}

// settingsGeneralPane is the general tab: the appearance choice, the paired
// device, the pinned fingerprint, the read-only workspace and the re-pair /
// remove actions.
func (a *app) settingsGeneralPane() {
	ui.Column().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
		a.settingsSection("外观")
		ui.Dynamic(func() {
			mode := a.theme.Get()
			ui.Row().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
				for _, opt := range []struct{ Key, Label string }{
					{"system", "跟随系统"},
					{"light", "浅色"},
					{"dark", "深色"},
				} {
					opt := opt
					on := mode == opt.Key
					ui.ButtonBase().Label("外观 "+opt.Label).OnClick(func() { a.setTheme(opt.Key) }).
						Style(s.Grow(1), s.Height(36), s.Radius(10), s.Align(s.Center), s.Justify(s.Center),
							s.Background(func() s.Color {
								if on {
									return s.Palette.Accent
								}
								return s.Palette.Surface
							}),
							s.BorderWidth(1), s.BorderColor(func() s.Color {
								if on {
									return s.Palette.Accent
								}
								return s.Palette.Border
							}), s.Cursor(s.CursorPointer)).Children(func() {
						ui.Text(opt.Label).Style(s.FontSize(12.5), s.FontWeight(s.Medium), s.TextColor(func() s.Color {
							if on {
								return s.Palette.AccentText
							}
							return s.Palette.Text
						}))
					})
				}
			})
		})
		a.settingsSection("当前设备")
		ui.Text(func() string {
			if d := strings.TrimSpace(a.deviceLine.Get()); d != "" {
				return "设备：" + d
			}
			if strings.TrimSpace(a.save.Name) != "" {
				return "设备：" + a.save.Name
			}
			return "设备：未命名"
		}).Style(bodyText)
		ui.Text(func() string {
			if fp := strings.TrimSpace(a.fpLabel.Get()); fp != "" {
				return "证书指纹：" + fp
			}
			return "证书指纹：尚未固定"
		}).Style(mutedText)
		a.settingsSection("工作区")
		ui.Text("远程工作区 · 只读").Style(bodyText)
		ui.Text("手机端只读展示桌面端的远程工作区；切换工作区、工作树与文件改动请在桌面端操作。").Style(mutedText)
		ui.Row().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
			ui.Button("修改地址/重新配对").OnClick(a.reconnectForm).Style(s.Grow(1), s.Height(38), s.Radius(10),
				s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.TextColor(s.Palette.Text))
			ui.Button("移除本设备").OnClick(a.requestRemove).Style(s.Grow(1), s.Height(38), s.Radius(10),
				s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.TextColor(s.Palette.Danger))
		})
	})
}

// settingsModelPane is the models tab: the desktop's configured models and
// which one the current chat uses, read-only. Switching happens in the
// model sheet from the composer's model pill.
func (a *app) settingsModelPane() {
	ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
		a.settingsSection("当前会话的模型")
		ui.Text(func() string {
			if n := a.modelName.Get(); n != "" {
				return "当前模型：" + n
			}
			return "尚未选择模型"
		}).Style(bodyText)
		ui.Dynamic(func() {
			ms := a.models.Get()
			cur := a.modelCur.Get()
			if len(ms) == 0 {
				ui.Text("桌面端没有配置可选模型。").Style(mutedText)
				return
			}
			for _, m := range ms {
				m := m
				current := m.ID == cur || m.Active && cur == ""
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Padding(8, 10), s.Radius(10),
					s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(func() s.Color {
						if current {
							return s.Palette.Accent
						}
						return s.Palette.Border
					})).Children(func() {
					ui.Text(modelLabel(m)).Style(s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(s.Palette.Text), s.Grow(1), s.MaxLines(1))
					if m.Model != "" {
						ui.Text(m.Model).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.MaxLines(1))
					}
					if current {
						ui.Text("当前").Style(s.FontSize(11), s.FontWeight(s.Medium), s.TextColor(s.Palette.Accent))
					}
				})
			}
		})
		ui.Text("仅影响当前会话 · 从下一回合生效；切换请在对话页发送键左侧的模型按钮中选择。").Style(mutedText)
		ui.Text("端点与密钥只在桌面端，不会下发到手机。").Style(mutedText)
	})
}

// settingsSecurityPane is the security tab: the red lines the phone cannot
// change, shown read-only.
func (a *app) settingsSecurityPane() {
	ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
		a.settingsSection("审批")
		ui.Text("审批模式由桌面端决定，手机端不能修改。").Style(bodyText)
		ui.Text("远程审批没有「记住允许」").Style(bodyText)
		a.settingsSection("写入与桌面控制")
		ui.Text("受桌面端审批、红线与 OS 沙箱约束；手机端只发起请求。").Style(mutedText)
		a.settingsSection("远程工具白名单")
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(6)).Children(func() {
			for _, name := range remoteToolWhitelist {
				ui.Text(name).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.Padding(2, 7),
					s.Radius(6), s.BorderWidth(1), s.BorderColor(s.Palette.Border))
			}
		})
		ui.Text("端点与密钥只在桌面端。").Style(mutedText)
	})
}

// settingsUsagePane is the usage tab: remote usage statistics are not
// wired to an endpoint, so the pane says so instead of showing numbers.
func (a *app) settingsUsagePane() {
	ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
		a.settingsSection("用量统计")
		ui.Text("远程用量统计尚未接入，手机端不显示估算数字。").Style(mutedText)
		ui.Text("真实用量请回桌面端查看。").Style(mutedText)
	})
}
