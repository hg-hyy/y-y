// The ask_user dialog's layout: the header with the step navigation, the
// question, its options as buttons with their description and suggested
// mark, the field for an answer of one's own, and the buttons.
package app

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"yy/internal/ui/kit"
)

// askOptionsMaxHeight is how tall the options list grows before it scrolls
// inside itself: the dialog keeps the question and its buttons in view on a
// small window, and leaves the chat around it readable on a large one.
func askOptionsMaxHeight(winH float32) float32 {
	if winH <= 0 {
		winH = 760
	}
	return max(132, min(winH-430, winH*0.36))
}

// userAskDialog is the question ask_user shows: the question, its options as
// numbered buttons, and a field for an answer of the person's own. Several
// questions are shown one step at a time, with the step number and back and
// next chevrons in the header. The content is left-aligned, as a question
// reads.
func (a *app) userAskDialog() {
	ui.Dialog(a.userAskOpen, func(panel ui.Element) {
		panel.Style(s.Width(460), s.Padding(20), s.Gap(12), s.Background(bgCard), s.Radius(16),
			s.BorderWidth(1), s.BorderColor(fgBorder), s.Align(s.Start))
		// Escape is an explicit skip; a press on the window outside the
		// dialog is not an answer (view.go keeps the dialog open for it).
		panel.OverlayShortcut(0, ui.KeyEscape, func() { a.userAskAnswer("") })
		// The header names yy and folds the question away: collapsed, the
		// dialog is a slim bar with the question beside the chevron, so the
		// chat behind can be read while deciding; the picks and the typed
		// answer stay as they were. Several questions add the step
		// navigation at the right.
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
			if a.logo != nil {
				ui.Image(a.logo).Style(s.Width(16), s.Height(16))
			}
			ui.Text(tr("yy asks", "yy 的提问")).Style(s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(fgMuted))
			ui.Show(func() bool { return a.userAskCollapsed.Get() }, func() {
				ui.Text(func() string { return oneLineText(a.userAskQuestion.Get(), 80) }).
					Style(s.FontSize(12), s.TextColor(fgText), s.MaxLines(1), s.Grow(1), s.MinWidth(0))
			}, func() { ui.Spacer() })
			ui.Show(func() bool { return a.userAskTotal.Get() > 1 }, func() {
				a.userAskNav()
			}, nil)
			ui.ButtonBase().
				Label(func() string {
					if a.userAskCollapsed.Get() {
						return tr("Expand question", "展开提问")
					}
					return tr("Collapse question", "折叠提问")
				}).
				Tooltip(func() string {
					if a.userAskCollapsed.Get() {
						return tr("Expand question", "展开提问")
					}
					return tr("Collapse question", "折叠提问")
				}).
				OnClick(func() { a.userAskCollapsed.Set(!a.userAskCollapsed.Peek()) }).
				Style(s.Width(24), s.Height(24), s.Radius(7), s.Cursor(s.CursorPointer),
					s.Hover(s.Background(bgFieldHover))).
				Children(func() {
					ui.DynamicOn(func() bool { return a.userAskCollapsed.Get() }, func(collapsed bool) {
						if collapsed {
							ui.Icon(kit.ChevronDownIcon).Style(s.FontSize(14), s.TextColor(fgMuted))
							return
						}
						ui.Icon(kit.ChevronUpIcon).Style(s.FontSize(14), s.TextColor(fgMuted))
					})
				})
		})
		ui.Show(func() bool { return !a.userAskCollapsed.Get() }, func() {
			// The body is made anew for each step, so its question and
			// options follow the step on show.
			ui.Dynamic(func() {
				_ = a.userAskIndex.Get()
				ui.Text(a.userAskQuestion.Get()).
					Style(s.FontSize(15), s.FontWeight(s.Semibold), s.TextColor(fgText),
						s.Width(s.Fill), s.TextAlign(s.Start))
				if opts := a.userAskOptions.Get(); len(opts) > 0 {
					multi := a.userAskMulti.Peek()
					ui.ScrollView().Style(s.Width(s.Fill), s.MaxHeight(func() float32 {
						return askOptionsMaxHeight(a.c.Size().Get().Height)
					})).Children(func() {
						ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
							for i, opt := range opts {
								a.userAskOptionRow(i, opt, multi)
							}
						})
					})
				}
				ui.Text(tr("Or type your own answer", "或者输入你自己的回答")).Style(s.FontSize(11.5), s.TextColor(fgMuted),
					s.Width(s.Fill), s.TextAlign(s.Start))
				input := ui.TextInput(a.userAskCustom).Placeholder(tr("Type your own answer", "输入你自己的回答"))
				input.Style(s.Width(s.Fill), s.Height(34), s.Padding(4, 9), s.Radius(9), s.Background(bgField),
					s.BorderWidth(1), s.BorderColor(fgBorder), s.FontSize(13), s.TextColor(fgText))
				input.OnSubmit(a.userAskPrimary)
				input.Focus()
				ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(8), s.PaddingTop(2)).Children(func() {
					ui.Button(tr("Later", "稍后")).
						Tooltip(tr("Fold the question away; what you filled in stays", "折叠提问并保留已填内容")).
						OnClick(func() { a.userAskCollapsed.Set(true) })
					ui.Button(tr("Skip", "跳过")).OnClick(func() { a.userAskAnswer("") })
					ui.PrimaryButton(func() string {
						if a.userAskIndex.Get() < a.userAskTotal.Get()-1 {
							return tr("Next", "下一步")
						}
						return tr("Send answer", "发送回答")
					}).OnClick(a.userAskPrimary).
						Disabled(func() bool {
							if a.userAskIndex.Get() < a.userAskTotal.Get()-1 {
								return false
							}
							return a.userAskAllEmpty()
						})
				})
			})
		}, nil)
	})
}

