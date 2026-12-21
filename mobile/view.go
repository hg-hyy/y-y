package main

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"yy/internal/remoteclient"
)

var (
	fillStyle = s.Of(s.Width(s.Fill), s.Height(s.Fill))
	pageStyle = s.Of(s.Width(s.Fill), s.Padding(18, 16, 18, 24), s.Gap(12))
	mutedText = s.Of(s.FontSize(12.5), s.TextColor(s.Palette.TextMuted))
	bodyText  = s.Of(s.FontSize(14), s.TextColor(s.Palette.Text))
	cardStyle = s.Of(s.Width(s.Fill), s.Padding(12), s.Gap(6), s.Radius(12), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border))
)

// view is the window's root: one screen at a time, picked by a.screen.
func (a *app) view() {
	a.ctx = ui.Current()
	ui.Column().Style(fillStyle, s.Background(s.Palette.Background)).Children(func() {
		ui.DynamicOn(a.screen.Get, func(sc string) {
			switch sc {
			case "sessions":
				a.sessionsView()
			case "chat":
				a.chatView()
			default:
				a.pairView()
			}
		})
	})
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

// pairView is the first screen: desktop address, pairing code, device name,
// and — when the phone is on another network — the optional relay route.
func (a *app) pairView() {
	ui.ScrollView().Style(fillStyle).Children(func() {
		ui.Column().Style(pageStyle).Children(func() {
			ui.Text("yy 远程").Style(s.FontSize(26), s.FontWeight(s.Bold), s.TextColor(s.Palette.Text))
			ui.Text("连接电脑上的 yy。在桌面端打开 设置 › 安全 › 信任与记录 ›「远程接管」，启用并保存后，把监听地址与 6 位配对码填在这里。同一 Wi-Fi 或热点可直接连接；不在同一网络时，桌面端填写中继地址并启用后，把卡片上的中继地址与主机密钥也填在下面。").Style(mutedText)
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
				if txt := a.status.Get(); txt != "" {
					ui.Text(txt).Style(mutedText)
				}
			})
			ui.Dynamic(func() {
				if fp := a.fpLabel.Get(); fp != "" {
					ui.Text("证书指纹（应与桌面端卡片显示的一致）：").Style(mutedText)
					ui.Text(fp).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
				}
			})
		})
	})
}

// sessionsView lists the chats of the remote workspace.
func (a *app) sessionsView() {
	ui.Column().Style(fillStyle, s.Padding(16, 14, 16, 16), s.Gap(10)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Text("会话").Style(s.FontSize(22), s.FontWeight(s.Bold), s.TextColor(s.Palette.Text))
			ui.Spacer()
			ui.Button("新对话").OnClick(a.startNewChat)
			ui.Button("刷新").OnClick(a.refreshSessions)
		})
		ui.Text(func() string { return a.deviceLine.Get() }).Style(mutedText)
		ui.Dynamic(func() {
			if txt := a.status.Get(); txt != "" {
				ui.Text(txt).Style(mutedText)
			}
		})
		ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
				ui.Dynamic(func() {
					ss := a.sessions.Get()
					if len(ss) == 0 {
						ui.Text("远程工作区里还没有会话。在电脑上选好远程工作区，或回到这里点「刷新」。").Style(mutedText)
						return
					}
					for _, item := range ss {
						item := item
						ui.Column().Style(cardStyle, s.Hover(s.Background(s.Palette.SurfaceHover))).
							OnClick(func() { a.openSession(item) }).Children(func() {
							ui.Text(item.Title).Style(s.FontSize(15), s.FontWeight(s.Medium), s.TextColor(s.Palette.Text))
							meta := strings.TrimSpace(item.Updated + " · " + remoteclient.FormatTurns(item.Turns))
							if meta != "" {
								ui.Text(meta).Style(mutedText)
							}
						})
					}
				})
			})
		})
		ui.Button("移除本设备").OnClick(a.removeSelf).Style(s.Width(s.Fill), s.Height(40), s.Radius(10),
			s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.TextColor(s.Palette.Danger))
	})
}

// chatView shows one chat: messages, pending approval/question cards, the
// desktop preview and the composer.
func (a *app) chatView() {
	ui.Column().Style(fillStyle, s.Padding(12, 10, 12, 12), s.Gap(8)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Button("‹ 会话").OnClick(a.backToSessions)
			ui.Text(func() string { return a.sessionTitle.Get() }).Style(s.FontSize(16), s.FontWeight(s.Semibold),
				s.TextColor(s.Palette.Text), s.Grow(1), s.MaxLines(1))
			ui.Button("看桌面").OnClick(a.lookAtDesktop)
		})
		ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1)).FollowEnd().Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(8), s.Padding(2, 4)).Children(func() {
				ui.Dynamic(func() {
					for _, ln := range a.lines.Get() {
						a.lineView(ln)
					}
				})
			})
		})
		ui.Dynamic(func() {
			if note := a.shotNote.Get(); note != "" {
				ui.Column().Style(cardStyle).Children(func() {
					ui.Text(note).Style(mutedText)
					if png := a.shot.Get(); len(png) > 0 {
						if bmp, err := ui.DecodeBitmap(png); err == nil {
							ui.Image(bmp).Fit(ui.Contain).Style(s.Width(s.Fill), s.Height(190), s.Radius(8))
						}
					}
				})
			}
		})
		a.approvalCard()
		a.askCard()
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
			in := ui.TextInput(a.draft)
			in.Placeholder("发消息…")
			in.Label("消息")
			in.ReturnKey(ui.ReturnSend)
			in.OnSubmit(a.send)
			in.Style(s.Width(s.Fill), s.Grow(1), s.Height(42), s.Padding(8, 12), s.Radius(12),
				s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
				s.FontSize(15), s.TextColor(s.Palette.Text))
			// KeepFocus keeps the composer focused while the button is
			// pressed: the soft keyboard stays up, the layout does not
			// shift, and the first tap sends instead of only closing the
			// keyboard.
			ui.PrimaryButton("发送").Disabled(func() bool { return a.turnBusy.Get() }).OnClick(a.send).
				Style(s.Height(42), s.Padding(12, 16), s.Radius(12)).KeepFocus()
		})
		ui.Dynamic(func() {
			if txt := a.status.Get(); txt != "" {
				ui.Text(txt).Style(mutedText)
			}
		})
	})
}

