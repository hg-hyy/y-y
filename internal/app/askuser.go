package app

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"yy/internal/approval"
	"yy/internal/remote"
	"yy/internal/tools"
	"yy/internal/ui/kit"
)

// userAskTimeout is how long ask_user waits for an answer before it gives
// up, as the approval dialog does.
var userAskTimeout = 10 * time.Minute

// What the model gets back from an ask_user call that the person did not
// answer with words. The wordings are distinct on purpose: a skipped
// question, a stopped run and a timeout are different events.
const (
	userAskAnswered  = "The user answered: "
	userAskDismissed = "The user skipped the question without answering. Continue with your best judgment, or ask again later."
	userAskStopped   = "The user did not answer: the run was stopped."
	userAskExpired   = "The user did not answer in time."
	userAskBusy      = "The user is already answering another question. Wait for that answer before asking again."
	userAskHeadless  = "No one is available to answer: this is a headless run. Decide with the information you have, or say what you still need."
)

// askReply is what the question dialog sends back: the person's answer, or
// busy when another question is still open.
type askReply struct {
	text string
	busy bool
}

// askResult is how the desktop question dialog ended: an answer or skip
// (text), another question already on the desktop (busy), the run stopping
// (stopped), the dialog timing out (expired), or no window at all (headless).
type askResult struct {
	text              string
	busy, stopped     bool
	expired, headless bool
}

// askUser asks the person a question and waits for the answer: the dialog
// shows the question, its options as buttons, and a field for an answer of
// the person's own. It runs on the agent's goroutine. A remote turn offers
// the question on both the desktop and the phone, whichever answers first.
func (a *app) askUser(ctx context.Context, in tools.AskUserInput) (string, error) {
	q := strings.TrimSpace(in.Question)
	if q == "" {
		return toolText("", errors.New("ask_user needs a question"))
	}
	opts := cleanAskOptions(in.Options)
	if io := remote.TurnIOFrom(ctx); io != nil {
		return a.askUserRemote(ctx, io, q, opts)
	}
	return a.askUserLocal(ctx, q, opts), nil
}

// askUserText turns an answer (or an empty skip) into the tool result the
// model reads and notes the choice under the ask_user step.
func (a *app) askUserText(ctx context.Context, answer string) string {
	out := userAskDismissed
	if answer = strings.TrimSpace(answer); answer != "" {
		out = userAskAnswered + answer
	}
	a.noteAskChoice(ctx, askChoiceNote(out))
	return out
}

// askUserLocal runs one ask_user on the desktop dialog alone.
func (a *app) askUserLocal(ctx context.Context, q string, opts []string) string {
	r := a.askUserDialogAsk(ctx, q, opts)
	switch {
	case r.busy:
		return userAskBusy
	case r.headless:
		return userAskHeadless
	case r.stopped:
		return userAskStopped
	case r.expired:
		return userAskExpired
	}
	return a.askUserText(ctx, r.text)
}

// askUserDialogAsk opens the desktop question dialog and waits for an
// answer, a skip, the run stopping or the dialog timing out.
func (a *app) askUserDialogAsk(ctx context.Context, q string, opts []string) askResult {
	if a.c == nil {
		return askResult{headless: true}
	}
	reply := make(chan askReply, 1)
	a.post(func() {
		if a.userAskReply != nil {
			reply <- askReply{busy: true}
			return
		}
		a.userAskQuestion.Set(q)
		a.userAskOptions.Set(opts)
		a.userAskCustom.Set("")
		a.userAskPicked.Set(nil)
		a.userAskCollapsed.Set(false)
		a.userAskReply = reply
		a.userAskOpen.Set(true)
		// The dialog is in the window; a notification tells the person when
		// the window is out of sight.
		a.notifyQuestion(q)
	})
	closeDialog := func() {
		a.post(func() {
			if a.userAskReply == reply {
				a.userAskReply = nil
				a.userAskOpen.Set(false)
			}
		})
	}
	select {
	case r := <-reply:
		if r.busy {
			return askResult{busy: true}
		}
		return askResult{text: r.text}
	case <-ctx.Done():
		// The run was stopped: close the dialog and tell the model nobody
		// answered.
		closeDialog()
		return askResult{stopped: true}
	case <-time.After(userAskTimeout):
		closeDialog()
		return askResult{expired: true}
	}
}

