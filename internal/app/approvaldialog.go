package app

import (
	"context"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"yy/internal/approval"
)

// approvalDialog asks the user about a tool call.
func (a *app) approvalDialog() {
	ui.Dialog(a.askOpen, func(panel ui.Element) {
		panel.Style(s.Width(430), s.Padding(20), s.Gap(12), s.Background(bgCard), s.Radius(16),
			s.BorderWidth(1), s.BorderColor(fgBorder))
		ui.Text(tr("Allow this tool call?", "允许这次工具调用？")).Style(s.FontSize(15), s.FontWeight(s.Semibold), s.TextColor(fgText))
		ui.Text(func() string { return a.askName.Get() }).
			Style(s.FontSize(12.5), s.Font("monospace"), s.TextColor(fgAccent))
		ui.Text(func() string { return a.askDetail.Get() }).
			Style(s.FontSize(12), s.TextColor(fgMuted), s.MaxLines(4))
		ui.Text(func() string { return tr("Mode: ", "模式：") + modeTitleName(a.askMode.Get()) }).
			Style(s.FontSize(11.5), s.TextColor(fgMuted))
		ui.Show(func() bool { return a.askWhy.Get() != "" }, func() {
			ui.Text(func() string { return a.askWhy.Get() }).
				Style(s.FontSize(11.5), s.TextColor(fgMuted), s.MaxLines(3))
		})
		// Calls that are never remembered for the session (MCP, skill
		// scripts, browser_eval, run_script, the installers and ssh_file) do
		// not offer the box at all, so the dialog never promises what it
		// cannot do.
		ui.Show(func() bool { return a.askRememberable.Get() }, func() {
			ui.Checkbox(a.askRemember, tr("Remember this call for this session", "本会话记住这类调用"))
		})
		ui.Text(tr("yy waits for your answer before it runs the tool.", "yy 会等你回答后再运行该工具。")).
			Style(s.FontSize(11.5), s.TextColor(fgFaint))
		ui.Row().Style(s.Justify(s.End), s.Gap(8), s.PaddingTop(2)).Children(func() {
			ui.Button(tr("Deny", "拒绝")).OnClick(func() { a.askAnswer(approval.AnswerDeny) })
			ui.PrimaryButton(tr("Allow", "允许")).OnClick(func() { a.askAnswer(approval.AnswerAllow) })
		})
	})
}

// askApproval shows the approval dialog for a call and waits for the answer.
// It is called from the agent's goroutine.
func (a *app) askApproval(ctx context.Context, call approval.Call) approval.Answer {
	if a.c == nil {
		return approval.AnswerDeny
	}
	reply := make(chan approval.Answer, 1)
	a.post(func() {
		if a.askReply != nil {
			// One at a time: a second call is denied rather than queued.
			reply <- approval.AnswerDeny
			return
		}
		a.askName.Set(call.Label())
		a.askDetail.Set(call.Detail())
		a.askMode.Set(a.mode().Title())
		a.askWhy.Set(call.Reason)
		a.askRemember.Set(false)
		a.askRememberable.Set(approval.RememberKey(call.Name, call.Arguments) != "")
		a.askTool = call.Name
		a.askArgs = call.Arguments
		a.markDialogCall(call.CallID)
		a.askReply = reply
		a.askOpen.Set(true)
		// The dialog is in the window; a notification tells the person when
		// the window is out of sight.
		a.notifyApproval(call)
	})
	closeDialog := func() {
		a.post(func() {
			if a.askReply == reply {
				a.askReply = nil
				a.askOpen.Set(false)
			}
		})
	}
	select {
	case answer := <-reply:
		return answer
	case <-ctx.Done():
		// The run was stopped: close the dialog and refuse the call.
		closeDialog()
		a.recordUnanswered(call, approvalDecisionCancelled)
		return approval.AnswerCancel
	case <-time.After(approvalTimeout):
		closeDialog()
		a.recordUnanswered(call, approvalDecisionExpired)
		return approval.AnswerExpire
	}
}

// recordUnanswered writes the record of a call the dialog never answered,
// in the window, once the dialog has closed.
func (a *app) recordUnanswered(call approval.Call, decision string) {
	a.post(func() {
		a.clearDialogCall()
		a.recordApproval(approvalRecord{
			Time:     time.Now(),
			Tool:     call.Name,
			Label:    call.Label(),
			Mode:     a.mode().Title(),
			Decision: decision,
		})
	})
}

// askAnswer closes the dialog with the user's answer. Allowing with the
// remember box checked stops yy from asking about calls like that one for
// the rest of the session.
func (a *app) askAnswer(answer approval.Answer) {
	r := a.askReply
	name := a.askTool
	args := a.askArgs
	// The remember box stores one call-level key, not the whole tool: the
	// bash command prefix, the file path or the host the person allowed.
	// Calls with no such key (dynamic tools, dangerous commands) always ask.
	key := approval.RememberKey(name, args)
	remember := answer == approval.AnswerAllow && a.askRemember.Peek() && key != ""
	label := a.askName.Peek()
	mode := a.askMode.Peek()
	a.askReply = nil
	a.askTool = ""
	a.askArgs = ""
	a.askRemember.Set(false)
	a.askWhy.Set("")
	a.askOpen.Set(false)
	if answer != approval.AnswerAllow {
		a.clearDialogCall()
	}
	if remember {
		if a.remembered == nil {
			a.remembered = map[string]bool{}
		}
		a.remembered[key] = true
	}
	decision := approvalDecisionDenied
	if answer == approval.AnswerAllow {
		decision = approvalDecisionAllowed
	}
	a.recordApproval(approvalRecord{
		Time:       time.Now(),
		Tool:       name,
		Label:      label,
		Mode:       mode,
		Decision:   decision,
		Remembered: remember,
	})
	if r != nil {
		r <- answer
	}
}
