package main

import (
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"

	"yy/internal/audit"
	"yy/internal/shown"
	"yy/internal/ui/kit"
)

// lineText is the text of a chat line as the reader sees it: a reply's
// trailing follow-up suggestion block is never shown, only the reply itself.
func lineText(ln chatLine) string {
	if ln.kind == "yy" {
		return shown.StripFollowUps(ln.text)
	}
	return ln.text
}

// chatView shows one chat: the title bar, messages, pending approval and
// question cards, the live status and the composer dock whose model pill
// sits immediately left of send.
func (a *app) chatView() {
	ui.Column().Style(fillStyle, s.Background(s.Palette.Background)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Padding(12, 12, 8, 12)).Children(func() {
			ui.ButtonBase().Label("返回会话").OnClick(a.backToSessions).
				Style(s.Width(38), s.Height(38), s.Shrink(0), s.Radius(11), s.Align(s.Center), s.Justify(s.Center),
					s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
					s.Cursor(s.CursorPointer)).Children(func() {
				ui.Icon(kit.ChevronLeftIcon).Style(s.FontSize(16), s.TextColor(s.Palette.TextMuted))
			})
			ui.Text(func() string { return a.sessionTitle.Get() }).Style(s.FontSize(15), s.FontWeight(s.Semibold),
				s.TextColor(s.Palette.Text), s.Grow(1), s.MinWidth(0), s.MaxLines(1))
			ui.ButtonBase().Label("看桌面").OnClick(a.lookAtDesktop).
				Style(s.Height(34), s.Padding(0, 10), s.Shrink(0), s.Radius(10), s.Align(s.Center), s.Justify(s.Center), s.Gap(5),
					s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
					s.Cursor(s.CursorPointer)).Children(func() {
				ui.Icon(kit.FolderIcon).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
				ui.Text("桌面").Style(s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(s.Palette.Text))
			})
		})
		ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1)).FollowEnd().Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(8), s.Padding(2, 14)).Children(func() {
				ui.Dynamic(func() {
					lines := a.lines.Get()
					for i, ln := range lines {
						a.lineView(ln, i == len(lines)-1)
					}
				})
				ui.Dynamic(func() {
					if len(a.lines.Get()) == 0 && !a.turnBusy.Get() {
						ui.Text("发一条消息开始聊天；yy 的实时状态、工具步骤与产物卡片会显示在这里。").Style(mutedText)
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
		ui.Column().Style(s.Width(s.Fill), s.Gap(6), s.Padding(8, 12, 8, 12), s.Radius(18),
			s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border)).Children(func() {
			a.statusBar()
			// Attachments are desktop-only: the remote protocol has no upload
			// channel, so the dock shows a plain note instead of a plus button
			// that could not do anything (B5b option B).
			ui.Text("请在桌面端添加附件").Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
				in := ui.TextInput(a.draft)
				in.Placeholder("给 yy 发消息…")
				in.Label("消息")
				in.ReturnKey(ui.ReturnSend)
				in.OnSubmit(a.send)
				in.Style(s.Grow(1), s.MinWidth(0), s.Height(42), s.Padding(8, 12), s.Radius(12),
					s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
					s.FontSize(15), s.TextColor(s.Palette.Text))
				a.modelPill()
				// One round button: send while idle, stop while this
				// phone's own turn runs and the desktop offers yy_cancel.
				// KeepFocus keeps the composer focused while the button is
				// pressed: the soft keyboard stays up, the layout does not
				// shift, and the first tap sends instead of only closing the
				// keyboard.
				ui.Show(a.canStopTurn, func() {
					ui.ButtonBase().Label("停止").Tooltip("停止").OnClick(a.stopTurn).
						Style(s.Width(42), s.Height(42), s.Shrink(0), s.Radius(21), s.Align(s.Center),
							s.Justify(s.Center), s.Background(s.Palette.Danger),
							s.Cursor(s.CursorPointer)).KeepFocus().Children(func() {
						ui.Icon(kit.StopIcon).Style(s.FontSize(16), s.TextColor(s.Palette.Background))
					})
				}, func() {
					ui.PrimaryButton("发送").Disabled(func() bool { return a.turnBusy.Get() }).OnClick(a.send).
						Style(s.Height(42), s.Padding(12, 16), s.Radius(12)).KeepFocus()
				})
			})
		})
	})
}