// askUserRemote asks a remote turn's question. On the desktop (a window is
// open) the question dialog and the phone card appear together: the first
// answer wins, the other closes, and a desktop that is busy with another
// question leaves the phone as the only answerer. Without a window the phone
// is asked directly. Timeout or a stopped run reaches the model the same way
// a local question does.
func (a *app) askUserRemote(ctx context.Context, io remote.TurnIO, q string, opts []string) (string, error) {
	req := remote.QuestionRequest{Question: q, Options: opts, Multi: len(opts) > 1}
	if a.c == nil {
		answer, answered := io.AskQuestion(ctx, req)
		switch {
		case !answered:
			if ctx.Err() != nil {
				return userAskStopped, nil
			}
			return userAskExpired, nil
		}
		return a.askUserText(ctx, answer), nil
	}
	dctx, cancel := context.WithCancel(ctx)
	defer cancel()
	desk := make(chan askResult, 1)
	go func() { desk <- a.askUserDialogAsk(dctx, q, opts) }()
	type phoneAnswer struct {
		answer   string
		answered bool
	}
	phone := make(chan phoneAnswer, 1)
	go func() {
		ans, ok := io.AskQuestion(ctx, req)
		phone <- phoneAnswer{ans, ok}
	}()
	for {
		select {
		case r := <-desk:
			if r.busy || r.headless {
				// The desktop cannot take this question; the phone can.
				desk = nil
				continue
			}
			cancel()
			if r.stopped || r.expired {
				io.CloseQuestion("", "desktop")
				if r.expired {
					return userAskExpired, nil
				}
				return userAskStopped, nil
			}
			io.CloseQuestion(r.text, "desktop")
			return a.askUserText(ctx, r.text), nil
		case p := <-phone:
			cancel()
			if desk != nil {
				<-desk
			}
			if !p.answered {
				if ctx.Err() != nil {
					return userAskStopped, nil
				}
				return userAskExpired, nil
			}
			return a.askUserText(ctx, p.answer), nil
		case <-ctx.Done():
			cancel()
			return userAskStopped, nil
		}
	}
}

// askNumberPrefix matches numbering a model already put at the start of an
// option ("1. ", "(2) ", "3、"), which the dialog adds itself.
var askNumberPrefix = regexp.MustCompile(`^(?:\(\d+\)|\d+\s*[\.、\):：])\s*`)

// cleanAskOptions tidies the options a model offered: no numbering of its
// own, no label repeated at the start ("篮球 篮球", "中餐 中餐，我更喜欢中餐"),
// and no duplicates. What is left reads as one choice.
func cleanAskOptions(in []string) []string {
	out := make([]string, 0, len(in))
	seen := map[string]bool{}
	for _, o := range in {
		o = cleanAskOption(o)
		if o == "" || seen[o] {
			continue
		}
		seen[o] = true
		out = append(out, o)
	}
	return out
}

// cleanAskOption tidies one option: it drops numbering the model wrote and a
// first word repeated right after it, keeping the fuller phrase once.
func cleanAskOption(s string) string {
	s = strings.TrimSpace(askNumberPrefix.ReplaceAllString(strings.TrimSpace(s), ""))
	fields := strings.Fields(s)
	if len(fields) < 2 {
		return s
	}
	first := fields[0]
	rest := strings.TrimSpace(strings.TrimPrefix(s, first))
	if !strings.HasPrefix(rest, first) {
		return s
	}
	rest = strings.TrimSpace(strings.TrimPrefix(rest, first))
	if rest == "" {
		return first
	}
	// "中餐 中餐，我更喜欢中餐" → "中餐，我更喜欢中餐": keep the word when what
	// follows starts with punctuation that belonged to it.
	if r, _ := utf8.DecodeRuneInString(rest); strings.ContainsRune("，,、。.;；:：-—", r) {
		return first + rest
	}
	return rest
}

