// The approval dialog's layout: what the call will do, why yy asks, how far
// the answer reaches, and the buttons.
package app

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"yy/internal/approval"
	"yy/internal/ui/kit"
)

// The authorization choices of the approval dialog: run this call only, or
// allow calls with the same scope for the rest of the session. The
// persistent "always allow" is not a choice here: it sits in the options
// menu so the primary button never saves a standing rule by habit.
const (
	scopeOnce = iota
	scopeSession
)

// approvalDialog asks the user about a tool call: first what yy wants to do
// and why it asks, then how far the answer reaches, then deny or allow.
func (a *app) approvalDialog() {
	ui.Dialog(a.askOpen, func(panel ui.Element) {
		panel.Style(s.Width(470), s.Padding(22), s.Gap(14), s.Background(bgCard), s.Radius(16),
			s.BorderWidth(1), s.BorderColor(fgBorder))
		// Escape dismisses the call without an answer; a press on the window
		// outside the dialog does not (view.go keeps the dialog open for it).
		panel.OverlayShortcut(0, ui.KeyEscape, a.askDismiss)
		a.yyMark(tr("yy approval", "yy 的审批"))
		ui.Text(tr("Allow this tool call?", "允许这次工具调用？")).
			Style(s.FontSize(16), s.FontWeight(s.Semibold), s.TextColor(fgText))
		// The risk pill names the tier in colour, and the basis line says
		// where the ask came from: a rule hit, the approval mode, or no rule
		// recognizing the call so yy asks first.
		ui.Column().Style(s.Gap(6)).Children(func() {
			ui.Show(func() bool { return a.askRisk.Get() != approval.RiskLow }, func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(5), s.Padding(2, 8), s.Radius(999),
						s.BorderWidth(1),
						s.BorderColor(func() s.Color { return riskColor(a.askRisk.Get()) }),
						s.Background(bgField)).Children(func() {
						ui.Box().Style(s.Width(7), s.Height(7), s.Radius(4),
							s.Background(func() s.Color { return riskColor(a.askRisk.Get()) }))
						ui.Text(func() string { return riskPillLabel(a.askRisk.Get()) }).
							Style(s.FontSize(11.5), s.FontWeight(s.Semibold),
								s.TextColor(func() s.Color { return riskColor(a.askRisk.Get()) }), s.MaxLines(1))
					})
					ui.Text(func() string { return riskPillNote(a.askRisk.Get()) }).
						Style(s.FontSize(11.5), s.TextColor(fgMuted), s.MaxLines(2))
				})
			}, nil)
			ui.Text(func() string { return basisLine(a.askBasis.Get(), a.askWhy.Get()) }).
				Style(s.FontSize(12), s.TextColor(fgMuted), s.MaxLines(3))
		})
		// What the call will do, in the order a person asks it: which
		// operation, on what, and where it lands.
		ui.Column().Style(s.Gap(5)).Children(func() {
			ui.Text(func() string { return a.askHead.Get() }).
				Style(s.FontSize(14), s.FontWeight(s.Medium), s.TextColor(fgText), s.MaxLines(3))
			// A shell call's command is shown whole in a monospace block
			// that scrolls when the script is taller than the dialog has
			// room for, so no part of what will run is cut off.
			ui.Show(func() bool { return a.askCommand.Get() != "" }, func() {
				ui.Column().Style(s.Width(s.Fill), s.Background(bgField), s.BorderWidth(1),
					s.BorderColor(fgBorder), s.Radius(10), s.Padding(7, 9)).Children(func() {
					ui.ScrollView().Style(s.Width(s.Fill), s.MaxHeight(132)).Children(func() {
						ui.Text(func() string { return a.askCommand.Get() }).
							Style(s.Font("monospace"), s.FontSize(11.5), s.TextColor(fgText))
					})
				})
			}, nil)
			ui.Show(func() bool { return a.askCommand.Get() == "" && a.askBody.Get() != "" }, func() {
				ui.Text(func() string { return a.askBody.Get() }).
					Style(s.FontSize(12.5), s.TextColor(fgMuted), s.MaxLines(3))
			}, nil)
			ui.Show(func() bool { return a.askWhere.Get() != "" }, func() {
				ui.Text(func() string { return a.askWhere.Get() }).
					Style(s.FontSize(12), s.TextColor(fgMuted), s.MaxLines(3))
			}, nil)
			// The change itself for an edit or a write: a short redacted
			// diff so the person sees what the call will remove and add
			// before answering, not only the file's name.
			ui.Dynamic(func() {
				lines, more := a.askPreview.Get(), a.askPreviewMore.Get()
				if len(lines) == 0 {
					return
				}
				ui.Column().Style(s.Width(s.Fill), s.Background(bgField), s.BorderWidth(1),
					s.BorderColor(fgBorder), s.Radius(10), s.Padding(7, 9), s.Gap(2)).Children(func() {
					ui.ScrollView().Style(s.MaxHeight(132)).Children(func() {
						ui.Column().Style(s.Width(s.Fill), s.Gap(1)).Children(func() {
							for _, l := range lines {
								ui.Text(l.Op+" "+l.Text).Style(s.Font("monospace"), s.FontSize(11.5),
									s.TextColor(func() s.Color {
										if l.Op == "-" {
											return fgDanger
										}
										return fgText
									}), s.NoWrap(true), s.MaxLines(1))
							}
						})
					})
					if more > 0 {
						ui.Text(fmt.Sprintf(tr("… %d more lines not shown", "…… 另有 %d 行未显示"), more)).
							Style(s.FontSize(11), s.TextColor(fgFaint), s.MaxLines(1))
					}
				})
			})
			ui.Text(func() string { return a.askMeta.Get() }).
				Style(s.FontSize(11.5), s.TextColor(fgFaint), s.MaxLines(1))
		})
		// The composer's approval menu sits behind the dialog's backdrop, so
		// while a call waits the mode can only be changed here: picking one
		// applies at once to the rest of the turn and to the turns after it.
		ui.Column().Style(s.Gap(5)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
				ui.Text(tr("Approval mode", "审批模式")).
					Style(s.FontSize(11.5), s.TextColor(fgFaint))
				for _, p := range approvalModes {
					mode := p
					on := func() bool { return a.modeShown() == mode }
					ui.ButtonBase().Label(modeTitle(mode)).Tooltip(modeHint(mode)).
						OnClick(func() { a.useApproval(mode) }).
						Style(s.Padding(5, 9), s.Radius(8), s.Cursor(s.CursorPointer), s.BorderWidth(1),
							s.BorderColor(func() s.Color {
								if on() {
									return fgAccent
								}
								return fgBorder
							}),
							s.Background(func() s.Color {
								if on() {
									return bgFieldHover
								}
								return s.Transparent
							}),
							s.Hover(s.Background(bgFieldHover))).
						Children(func() {
							ui.Text(modeTitle(mode)).Style(s.FontSize(12), s.TextColor(func() s.Color {
								if on() {
									return fgAccent
								}
								return fgMuted
							}))
						})
				}
			})
			ui.Text(func() string { return modeHint(a.modeShown()) }).
				Style(s.FontSize(11), s.TextColor(fgMuted), s.MaxLines(2))
		})
		// How far the answer reaches. Calls that are never remembered (MCP,
		// skill scripts, browser_eval, installers, ssh_file, dangerous
		// commands) get no choices: the dialog never offers what it cannot
		// keep. The persistent rule lives in the options menu below, so it
		// never becomes the button a hurried answer hits.
		ui.Show(func() bool { return a.askRememberable.Get() }, func() {
			ui.Column().Style(s.Gap(6)).Children(func() {
				ui.Text(tr("Authorization", "授权方式")).
					Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(fgMuted))
				ui.RadioGroup(func() {
					a.askOption(scopeOnce, tr("Only this once", "仅允许本次"),
						tr("Runs this one call only.", "只执行当前这次工具调用。"), nil)
					title, desc := sessionOption(a.askRisk.Get())
					a.askOption(scopeSession, title, desc,
						func() string {
							if key := a.askKey.Get(); key != "" {
								return tr("Remembers: ", "将记住：") + key
							}
							return ""
						})
				}).Label(tr("Authorization", "授权方式"))
			})
		}, nil)
		// Deny with a reason: the person's words go to the model with the
		// refusal, the receipt and the log. Escape closes this box before
		// the dialog (askDismiss).
		ui.Show(func() bool { return a.askReasonOpen.Get() }, func() {
			ui.Column().Style(s.Gap(6)).Children(func() {
				ui.Text(tr("Why deny?", "为什么拒绝？")).
					Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(fgMuted))
				ui.TextArea(a.askReason).Lines(2, 4).
					Placeholder(tr("Tell yy what to do instead", "告诉 yy 接下来该怎么做")).
					Label(tr("Reason for denying", "拒绝理由")).
					Style(s.Width(s.Fill), s.FontSize(12.5), s.TextColor(fgText), s.Background(bgField),
						s.BorderWidth(1), s.BorderColor(fgBorder), s.Radius(10), s.Padding(6, 9),
						s.CaretColor(fgAccent))
				ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Align(s.Center), s.Gap(8)).Children(func() {
					ui.Button(tr("Cancel", "取消")).OnClick(func() {
						a.askReasonOpen.Set(false)
						a.askReason.Set("")
					})
					ui.Button(tr("Submit deny reason", "提交拒绝理由")).OnClick(a.askAnswerDenyWithReason)
				})
			})
		}, nil)
		ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Align(s.Center), s.Gap(8), s.PaddingTop(2)).Children(func() {
			ui.Button(tr("Deny", "拒绝")).OnClick(func() { a.askAnswer(approval.AnswerDeny, "") })
			ui.Show(func() bool { return !a.askReasonOpen.Get() }, func() {
				ui.Button(tr("Deny with reason", "带理由拒绝")).OnClick(func() { a.askReasonOpen.Set(true) })
			}, nil)
			ui.Show(func() bool { return a.askAlwaysable.Get() }, func() {
				ui.ButtonBase().Label(tr("More approval options", "更多审批选项")).
					Tooltip(tr("Always allow calls like this", "始终允许这类调用")).
					PopoverMenuButton(func(m *ui.Menu) { a.askAlwaysMenu(m) },
						ui.PopoverMenuButtonOptions{Placement: ui.Placement{Align: s.End}}).
					Style(s.Padding(6, 10), s.Gap(4), s.Radius(8), s.Cursor(s.CursorPointer),
						s.BorderWidth(1), s.BorderColor(fgBorder), s.Background(s.Transparent),
						s.Hover(s.Background(bgFieldHover))).
					Children(func() {
						ui.Text(tr("More options", "更多选项")).
							Style(s.FontSize(12.5), s.TextColor(fgMuted))
						ui.Icon(kit.ChevronDownIcon).Style(s.FontSize(10), s.TextColor(fgFaint))
					})
			}, nil)
			ui.PrimaryButton(func() string {
				if a.askScope.Get() == scopeSession {
					return tr("Allow and remember", "允许并记住")
				}
				return tr("Allow", "允许")
			}).OnClick(a.askAnswerAllow)
		})
	})
}

