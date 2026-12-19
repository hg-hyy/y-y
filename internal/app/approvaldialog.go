package app

import (
	"context"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"yy/internal/applog"
	"yy/internal/approval"
	"yy/internal/audit"
	"yy/internal/policy"
	"yy/internal/sandbox"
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
		// cannot do. The key line shows exactly what will be remembered.
		ui.Show(func() bool { return a.askRememberable.Get() }, func() {
			ui.Checkbox(a.askRemember, tr("Remember this call for this session", "本会话记住这类调用"))
			ui.Show(func() bool { return a.askKey.Get() != "" }, func() {
				ui.Text(func() string { return tr("Remembers: ", "将记住：") + a.askKey.Get() }).
					Style(s.FontSize(11), s.TextColor(fgFaint), s.MaxLines(2))
			})
		})
		// Always allow persists the call across sessions: a path rule in
		// ~/.yy/sandbox_rules.json for a file call, a standing key for a
		// command or host. Red lines and dangerous calls never get here.
		ui.Show(func() bool { return a.askAlwaysable.Get() }, func() {
			ui.Text(func() string {
				if a.askRulePath != "" {
					return tr("Always allow adds a path rule for this file in Settings > Security.",
						"始终允许会在 设置 > 安全 中为该文件添加一条路径规则。")
				}
				return tr("Always allow keeps this exact call allowed in later sessions.",
					"始终允许会让这个调用在之后的会话中也免询问。")
			}).Style(s.FontSize(11), s.TextColor(fgFaint), s.MaxLines(2))
		})
		ui.Text(tr("yy waits for your answer before it runs the tool.", "yy 会等你回答后再运行该工具。")).
			Style(s.FontSize(11.5), s.TextColor(fgFaint))
		ui.Row().Style(s.Justify(s.End), s.Gap(8), s.PaddingTop(2)).Children(func() {
			ui.Show(func() bool { return a.askAlwaysable.Get() }, func() {
				ui.Button(tr("Always allow", "始终允许")).OnClick(func() { a.askAnswerAlways() })
			})
			ui.Button(tr("Deny", "拒绝")).OnClick(func() { a.askAnswer(approval.AnswerDeny) })
			ui.PrimaryButton(tr("Allow", "允许")).OnClick(func() { a.askAnswer(approval.AnswerAllow) })
		})
	})
}

// rememberOffer reports what the approval dialog offers for a call: the
// call-level key the remember box would store, whether the remember box is
// shown at all, and whether the "Always allow" button is shown. A shell call
// that writes outside the workspace or drives the desktop through the input
// API is never remembered, whatever RememberKey says.
func rememberOffer(name, argsJSON, root string) (key string, rememberable, alwaysable bool) {
	key = approval.RememberKey(name, argsJSON)
	if policy.ShellWritesOutside(name, argsJSON, root) || policy.InterpreterWrite(name, argsJSON) {
		key = ""
	}
	return key, key != "", approval.CanAlwaysAllow(name, argsJSON, root)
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
		root := a.workspace(ctx).Root
		a.askWhy.Set(call.Reason)
		a.askRemember.Set(false)
		key, rememberable, alwaysable := rememberOffer(call.Name, call.Arguments, root)
		a.askKey.Set(key)
		a.askRememberable.Set(rememberable)
		a.askAlwaysable.Set(alwaysable)
		a.askRulePath, a.askRuleOp = "", ""
		if op, p, ok := approval.PathRule(call.Name, call.Arguments, root); ok {
			a.askRulePath, a.askRuleOp = p, op.String()
		}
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
	a.askKey.Set("")
	a.askAlwaysable.Set(false)
	a.askRulePath, a.askRuleOp = "", ""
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

// askAnswerAlways allows the call and keeps it allowed in later sessions: a
// file call adds a user path rule to ~/.yy/sandbox_rules.json, any other call
// adds its call-level key to ~/.yy/standing_rules.json. Both files are signed
// by yy. If the rule cannot be saved the call is still allowed once, with a
// toast saying it will not persist.
func (a *app) askAnswerAlways() {
	name := a.askTool
	args := a.askArgs
	key := approval.RememberKey(name, args)
	label := a.askName.Peek()
	mode := a.askMode.Peek()
	r := a.askReply
	var err error
	var detail string
	if a.askRulePath != "" {
		rule := sandbox.UserRule{Path: a.askRulePath, Op: a.askRuleOp, Verdict: "allow", Note: "allowed in the approval dialog"}
		err = sandbox.AddUserRule(rule)
		detail = "path rule " + a.askRuleOp + " " + rule.Path
	} else {
		err = approval.AddStanding(key)
		detail = "standing " + key
	}
	if err != nil {
		applog.Printf("always-allow rule not saved: %v", err)
	}
	if key != "" {
		if a.remembered == nil {
			a.remembered = map[string]bool{}
		}
		a.remembered[key] = true
	}
	a.askReply = nil
	a.askTool = ""
	a.askArgs = ""
	a.askRemember.Set(false)
	a.askWhy.Set("")
	a.askKey.Set("")
	a.askAlwaysable.Set(false)
	a.askRulePath, a.askRuleOp = "", ""
	a.askOpen.Set(false)
	a.clearDialogCall()
	if err == nil {
		a.rules.rev.Set(a.rules.rev.Get() + 1)
		a.auditCurrent(audit.TypeApproval, "rule", "always", detail)
	}
	if a.c != nil {
		if err != nil {
			a.c.Toast(tr("Allowed once; the rule was not saved: ", "本次已允许，但规则未保存：") + err.Error())
		} else {
			a.c.Toast(tr("Always allowed: ", "已始终允许：") + detail)
		}
	}
	a.recordApproval(approvalRecord{
		Time:       time.Now(),
		Tool:       name,
		Label:      label,
		Mode:       mode,
		Decision:   approvalDecisionAllowed,
		Remembered: key != "",
		Standing:   err == nil,
	})
	if r != nil {
		r <- approval.AnswerAllow
	}
}