// askChoiceNote is the line the chat shows under the ask_user step for a
// tool result: what the person chose, or that they skipped the question.
func askChoiceNote(result string) string {
	switch {
	case strings.HasPrefix(result, userAskAnswered):
		return tr("You chose: ", "你选择了：") + strings.TrimPrefix(result, userAskAnswered)
	case result == userAskDismissed:
		return tr("Skipped", "已跳过")
	}
	return ""
}

// noteAskChoice adds a line under the ask_user step saying what the person
// chose, so the chat shows the answer beside the question.
func (a *app) noteAskChoice(ctx context.Context, note string) {
	if note == "" {
		return
	}
	callID := approval.CallIDFromContext(ctx)
	rc := runFrom(ctx)
	if callID == "" || rc == nil || rc.onNote == nil {
		return
	}
	rc.onNote(callID, note)
}

// userAskAnswer closes the dialog with an answer; an empty answer is the
// skip button or a dismissal.
func (a *app) userAskAnswer(text string) {
	r := a.userAskReply
	a.userAskReply = nil
	a.userAskPicked.Set(nil)
	a.userAskOpen.Set(false)
	if r != nil {
		r <- askReply{text: text}
	}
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

// userAskSubmit sends the options picked and what the person typed in the
// answer field, in the options' order with the typed words last.
func (a *app) userAskSubmit() {
	text := strings.TrimSpace(a.userAskCustom.Peek())
	opts := a.userAskOptions.Peek()
	sep := tr(", ", "、")
	var picked []string
	for _, i := range a.userAskPicked.Peek() {
		if i >= 0 && i < len(opts) {
			picked = append(picked, opts[i])
		}
	}
	if len(picked) > 0 {
		answer := strings.Join(picked, sep)
		if text != "" {
			answer += sep + text
		}
		text = answer
	}
	if text == "" {
		return
	}
	a.userAskAnswer(text)
}

// userAskDialog is the question ask_user shows: the question, its options as
// numbered buttons, and a field for an answer of the person's own. The
// content is left-aligned, as a question reads.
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
		// answer stay as they were.
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
			if a.logo != nil {
				ui.Image(a.logo).Style(s.Width(16), s.Height(16))
			}
			ui.Text(tr("yy asks", "yy 的提问")).Style(s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(fgMuted))
			ui.Show(func() bool { return a.userAskCollapsed.Get() }, func() {
				ui.Text(func() string { return oneLineText(a.userAskQuestion.Get(), 80) }).
					Style(s.FontSize(12), s.TextColor(fgText), s.MaxLines(1), s.Grow(1), s.MinWidth(0))
			}, func() { ui.Spacer() })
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
			ui.Text(func() string { return a.userAskQuestion.Get() }).
				Style(s.FontSize(15), s.FontWeight(s.Semibold), s.TextColor(fgText),
					s.Width(s.Fill), s.TextAlign(s.Start))
			if opts := a.userAskOptions.Peek(); len(opts) > 0 {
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
											ui.Icon(kit.CheckIcon).Style(s.FontSize(10), s.TextColor(fgAccent))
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
			input.OnSubmit(a.userAskSubmit)
			input.Focus()
			ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(8), s.PaddingTop(2)).Children(func() {
				ui.Button(tr("Skip", "跳过")).OnClick(func() { a.userAskAnswer("") })
				ui.PrimaryButton(tr("Send answer", "发送回答")).OnClick(a.userAskSubmit).
					Disabled(func() bool {
						return strings.TrimSpace(a.userAskCustom.Get()) == "" && len(a.userAskPicked.Get()) == 0
					})
			})
		}, nil)
	})
}