// askAlwaysMenu is the options menu of the approval dialog: the persistent
// "always allow" lives here, away from the primary button, so it is picked
// on purpose and never by habit.
func (a *app) askAlwaysMenu(m *ui.Menu) {
	m.Item(tr("Always allow calls like this", "始终允许这类调用")).
		Subtitle(a.alwaysHint()).
		OnClick(a.askAnswerAlways)
}

// riskColor is the pill's colour for a risk tier.
func riskColor(r approval.Risk) s.Color {
	switch r {
	case approval.RiskHigh:
		return fgDanger
	case approval.RiskMedium:
		return fgWarning
	}
	return fgMuted
}

// riskPillLabel is the short name on the risk pill.
func riskPillLabel(r approval.Risk) string {
	switch r {
	case approval.RiskHigh:
		return tr("High risk", "高风险")
	case approval.RiskMedium:
		return tr("Medium risk", "中风险")
	}
	return ""
}

// riskPillNote is the one-line note beside the pill: what the tier means for
// the ask. High always confirms; medium starts with the session remember
// suggested, so matching calls can skip the dialog for this session.
func riskPillNote(r approval.Risk) string {
	switch r {
	case approval.RiskHigh:
		return tr("Confirmed every time. Can change files or run code outside the workspace.",
			"每次都确认。可能改动工作区外的文件或运行外部代码。")
	case approval.RiskMedium:
		return tr("Confirmed first; matching calls can skip this session.",
			"首次确认；相同调用本会话内可免问。")
	}
	return ""
}

