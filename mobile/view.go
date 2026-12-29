package main

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"yy/internal/ui/kit"
)

var (
	fillStyle = s.Of(s.Width(s.Fill), s.Height(s.Fill))
	pageStyle = s.Of(s.Width(s.Fill), s.Padding(18, 16, 18, 24), s.Gap(12))
	mutedText = s.Of(s.FontSize(12.5), s.TextColor(s.Palette.TextMuted))
	bodyText  = s.Of(s.FontSize(14), s.TextColor(s.Palette.Text))
	cardStyle = s.Of(s.Width(s.Fill), s.Padding(12), s.Gap(6), s.Radius(12), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border))
)

// view is the window's root: one screen at a time, picked by a.screen, plus
// the dialogs that can open over any of them.
func (a *app) view() {
	a.ctx = ui.Current()
	// yy's own palettes, the same the desktop uses, in light and dark; the
	// appearance source picked in the app decides which one shows.
	a.ctx.SetThemes(kit.LightTheme(), kit.DarkTheme())
	ui.Column().Style(fillStyle, s.Background(s.Palette.Background)).Children(func() {
		ui.DynamicOn(a.screen.Get, func(sc string) {
			switch sc {
			case "sessions":
				a.sessionsView()
			case "chat":
				a.chatView()
			case "scan":
				a.scanView()
			default:
				a.pairView()
			}
		})
		a.errDialog()
		a.removeDialog()
		a.modelDialog()
		a.settingsDialog()
	})
}

// themeButton cycles the appearance: follow the phone, light, dark.
func (a *app) themeButton() {
	ui.Button(func() string {
		switch a.theme.Get() {
		case "light":
			return "外观：浅色"
		case "dark":
			return "外观：深色"
		default:
			return "外观：跟随系统"
		}
	}).OnClick(a.cycleTheme)
}

// input is one labelled text field of the pairing form.
func (a *app) input(label, placeholder string, value *ui.Signal[string], kb ui.KeyboardKind) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
		ui.Text(label).Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted))
		in := ui.TextInput(value)
		in.Placeholder(placeholder)
		in.Label(label)
		in.Keyboard(kb)
		in.Style(s.Width(s.Fill), s.Height(40), s.Padding(8, 10), s.Radius(9),
			s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
			s.FontSize(15), s.TextColor(s.Palette.Text))
	})
}

// pairView is the first screen: scan or paste a pairing link, or fill in the
// desktop address, pairing code, device name and optional relay route.
func (a *app) pairView() {
	ui.ScrollView().Style(fillStyle).Children(func() {
		ui.Column().Style(pageStyle).Children(func() {
			ui.Text("yy 远程").Style(s.FontSize(26), s.FontWeight(s.Bold), s.TextColor(s.Palette.Text))
			ui.Text("连接电脑上的 yy。最快的方法是在桌面端打开 设置 › 安全 › 信任与记录 ›「远程接管」，启用并保存后点「扫码连接」扫描卡片上的二维码，或复制配对链接粘贴到这里；也可以手动填写下面的监听地址与 6 位配对码。同一 Wi-Fi 或热点可直接连接；不在同一网络时，把卡片上的中继地址与主机密钥也填在下面。").Style(mutedText)
			ui.Row().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
				ui.PrimaryButton("扫码连接").OnClick(a.startScan).Style(s.Grow(1), s.Height(44), s.Radius(10))
				ui.Button("粘贴配对链接").OnClick(a.pastePairLink).Style(s.Grow(1), s.Height(44), s.Radius(10),
					s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.TextColor(s.Palette.Text))
			})
			a.input("桌面地址", "192.168.1.3:8765", a.fAddr, ui.KeyboardURL)
			a.input("配对码", "6 位数字", a.fCode, ui.KeyboardNumber)
			a.input("设备名称", "我的手机", a.fName, ui.KeyboardDefault)
			a.input("中继地址（可选，外网时填）", "https://relay.example.com", a.fRelayURL, ui.KeyboardURL)
			a.input("主机密钥（可选，外网时填）", "桌面端卡片上的 43 位主机密钥", a.fRelayHostKey, ui.KeyboardDefault)
			a.input("中继令牌（可选）", "中继的 RELAY_TOKEN，没有则留空", a.fRelayToken, ui.KeyboardDefault)
			// KeepFocus: pressing the button must not blur the field first,
			// or the soft keyboard closes and the layout shifts before the
			// finger lifts, losing the tap.
			ui.PrimaryButton("配对并连接").Disabled(func() bool { return a.busy.Get() }).
				Style(s.Width(s.Fill), s.Height(44)).OnClick(a.doPair).KeepFocus()
			ui.Dynamic(func() {
				if a.save.DeviceID == "" || a.save.Token == "" {
					return
				}
				ui.Button("用已保存的设备重连").Disabled(func() bool { return a.busy.Get() }).
					Style(s.Width(s.Fill), s.Height(40), s.Radius(10),
						s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.TextColor(s.Palette.Text)).
					OnClick(a.reconnectWithForm)
			})
			ui.Dynamic(func() {
				if txt := a.status.Get(); txt != "" {
					ui.Text(txt).Style(mutedText)
				}
			})
			ui.DynamicOn(a.fpLabel.Get, func(fp string) {
				if fp != "" {
					ui.Text("证书指纹（应与桌面端卡片显示的一致）：").Style(mutedText)
					ui.Text(fp).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
				}
			})
			a.themeButton()
		})
	})
}

