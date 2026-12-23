// The ask_user dialog: the answers being given to each step, the step
// navigation for several questions, and the dialog itself.
package app

import (
	"fmt"
	"sort"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"yy/internal/ui/kit"
)

// userAskAnswer closes the dialog with an answer; an empty answer is the
// skip button or a dismissal.
func (a *app) userAskAnswer(text string) {
	r := a.userAskReply
	a.userAskReply = nil
	a.userAskState.steps = nil
	a.userAskState.drafts = nil
	a.userAskPicked.Set(nil)
	a.userAskOpen.Set(false)
	if r != nil {
		r <- askReply{text: text}
	}
}

// userAskLoad shows step i: its question and options, and the answer given
// to it so far.
func (a *app) userAskLoad(i int) {
	if i < 0 || i >= len(a.userAskState.steps) {
		return
	}
	st := a.userAskState.steps[i]
	d := a.userAskState.drafts[i]
	a.userAskQuestion.Set(st.question)
	a.userAskOptions.Set(st.options)
	a.userAskCustom.Set(d.custom)
	a.userAskPicked.Set(append([]int(nil), d.picked...))
}

// userAskSave keeps the answer of the step on show before moving on.
func (a *app) userAskSave() {
	i := a.userAskIndex.Peek()
	if i < 0 || i >= len(a.userAskState.drafts) {
		return
	}
	a.userAskState.drafts[i] = askDraft{
		picked: append([]int(nil), a.userAskPicked.Peek()...),
		custom: a.userAskCustom.Peek(),
	}
}

// userAskGo shows step i of the question dialog, keeping the answers given
// so far.
func (a *app) userAskGo(i int) {
	if i < 0 || i >= len(a.userAskState.steps) || i == a.userAskIndex.Peek() {
		return
	}
	a.userAskSave()
	a.userAskIndex.Set(i)
	a.userAskLoad(i)
}

// userAskPrev and userAskNext move between the questions of the dialog.
func (a *app) userAskPrev() { a.userAskGo(a.userAskIndex.Peek() - 1) }
func (a *app) userAskNext() { a.userAskGo(a.userAskIndex.Peek() + 1) }

// userAskPrimary is the dialog's main button: it moves to the next
// question while there is one, and sends the answers on the last.
func (a *app) userAskPrimary() {
	if a.userAskIndex.Peek() < a.userAskTotal.Peek()-1 {
		a.userAskGo(a.userAskIndex.Peek() + 1)
		return
	}
	a.userAskSubmit()
}

// userAskStepText is the answer of one step: the options picked and the
// typed words last, or empty when the step was left unanswered.
func userAskStepText(opts []string, picked []int, custom string) string {
	text := strings.TrimSpace(custom)
	sep := tr(", ", "、")
	var parts []string
	for _, i := range picked {
		if i >= 0 && i < len(opts) {
			parts = append(parts, opts[i])
		}
	}
	if len(parts) > 0 {
		answer := strings.Join(parts, sep)
		if text != "" {
			answer += sep + text
		}
		text = answer
	}
	return text
}

// userAskCombined joins the answers of every step for the model: one step
// sends its answer alone, several send "1) question => answer" for each
// step, with an unanswered step marked as skipped.
func userAskCombined(steps []askStep, answers []string) string {
	if len(steps) == 1 {
		return answers[0]
	}
	parts := make([]string, 0, len(steps))
	for i, st := range steps {
		ans := strings.TrimSpace(answers[i])
		if ans == "" {
			ans = "(skipped)"
		}
		parts = append(parts, fmt.Sprintf("%d) %s => %s", i+1, st.question, ans))
	}
	return strings.Join(parts, "; ")
}

// userAskAllEmpty reports whether no step has an answer: the step on show
// is read from its signals, the others from the saved drafts.
func (a *app) userAskAllEmpty() bool {
	i := a.userAskIndex.Get()
	for j, st := range a.userAskState.steps {
		var d askDraft
		if j == i {
			d = askDraft{picked: a.userAskPicked.Get(), custom: a.userAskCustom.Get()}
		} else if j < len(a.userAskState.drafts) {
			d = a.userAskState.drafts[j]
		}
		if userAskStepText(st.options, d.picked, d.custom) != "" {
			return false
		}
	}
	return true
}

// userAskToggle picks or unpicks one of the options, so the person can
// choose several; the picks keep the options' own order.
func (a *app) userAskToggle(i int) {
	a.userAskPicked.Update(func(p []int) []int {
		out := make([]int, 0, len(p)+1)
		found := false
		for _, v := range p {
			if v == i {
				found = true
				continue
			}
			out = append(out, v)
		}
		if !found {
			out = append(out, i)
		}
		sort.Ints(out)
		return out
	})
}

// userAskSubmit sends the answers: the step on show is saved first, and
// nothing is sent while every step is unanswered.
func (a *app) userAskSubmit() {
	a.userAskSave()
	if len(a.userAskState.steps) == 0 {
		return
	}
	answers := make([]string, len(a.userAskState.steps))
	any := false
	for i, st := range a.userAskState.steps {
		d := a.userAskState.drafts[i]
		answers[i] = userAskStepText(st.options, d.picked, d.custom)
		if answers[i] != "" {
			any = true
		}
	}
	if !any {
		return
	}
	a.userAskAnswer(userAskCombined(a.userAskState.steps, answers))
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
					ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
						for i, opt := range opts {
							i, opt := i, opt
							picked := func() bool {
								for _, v := range a.userAskPicked.Get() {
									if v == i {
										return true
									}
								}
								return false
							}
							ui.Button("").Label(opt).OnClick(func() { a.userAskToggle(i) }).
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
									s.Hover(s.Background(bgFieldHover))).
								Children(func() {
									ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
										// The box shows the option is one of several that
										// can be picked together.
										ui.Row().Style(s.Width(16), s.Height(16), s.Radius(4), s.BorderWidth(1.5),
											s.Align(s.Center), s.Justify(s.Center), s.Background(bgCard),
											s.BorderColor(func() s.Color {
												if picked() {
													return fgAccent
												}
												return fgFaint
											})).Children(func() {
											ui.Show(picked, func() {
												ui.Icon(kit.DoneIcon).Style(s.FontSize(10), s.TextColor(fgAccent))
											}, nil)
										})
										ui.Text(fmt.Sprintf("%d. %s", i+1, opt)).
											Style(s.FontSize(13), s.TextColor(fgText), s.TextAlign(s.Start))
									})
								})
						}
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