// modelPill is the model entry in the composer dock, immediately left of
// send like yy desktop and the web page. Tapping it opens the model sheet.
func (a *app) modelPill() {
	ui.ButtonBase().Label(func() string { return a.modelButtonLabel() }).OnClick(a.openModelPicker).
		Style(s.Height(38), s.Padding(0, 9), s.Radius(10), s.Shrink(0), s.Align(s.Center), s.Justify(s.Center), s.Gap(4),
			s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
			s.Cursor(s.CursorPointer)).Children(func() {
		ui.Icon(kit.AssistantIcon).Style(s.FontSize(12), s.TextColor(s.Palette.Accent))
		ui.Text(func() string { return a.modelButtonLabel() }).Style(s.FontSize(11.5), s.FontWeight(s.Medium),
			s.TextColor(s.Palette.Text), s.MaxLines(1))
		ui.Icon(kit.ChevronDownIcon).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
	})
}

// lineView draws one chat line: the person's on the right in the accent
// colour, yy's on the left on a card, tool steps, artifacts and errors
// muted. Credentials in a line are masked; a message that holds one gets a
// button to show them. The reply still being written ends with a breathing
// bar.
func (a *app) lineView(ln chatLine, last bool) {
	switch ln.kind {
	case "user":
		reveal := ui.NewSignal(false)
		ui.Column().Style(s.Width(s.Fill), s.Align(s.End), s.Gap(2)).PopoverMenu(a.lineMenu(ln)).Children(func() {
			ui.Text(func() string { return audit.MaskSecrets(ln.text, reveal.Get()) }).
				Style(s.FontSize(14), s.TextColor(s.Palette.AccentText),
					s.Background(s.Palette.Accent), s.Padding(8, 12), s.Radius(12))
			a.secretToggle(ln.text, reveal)
		})
	case "yy":
		reveal := ui.NewSignal(false)
		ui.Column().Style(s.Width(s.Fill), s.Padding(10, 12), s.Radius(12),
			s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border)).
			PopoverMenu(a.lineMenu(ln)).Children(func() {
			markdown.View(func() string { return audit.MaskSecrets(lineText(ln), reveal.Get()) }, a.md)
			a.secretToggle(ln.text, reveal)
			if last && a.streaming && strings.TrimSpace(lineText(ln)) != "" {
				ui.Show(func() bool { return a.turnBusy.Get() }, func() {
					opacity := ui.Keyframes([]ui.Keyframe{
						{At: 0, Value: 1},
						{At: time.Second, Value: 0.25, Ease: ui.EaseInOut},
					}, ui.KeyframeOptions{Repeat: ui.RepeatForever, Alternate: true, NonMotion: true})
					ui.Row().Style(s.Width(s.Fill), s.PaddingTop(2)).Children(func() {
						ui.Box().Style(s.Width(2), s.Height(14), s.Radius(1), s.Background(s.Palette.Accent)).
							Style(ui.LiveOpacity(opacity))
					})
				}, nil)
			}
		})
	case "tool":
		ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
			ui.Text(audit.MaskSecrets(ln.text, false)).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
			if r := strings.TrimSpace(ln.result); r != "" {
				ui.Text(audit.MaskSecrets(r, false)).Style(s.FontSize(11.5), s.TextColor(s.Palette.TextMuted))
			}
		})
	case "artifact":
		a.artifactView(ln)
	case "error":
		ui.Text(audit.MaskSecrets(ln.text, false)).Style(s.FontSize(12.5), s.TextColor(s.Palette.Danger))
	default:
		ui.Text(audit.MaskSecrets(ln.text, false)).Style(bodyText)
	}
}

// artifactView is the card for a file a tool wrote or edited: its name,
// what happened to it, its size, and a short preview.
func (a *app) artifactView(ln chatLine) {
	name := ln.name
	if name == "" {
		name = ln.text
	}
	ui.Column().Style(cardStyle).PopoverMenu(func(m *ui.Menu) {
		m.Item("复制路径").OnClick(func() { a.copyLine(ln.path) })
		if strings.TrimSpace(ln.preview) != "" {
			m.Item("复制预览").OnClick(func() { a.copyLine(ln.preview) })
		}
	}).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Text(name).Style(s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(s.Palette.Text), s.Grow(1))
			meta := actionLabel(ln.action)
			if sz := formatSize(ln.size); sz != "" {
				meta = strings.TrimSpace(meta + " · " + sz)
			}
			if meta != "" {
				ui.Text(meta).Style(mutedText)
			}
		})
		if ln.path != "" && ln.path != name {
			ui.Text(ln.path).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
		}
		if p := strings.TrimSpace(ln.preview); p != "" {
			ui.Text(audit.MaskSecrets(clipText(p, 400), false)).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
		}
	})
}