// scanView is the QR scanner: the camera preview, what to do with it, and a
// paste fallback for phones or builds without a camera.
func (a *app) scanView() {
	ui.Column().Style(fillStyle).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Padding(12, 12, 12, 8)).Children(func() {
			ui.Button("取消").OnClick(a.closeScan)
			ui.Text("扫码连接").Style(s.FontSize(18), s.FontWeight(s.Semibold), s.TextColor(s.Palette.Text))
		})
		ui.Dynamic(func() {
			if a.scan != nil && a.scan.cam != nil {
				ui.WebView(a.scan.cam).Style(s.Width(s.Fill), s.Grow(1))
			}
		})
		ui.Dynamic(func() {
			note := a.scanNote.Get()
			if note == "" {
				note = "把桌面端「远程接管」卡片上的二维码放进取景框，识别后会自动填入地址与配对码并连接。"
			}
			ui.Text(note).Style(s.Padding(14, 12), mutedText)
		})
		ui.Row().Style(s.Width(s.Fill), s.Padding(12, 12, 12, 20), s.Gap(8)).Children(func() {
			ui.PrimaryButton("粘贴配对链接").OnClick(a.pastePairLink).Style(s.Grow(1), s.Height(44), s.Radius(10))
			ui.Button("手动输入").OnClick(a.closeScan).Style(s.Height(44), s.Padding(12, 16), s.Radius(10),
				s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.TextColor(s.Palette.Text))
		})
	})
}

// errDialog is the app's error dialog: a title, what happened, and buttons
// that offer what can be done about it (retry, switch model, re-pair).
func (a *app) errDialog() {
	ui.Dialog(a.errOpen, func(panel ui.Element) {
		ui.DynamicOn(a.errSig.Get, func(info *errInfo) {
			if info == nil {
				return
			}
			ui.Text(info.Title).Style(s.FontSize(16), s.FontWeight(s.Bold), s.TextColor(s.Palette.Text))
			ui.Text(info.Text).Style(bodyText)
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Justify(s.End), s.Gap(8)).Children(func() {
				for _, act := range info.Actions {
					act := act
					btn := ui.Button(act.Label).Style(s.Height(38), s.Padding(10, 14), s.Radius(9),
						s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border))
					if act.Destructive {
						btn.Style(s.TextColor(s.Palette.Danger))
					} else {
						btn.Style(s.TextColor(s.Palette.Text))
					}
					btn.OnClick(func() {
						a.closeErr()
						if act.Fn != nil {
							act.Fn()
						}
					})
				}
			})
		})
	})
}

// removeDialog asks before removing this device from the desktop.
func (a *app) removeDialog() {
	ui.Dialog(a.rmOpen, func(panel ui.Element) {
		ui.Text("移除本设备？").Style(s.FontSize(16), s.FontWeight(s.Bold), s.TextColor(s.Palette.Text))
		ui.Text("这会从桌面端吊销这台手机的令牌，并清除本机的配对信息。桌面端不可达时，也可以在接下来的提示里选择只在本机移除配对。").Style(bodyText)
		ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(8)).Children(func() {
			ui.Button("取消").Disabled(func() bool { return a.rmBusy.Get() }).
				OnClick(func() { a.rmOpen.Set(false) }).
				Style(s.Height(38), s.Padding(10, 14), s.Radius(9),
					s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.TextColor(s.Palette.Text))
			ui.Button(func() string {
				if a.rmBusy.Get() {
					return "正在移除…"
				}
				return "确认移除"
			}).Disabled(func() bool { return a.rmBusy.Get() }).
				OnClick(a.removeSelf).
				Style(s.Height(38), s.Padding(10, 14), s.Radius(9), s.TextColor(s.Palette.Danger),
					s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border))
		})
	})
}