// basisLine says where the ask came from, in three states: a rule flagged
// the call (naming the rule's own words), the approval mode asks before this
// kind of call, or no rule recognized the call so yy asks first.
func basisLine(b approval.Basis, why string) string {
	why = strings.TrimSpace(why)
	switch b {
	case approval.BasisRule:
		if why != "" {
			return tr("Flagged by a rule: ", "规则命中：") + why
		}
		return tr("Flagged by a rule.", "规则命中。")
	case approval.BasisMode:
		return tr("Approval mode asks before this kind of call.", "当前审批模式要求先询问这类调用。")
	}
	return tr("No rule recognized this call, so yy asks first.", "没有规则识别这次调用，yy 先询问。")
}

// sessionOption is the title and description of the session authorization
// choice: "don't ask again" for medium-risk calls, "remember" for others.
func sessionOption(r approval.Risk) (title, desc string) {
	if r == approval.RiskMedium {
		return tr("Don't ask again (this session)", "不再提示（本会话）"),
			tr("Matching calls run without asking again for the rest of this session.",
				"本次会话内，相同工具与范围的调用不再弹窗。")
	}
	return tr("Remember for this session", "本会话记住"),
		tr("Auto-allows calls with the same tool and scope for the rest of this session.",
			"本次会话内，自动允许相同工具与范围的调用。")
}