// userAskOptionRow is one option of the question: a marker (a dot for a
// single-answer question, a box for a multiple-answer one), the label with
// its Recommended badge, and a description cut to two lines whose full text
// — and the longer preview — shows on hover.
func (a *app) userAskOptionRow(i int, opt askOption, multi bool) {
	picked := func() bool {
		for _, v := range a.userAskPicked.Get() {
			if v == i {
				return true
			}
		}
		return false
	}
	btn := ui.Button("").Label(opt.label).OnClick(func() { a.userAskToggle(i) }).
		Style(s.Width(s.Fill), s.Justify(s.Start), s.Padding(8, 12), s.Radius(9),
			s.Background(func() s.Color {
				if picked() {
					return bgFieldHover
				}
				return bgField
			}),
			s.BorderWidth(1),
			s.BorderColor(func() s.Color {
				if picked() {
					return fgAccent
				}
				return fgBorder
			}),
			s.Hover(s.Background(bgFieldHover)))
	if tip := askOptionTooltip(opt); tip != "" {
		btn = btn.Tooltip(tip)
	}
	btn.Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(8), s.Width(s.Fill)).Children(func() {
			// The marker shows whether one or several options can be
			// picked, and whether this one is among the picks.
			ui.Row().Style(s.Width(16), s.Height(16), s.Shrink(0),
				s.Radius(func() float32 {
					if multi {
						return 4
					}
					return 8
				}),
				s.BorderWidth(1.5), s.Align(s.Center), s.Justify(s.Center), s.Background(bgCard),
				s.BorderColor(func() s.Color {
					if picked() {
						return fgAccent
					}
					return fgFaint
				})).Children(func() {
				ui.Show(picked, func() {
					if multi {
						ui.Icon(kit.DoneIcon).Style(s.FontSize(10), s.TextColor(fgAccent))
						return
					}
					ui.Box().Style(s.Width(7), s.Height(7), s.Radius(4), s.Background(fgAccent))
				}, nil)
			})
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(6), s.MinWidth(0)).Children(func() {
					ui.Text(fmt.Sprintf("%d. %s", i+1, opt.label)).
						Style(s.FontSize(13), s.TextColor(fgText), s.TextAlign(s.Start), s.MaxLines(1), s.MinWidth(0))
					if opt.recommended {
						askRecommendedBadge()
					}
				})
				if opt.description != "" {
					ui.Text(opt.description).
						Style(s.FontSize(11.5), s.TextColor(fgMuted), s.TextAlign(s.Start), s.MaxLines(2))
				}
			})
		})
	})
}

// askOptionTooltip is what hovering an option shows: its description, and
// the longer preview the model wrote after it.
func askOptionTooltip(opt askOption) string {
	parts := make([]string, 0, 2)
	if opt.description != "" {
		parts = append(parts, opt.description)
	}
	if opt.preview != "" {
		parts = append(parts, opt.preview)
	}
	return strings.Join(parts, "\n\n")
}

// askRecommendedBadge marks the option the model suggests.
func askRecommendedBadge() {
	ui.Row().Style(s.Padding(1, 6), s.Radius(6), s.Shrink(0), s.Background(bgFieldHover)).Children(func() {
		ui.Text(tr("Recommended", "推荐")).
			Style(s.FontSize(10.5), s.FontWeight(s.Medium), s.TextColor(fgAccent), s.MaxLines(1))
	})
}

// userAskNav is the step navigation in the question dialog's header: the
// step number between a previous and a next chevron.
func (a *app) userAskNav() {
	ui.Row().Style(s.Align(s.Center), s.Gap(2)).Children(func() {
		a.userAskNavButton(kit.ChevronLeftIcon, tr("Previous question", "上一题"),
			func() bool { return a.userAskIndex.Get() <= 0 }, a.userAskPrev)
		ui.Text(func() string {
			return fmt.Sprintf("%d / %d", a.userAskIndex.Get()+1, a.userAskTotal.Get())
		}).Style(s.FontSize(12), s.TextColor(fgMuted), s.MaxLines(1), s.MinWidth(32), s.TextAlign(s.Center))
		a.userAskNavButton(kit.ChevronRightIcon, tr("Next question", "下一题"),
			func() bool { return a.userAskIndex.Get() >= a.userAskTotal.Get()-1 }, a.userAskNext)
	})
}

// userAskNavButton is one chevron of the step navigation.
func (a *app) userAskNavButton(icon *ui.SVG, label string, disabled func() bool, onClick func()) {
	ui.ButtonBase().Label(label).Tooltip(label).OnClick(onClick).Disabled(disabled).
		Style(s.Width(24), s.Height(24), s.Radius(7), s.Align(s.Center), s.Justify(s.Center),
			s.Cursor(s.CursorPointer), s.Hover(s.Background(bgFieldHover))).
		Children(func() {
			ui.Icon(icon).Style(s.FontSize(13), s.TextColor(func() s.Color {
				if disabled() {
					return fgFaint
				}
				return fgMuted
			}))
		})
}