// lineMenu is the long-press menu of a chat message on the phone: copy it,
// or quote it into the composer. A long press on the message opens the same
// menu the desktop shows on a right click, drawn in the window.
func (a *app) lineMenu(ln chatLine) func(m *ui.Menu) {
	return func(m *ui.Menu) {
		text := lineText(ln)
		m.Item("复制").OnClick(func() { a.copyLine(text) })
		m.Item("引用到输入框").OnClick(func() { a.quoteLine(text) })
	}
}

// copyLine puts a message on the clipboard and says so.
func (a *app) copyLine(text string) {
	if a.ctx == nil || strings.TrimSpace(text) == "" {
		return
	}
	a.ctx.WriteClipboard(text)
	a.ctx.Toast("已复制")
}

// quoteLine adds a message to the composer as a Markdown quote, each line
// prefixed, so the next message can answer it directly.
func (a *app) quoteLine(text string) {
	text = strings.TrimSpace(text)
	if text == "" {
		return
	}
	lines := strings.Split(text, "\n")
	for i, l := range lines {
		lines[i] = "> " + l
	}
	a.draft.Set(a.draft.Peek() + strings.Join(lines, "\n") + "\n")
}

// secretToggle is the button that shows and hides the credentials of a
// message; a message without any gets no button.
func (a *app) secretToggle(text string, reveal *ui.Signal[bool]) {
	ui.Show(func() bool { return audit.HasSecret(text) }, func() {
		ui.Button(func() string {
			if reveal.Get() {
				return "隐藏凭据"
			}
			return "显示凭据"
		}).OnClick(func() { reveal.Set(!reveal.Peek()) }).
			Style(s.AlignSelf(s.Start), s.Height(26), s.Padding(4, 8), s.Radius(7),
				s.Background(s.Transparent), s.BorderWidth(0), s.FontSize(12),
				s.TextColor(s.Palette.TextMuted))
	}, nil)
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
// or several) and a field for an answer of the person's own. The card does
// not keep the focus: a tap on the answer field must move the focus to it
// so the soft keyboard can type there.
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
		ui.Column().Style(cardStyle).Children(func() {
			ui.Text("yy 提问").Style(s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(s.Palette.Text))
			ui.Text(q.Question).Style(bodyText)
			if len(q.Options) > 0 {
				if q.Multi {
					ui.Text("可多选，然后点「回答」。").Style(mutedText)
				} else {
					ui.Text("选一个，然后点「回答」；也可以在下面输入自己的回答。").Style(mutedText)
				}
				for _, opt := range q.Options {
					opt := opt
					a.askOptionRow(opt, q.Multi, func() bool { return picked(opt) })
				}
			}
			in := ui.TextInput(a.askCustom)
			in.Placeholder("自定义回答…")
			in.Label("自定义回答")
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

// askOptionRow is one tappable option of the question card: a marker (a
// dot for a single answer, a box with a check for several), the option's
// label as visible text, and the accent fill while it is picked. An empty
// button with only an accessibility label draws as a blank row, so the
// label is drawn here as a child text.
func (a *app) askOptionRow(opt string, multi bool, picked func() bool) {
	ui.Button("").Label(opt).OnClick(func() { a.toggleOption(opt) }).
		Style(s.Width(s.Fill), s.Justify(s.Start), s.Height(40), s.Padding(8, 12), s.Radius(9),
			s.Background(func() s.Color {
				if picked() {
					return s.Palette.Accent
				}
				return s.Palette.Background
			}),
			s.BorderWidth(1), s.BorderColor(s.Palette.Border)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Row().Style(s.Width(16), s.Height(16), s.Shrink(0),
				s.Radius(func() float32 {
					if multi {
						return 4
					}
					return 8
				}),
				s.BorderWidth(1.5), s.Align(s.Center), s.Justify(s.Center),
				s.BorderColor(func() s.Color {
					if picked() {
						return s.Palette.AccentText
					}
					return s.Palette.TextMuted
				})).Children(func() {
				ui.Show(picked, func() {
					if multi {
						ui.Icon(kit.DoneIcon).Style(s.FontSize(10), s.TextColor(s.Palette.AccentText))
						return
					}
					ui.Box().Style(s.Width(7), s.Height(7), s.Radius(4), s.Background(s.Palette.AccentText))
				}, nil)
			})
			ui.Text(opt).Style(s.FontSize(14), s.Grow(1), s.MinWidth(0),
				s.TextColor(func() s.Color {
					if picked() {
						return s.Palette.AccentText
					}
					return s.Palette.Text
				}))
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