// askOption is one authorization choice: a radio button with its title, what
// the choice covers, a Recommended badge when it is the suggested answer, and
// a hint naming the exact rule or key it would keep.
func (a *app) askOption(value int, title, desc string, hint func() string) {
	on := func() bool { return a.askScope.Get() == value }
	ui.RadioBase(a.askScope, value).Label(title).
		Style(s.Width(s.Fill), s.Padding(9, 10), s.Radius(10), s.Gap(9), s.Align(s.Center),
			s.Cursor(s.CursorPointer), s.BorderWidth(1),
			s.BorderColor(func() s.Color {
				if on() {
					return fgAccent
				}
				return fgBorder
			}),
			s.Background(func() s.Color {
				if on() {
					return bgFieldHover
				}
				return s.Transparent
			}),
			s.Hover(s.Background(bgFieldHover))).
		Children(func() {
			ui.Row().Style(s.Width(16), s.Height(16), s.Radius(8), s.BorderWidth(1.5),
				s.Align(s.Center), s.Justify(s.Center), s.Background(bgCard),
				s.BorderColor(func() s.Color {
					if on() {
						return fgAccent
					}
					return fgFaint
				})).Children(func() {
				ui.Show(on, func() {
					ui.Box().Style(s.Width(8), s.Height(8), s.Radius(4), s.Background(fgAccent))
				}, nil)
			})
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
					ui.Text(title).Style(s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(fgText))
					ui.Show(func() bool { return a.askSuggested.Get() == value }, func() {
						ui.Row().Style(s.Padding(1, 6), s.Radius(6), s.Background(bgFieldHover)).
							Children(func() {
								ui.Text(tr("Recommended", "推荐")).
									Style(s.FontSize(10.5), s.FontWeight(s.Medium), s.TextColor(fgAccent))
							})
					}, nil)
				})
				ui.Text(desc).Style(s.FontSize(11.5), s.TextColor(fgMuted), s.MaxLines(2))
				if hint != nil {
					ui.Show(func() bool { return hint() != "" }, func() {
						ui.Text(func() string { return hint() }).
							Style(s.FontSize(11), s.TextColor(fgFaint), s.MaxLines(2))
					}, nil)
				}
			})
		})
}

// alwaysHint names the rule a persistent allow adds: a path rule for a file
// call, or the call-level key kept for later sessions.
func (a *app) alwaysHint() string {
	if a.askRulePath != "" {
		return fmt.Sprintf(tr("Adds a path rule for %s %s in Settings > Security.",
			"将添加路径规则：%s %s（可在 设置 > 安全 中管理）。"), opName(a.askRuleOp), a.askRulePath)
	}
	if key := a.askKey.Get(); key != "" {
		return tr("Keeps this exact call allowed in later sessions: ", "让这个调用在之后的会话中也免询问：") + key
	}
	return ""
}

// opName names a path rule's operation in words the person reading the dialog
// knows.
func opName(op string) string {
	switch op {
	case "write":
		return tr("writing", "写入")
	case "delete":
		return tr("deleting", "删除")
	}
	return tr("reading", "读取")
}

// describeImpact puts what a call will do into the dialog's two lines: the
// operation and what it touches, then where it lands (or the command, or the
// address it opens). Unknown tools fall back to the call's own sentence.
func (a *app) describeImpact(call approval.Call, im approval.Impact) (head, body, where string) {
	switch im.Kind {
	case approval.ImpactCreate:
		head = tr("Create file: ", "创建文件：") + im.Target
		where = tr("Saves to: ", "保存位置：") + im.Folder
	case approval.ImpactOverwrite:
		head = tr("Overwrite file: ", "覆盖文件：") + im.Target
		where = tr("Replaces the existing file at ", "将替换已有文件：") + im.Path
	case approval.ImpactEdit:
		head = tr("Edit file: ", "修改文件：") + im.Target
		where = tr("File: ", "文件位置：") + im.Path
	case approval.ImpactRead:
		head = tr("Read file: ", "读取文件：") + im.Target
		where = tr("File: ", "文件位置：") + im.Path
	case approval.ImpactOpen:
		head = tr("Open in the side panel: ", "在侧栏打开：") + im.Target
		where = tr("File: ", "文件位置：") + im.Path
	case approval.ImpactCommand:
		head = tr("Run command", "运行命令")
		body = im.Target
		if im.Folder != "" {
			where = tr("Working folder: ", "工作目录：") + im.Folder
		}
	case approval.ImpactFetch:
		head = tr("Open web address: ", "访问网址：") + im.Target
		body = im.Path
	case approval.ImpactSearch:
		head = tr("Search the web: ", "搜索网页：") + im.Target
	default:
		head = call.Detail()
	}
	return head, body, where
}

// yyMark is the header both dialogs carry: the yy logo and its name, so a
// question or an approval reads as coming from yy rather than the window.
func (a *app) yyMark(label string) {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
		if a.logo != nil {
			ui.Image(a.logo).Style(s.Width(16), s.Height(16))
		}
		ui.Text(label).Style(s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(fgMuted))
	})
}