// lineView draws one chat line: the person's on the right in the accent
// colour, yy's on the left on a card, tool steps and errors muted.
func (a *app) lineView(ln chatLine) {
	switch ln.kind {
	case "user":
		ui.Row().Style(s.Width(s.Fill), s.Justify(s.End)).Children(func() {
			ui.Text(ln.text).Style(s.FontSize(14), s.TextColor(s.Palette.AccentText),
				s.Background(s.Palette.Accent), s.Padding(8, 12), s.Radius(12))
		})
	case "yy":
		ui.Column().Style(s.Width(s.Fill), s.Padding(10, 12), s.Radius(12),
			s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border)).Children(func() {
			ui.Text(ln.text).Style(s.FontSize(14), s.TextColor(s.Palette.Text), s.Width(s.Fill))
		})
	case "tool":
		ui.Text(ln.text).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
	case "error":
		ui.Text(ln.text).Style(s.FontSize(12.5), s.TextColor(s.Palette.Danger))
	default:
		ui.Text(ln.text).Style(bodyText)
	}
}

// approvalCard shows the pending approval: what yy wants to do, the
// impact, and the two answers. There is no remember option on the phone.
func (a *app) approvalCard() {
	ui.Dynamic(func() {
		ap := a.ap.Get()
		if ap == nil {
			return
		}
		ui.Column().Style(cardStyle).Children(func() {
			ui.Text("yy 请求批准 · "+ap.Tool).Style(s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(s.Palette.Text))
			if ap.Summary != "" {
				ui.Text(ap.Summary).Style(bodyText)
			}
			if ap.Impact != "" {
				ui.Text(ap.Impact).Style(mutedText)
			}
			note := "远程审批没有「记住允许」"
			if ap.ExpiresIn > 0 {
				note += " · " + itoa(ap.ExpiresIn) + " 秒后自动拒绝"
			}
			ui.Text(note).Style(mutedText)
			ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(8)).Children(func() {
				ui.Button("拒绝").Disabled(func() bool { return a.apSending.Get() }).
					OnClick(func() { a.answerApproval(false) }).
					Style(s.Height(38), s.Padding(12, 16), s.Radius(10), s.Background(s.Palette.Background),
						s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.TextColor(s.Palette.Danger))
				ui.PrimaryButton("允许一次").Disabled(func() bool { return a.apSending.Get() }).
					OnClick(func() { a.answerApproval(true) }).
					Style(s.Height(38), s.Padding(12, 16), s.Radius(10))
			})
		})
	})
}

// askCard shows the pending ask_user question: its options (tappable, one
// or several) and a field for an answer of the person's own.
func (a *app) askCard() {
	ui.DynamicOn(func() string {
		if q := a.ask.Get(); q != nil {
			return q.ID
		}
		return ""
	}, func(id string) {
		if id == "" {
			return
		}
		q := a.ask.Peek()
		if q == nil {
			return
		}
		picked := func(opt string) bool {
			for _, v := range a.askPicked.Get() {
				if v == opt {
					return true
				}
			}
			return false
		}
		ui.Column().Style(cardStyle).KeepFocus().Children(func() {
			ui.Text("yy 提问").Style(s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(s.Palette.Text))
			ui.Text(q.Question).Style(bodyText)
			if len(q.Options) > 0 {
				if q.Multi {
					ui.Text("可多选，然后点「回答」。").Style(mutedText)
				}
				for _, opt := range q.Options {
					opt := opt
					ui.Button("").Label(opt).OnClick(func() { a.toggleOption(opt) }).
						Style(s.Width(s.Fill), s.Justify(s.Start), s.Height(38), s.Padding(8, 12), s.Radius(9),
							s.Background(func() s.Color {
								if picked(opt) {
									return s.Palette.Accent
								}
								return s.Palette.Background
							}),
							s.TextColor(func() s.Color {
								if picked(opt) {
									return s.Palette.AccentText
								}
								return s.Palette.Text
							}),
							s.BorderWidth(1), s.BorderColor(s.Palette.Border))
				}
			}
			in := ui.TextInput(a.askCustom)
			in.Placeholder("自定义回答…")
			in.Label("回答")
			in.OnSubmit(a.submitAsk)
			in.Style(s.Width(s.Fill), s.Height(38), s.Padding(6, 10), s.Radius(9),
				s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
				s.FontSize(14), s.TextColor(s.Palette.Text))
			ui.Row().Style(s.Width(s.Fill), s.Justify(s.End)).Children(func() {
				ui.PrimaryButton("回答").Disabled(func() bool {
					return a.askSending.Get() || (strings.TrimSpace(a.askCustom.Get()) == "" && len(a.askPicked.Get()) == 0)
				}).OnClick(a.submitAsk).Style(s.Height(38), s.Padding(12, 16), s.Radius(10))
			})
		})
	})
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}