// modelDialog is the model sheet: the desktop's configured models for the
// chat on screen, which one is current, and a retry when the list failed.
// It opens from the model pill in the composer dock, left of send.
func (a *app) modelDialog() {
	ui.Dialog(a.modelOpen, func(panel ui.Element) {
		ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
				ui.Row().Style(s.Width(30), s.Height(30), s.Shrink(0), s.Radius(9), s.Background(s.Palette.Background),
					s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					ui.Icon(kit.AssistantIcon).Style(s.FontSize(15), s.TextColor(s.Palette.Accent))
				})
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(1)).Children(func() {
					ui.Text("选择模型").Style(s.FontSize(15.5), s.FontWeight(s.Bold), s.TextColor(s.Palette.Text))
					ui.Text("仅影响当前会话 · 从下一回合生效").Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
				})
			})
			ui.Dynamic(func() {
				if a.modelLoading.Get() && len(a.models.Get()) == 0 {
					ui.Text("正在读取模型…").Style(mutedText)
				}
				if errMsg := a.modelErr.Get(); errMsg != "" {
					ui.Text("读取模型失败："+errMsg).Style(s.FontSize(12.5), s.TextColor(s.Palette.Danger))
					c := a.client()
					if c != nil {
						ui.Button("重试").OnClick(func() { a.loadModels(c, a.sessionID.Peek(), a.gen.Load()) }).
							Style(s.Height(36), s.Padding(10, 14), s.Radius(9))
					}
				}
				ms := a.models.Get()
				cur := a.modelCur.Get()
				if len(ms) == 0 && !a.modelLoading.Get() && a.modelErr.Get() == "" {
					ui.Text("桌面端没有配置可选模型。").Style(mutedText)
				}
				for _, m := range ms {
					m := m
					current := m.ID == cur || m.Active && cur == ""
					ui.ButtonBase().Label(modelLabel(m)).Disabled(func() bool { return a.modelBusy.Get() }).
						OnClick(func() { a.pickModel(m.ID) }).
						Style(s.Width(s.Fill), s.Height(46), s.Padding(0, 12), s.Radius(12),
							s.Align(s.Center), s.Justify(s.Start), s.Gap(10),
							s.Background(func() s.Color {
								if current {
									return s.Palette.Background
								}
								return s.Palette.Surface
							}),
							s.BorderWidth(1), s.BorderColor(func() s.Color {
								if current {
									return s.Palette.Accent
								}
								return s.Palette.Border
							}), s.Cursor(s.CursorPointer)).Children(func() {
						ui.Row().Style(s.Width(18), s.Height(18), s.Shrink(0), s.Radius(9), s.Align(s.Center), s.Justify(s.Center),
							s.BorderWidth(1.5), s.BorderColor(func() s.Color {
								if current {
									return s.Palette.Accent
								}
								return s.Palette.TextMuted
							}), s.Background(func() s.Color {
								if current {
									return s.Palette.Accent
								}
								return s.Transparent
							})).Children(func() {
							if current {
								ui.Box().Style(s.Width(6), s.Height(6), s.Radius(3), s.Background(s.Palette.AccentText))
							}
						})
						ui.Text(modelLabel(m)).Style(s.FontSize(13.5), s.FontWeight(s.Medium), s.Grow(1), s.MinWidth(0),
							s.MaxLines(1), s.TextColor(s.Palette.Text))
						if m.Model != "" {
							ui.Text(m.Model).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.MaxLines(1))
						}
						if current {
							ui.Text("当前").Style(s.FontSize(11), s.FontWeight(s.Medium), s.TextColor(s.Palette.Accent))
						}
					})
				}
			})
			ui.Text("其他模型…（在桌面端 设置 › 模型 添加）").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
			ui.Text("运行中切换会排到下一回合，不打断当前回合与已发出的审批；模型列表来自桌面端已配置的条目，密钥不会下发到手机。").
				Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
			ui.Row().Style(s.Width(s.Fill), s.Justify(s.End)).Children(func() {
				ui.Button("关闭").OnClick(func() { a.modelOpen.Set(false) }).
					Style(s.Height(38), s.Padding(10, 14), s.Radius(9),
						s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.TextColor(s.Palette.Text))
			})
		})
	})
}

// modelButtonLabel names the model button: the current model, or 模型.
func (a *app) modelButtonLabel() string {
	if n := a.modelName.Get(); n != "" {
		return "模型：" + n
	}
	return "模型"
}
