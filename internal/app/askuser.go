package app

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"yy/internal/approval"
	"yy/internal/tools"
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

// askUser asks the person a question and waits for the answer: the dialog
// shows the question, its options as buttons, and a field for an answer of
// the person's own. It runs on the agent's goroutine.
func (a *app) askUser(ctx context.Context, in tools.AskUserInput) (string, error) {
	q := strings.TrimSpace(in.Question)
	if q == "" {
		return toolText("", errors.New("ask_user needs a question"))
	}
	if a.c == nil {
		return userAskHeadless, nil
	}
	reply := make(chan askReply, 1)
	a.post(func() {
		if a.userAskReply != nil {
			reply <- askReply{busy: true}
			return
		}
		opts := make([]string, 0, len(in.Options))
		for _, o := range in.Options {
			if o = strings.TrimSpace(o); o != "" {
				opts = append(opts, o)
			}
		}
		a.userAskQuestion.Set(q)
		a.userAskOptions.Set(opts)
		a.userAskCustom.Set("")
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
			return userAskBusy, nil
		}
		out := userAskDismissed
		if r.text != "" {
			out = userAskAnswered + r.text
		}
		a.noteAskChoice(ctx, askChoiceNote(out))
		return out, nil
	case <-ctx.Done():
		// The run was stopped: close the dialog and tell the model nobody
		// answered.
		closeDialog()
		return userAskStopped, nil
	case <-time.After(userAskTimeout):
		closeDialog()
		return userAskExpired, nil
	}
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
	a.userAskOpen.Set(false)
	if r != nil {
		r <- askReply{text: text}
	}
}

// userAskSubmit sends what the person typed in the answer field.
func (a *app) userAskSubmit() {
	text := strings.TrimSpace(a.userAskCustom.Peek())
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
		ui.Text(tr("The agent asks", "Agent 的提问")).Style(s.FontSize(11.5), s.FontWeight(s.Medium), s.TextColor(fgMuted),
			s.Width(s.Fill), s.TextAlign(s.Start))
		ui.Text(func() string { return a.userAskQuestion.Get() }).
			Style(s.FontSize(15), s.FontWeight(s.Semibold), s.TextColor(fgText),
				s.Width(s.Fill), s.TextAlign(s.Start))
		if opts := a.userAskOptions.Peek(); len(opts) > 0 {
			ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
				for i, opt := range opts {
					i, opt := i, opt
					ui.Button("").Label(opt).OnClick(func() { a.userAskAnswer(opt) }).
						Style(s.Width(s.Fill), s.Justify(s.Start), s.Padding(8, 12), s.Radius(9),
							s.Background(bgField), s.BorderWidth(1), s.BorderColor(fgBorder),
							s.Hover(s.Background(bgFieldHover))).
						Children(func() {
							ui.Text(fmt.Sprintf("%d. %s", i+1, opt)).
								Style(s.FontSize(13), s.TextColor(fgText), s.TextAlign(s.Start))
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
				Disabled(func() bool { return strings.TrimSpace(a.userAskCustom.Get()) == "" })
		})
	})
}
