// The approval dialog's layout: what the call will do, the authorization
// choices, and the two buttons.
package app

import (
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"yy/internal/approval"
)

// The authorization choices of the approval dialog: run this call only, allow
// calls with the same scope for the rest of the session, or keep a rule that
// covers matching calls in later sessions.
const (
	scopeOnce = iota
	scopeSession
	scopeAlways
)

// approvalDialog asks the user about a tool call: first what yy wants to do,
// then how far the answer reaches, then deny or allow.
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
		// What the call will do, in the order a person asks it: which
		// operation, on what, and where it lands.
		ui.Column().Style(s.Gap(5)).Children(func() {
			ui.Text(func() string { return a.askHead.Get() }).
				Style(s.FontSize(14), s.FontWeight(s.Medium), s.TextColor(fgText), s.MaxLines(3))
			ui.Show(func() bool { return a.askBody.Get() != "" }, func() {
				ui.Text(func() string { return a.askBody.Get() }).
					Style(s.FontSize(12.5), s.TextColor(fgMuted), s.MaxLines(3))
			}, nil)
			ui.Show(func() bool { return a.askWhere.Get() != "" }, func() {
				ui.Text(func() string { return a.askWhere.Get() }).
					Style(s.FontSize(12), s.TextColor(fgMuted), s.MaxLines(3))
			}, nil)
			ui.Show(func() bool { return a.askWhy.Get() != "" }, func() {
				ui.Text(func() string { return a.askWhy.Get() }).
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
		// How the call's risk tier changes the ask: high always confirms,
		// medium comes with "don't ask again" checked for the session.
		ui.Show(func() bool { return riskNotice(a.askRisk.Get()) != "" }, func() {
			ui.Text(func() string { return riskNotice(a.askRisk.Get()) }).
				Style(s.FontSize(11.5), s.MaxLines(2), s.TextColor(func() s.Color {
					if a.askRisk.Get() == approval.RiskHigh {
						return fgDanger
					}
					return fgMuted
				}))
		}, nil)
		// How far the answer reaches. Calls that are never remembered or
		// always allowed (MCP, skill scripts, browser_eval, installers,
		// ssh_file, dangerous commands) get no choices: the dialog never
		// offers what it cannot keep.
		ui.Show(func() bool { return a.askRememberable.Get() || a.askAlwaysable.Get() }, func() {
			ui.Column().Style(s.Gap(6)).Children(func() {
				ui.Text(tr("Authorization", "授权方式")).
					Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(fgMuted))
				ui.RadioGroup(func() {
					a.askOption(scopeOnce, tr("Only this once", "仅允许本次"),
						tr("Runs this one call only.", "只执行当前这次工具调用。"), nil)
					ui.Show(func() bool { return a.askRememberable.Get() }, func() {
						title, desc := sessionOption(a.askRisk.Get())
						a.askOption(scopeSession, title, desc,
							func() string {
								if key := a.askKey.Get(); key != "" {
									return tr("Remembers: ", "将记住：") + key
								}
								return ""
							})
					}, nil)
					ui.Show(func() bool { return a.askAlwaysable.Get() }, func() {
						a.askOption(scopeAlways, tr("Always allow calls like this", "始终允许这类调用"),
							tr("Matching calls skip approval in later sessions.",
								"以后符合相同规则的调用无需审批。"),
							a.alwaysHint)
					}, nil)
				}).Label(tr("Authorization", "授权方式"))
			})
		}, nil)
		ui.Row().Style(s.Justify(s.End), s.Align(s.Center), s.Gap(8), s.PaddingTop(2)).Children(func() {
			ui.Button(tr("Deny", "拒绝")).OnClick(func() { a.askAnswer(approval.AnswerDeny) })
			ui.PrimaryButton(func() string {
				switch a.askScope.Get() {
				case scopeSession:
					return tr("Allow and remember", "允许并记住")
				case scopeAlways:
					return tr("Always allow", "始终允许")
				}
				return tr("Allow", "允许")
			}).OnClick(a.askAnswerAllow)
		})
	})
}

// riskNotice says how the dialog asks for a call's risk tier: high always
// confirms, medium has "don't ask again" checked by default, and low needs no
// dialog. The wording follows the copy rules: what happens, then what the
// person can do, with no "please" or "you can".
func riskNotice(r approval.Risk) string {
	switch r {
	case approval.RiskHigh:
		return tr("High risk: confirmed every time. This call can change files or run code outside the workspace.",
			"高风险：每次都确认。此调用可能改动工作区外的文件或运行外部代码。")
	case approval.RiskMedium:
		return tr("Medium risk: \"Don't ask again\" is checked. Matching calls run without asking for the rest of this session.",
			"中风险：已默认勾选「不再提示」，本次会话内相同调用直接允许。")
	}
	return ""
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
// the choice covers, and a hint naming the exact rule or key it would keep.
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
				ui.Text(title).Style(s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(fgText))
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
