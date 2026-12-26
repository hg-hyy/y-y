package app

import (
	"context"
	"strings"
	"time"

	"yy/internal/applog"
	"yy/internal/approval"
	"yy/internal/audit"
	"yy/internal/policy"
	"yy/internal/remote"
	"yy/internal/sandbox"
)

// approvalQuietWindow is how long the dialog ignores Escape after it opens:
// a key pressed for the window behind it must not dismiss the call before
// the person has seen what it asks. The dialog never focuses a button when
// it opens, so Enter and Space cannot answer it either until a button is
// tabbed to on purpose.
var approvalQuietWindow = 300 * time.Millisecond

// silentCancelKey marks a context whose cancellation must close the dialog
// without logging a cancelled decision (the phone already answered).
type silentCancelKey struct{}

func silentCancel(ctx context.Context) bool {
	v, _ := ctx.Value(silentCancelKey{}).(bool)
	return v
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

// askApproval is the approval entry point for every turn: a local turn gets
// the desktop dialog with every option; a remote turn (its ctx carries a
// remote.TurnIO) shows the dialog without remember/always options and
// forwards the call to the phone, whichever answers first winning.
func (a *app) askApproval(ctx context.Context, call approval.Call) approval.Reply {
	if io := remote.TurnIOFrom(ctx); io != nil {
		return a.askApprovalRemote(ctx, call, io)
	}
	return a.askApprovalLocal(ctx, call, true)
}

// askApprovalRemote forwards a remote turn's approval to the phone and, when
// there is a window, shows the desktop dialog alongside it. The phone's vote
// wins if it comes first; a phone disconnect only stops waiting on the
// phone (the desktop dialog keeps waiting); timeout, host exit or no answer
// at all denies.
func (a *app) askApprovalRemote(ctx context.Context, call approval.Call, io remote.TurnIO) approval.Reply {
	root := a.workspace(ctx).Root
	im := call.Impact(root)
	_, impactText, _ := a.describeImpact(call, im)
	if impactText == "" {
		impactText = im.Target
	}
	req := remote.ApprovalRequest{Tool: call.Name, Summary: call.Label(), Impact: impactText}
	if a.c == nil {
		allow, answered := io.AskApproval(ctx, req)
		if !answered || !allow {
			return approval.Reply{Answer: approval.AnswerDeny, Scope: approval.ScopeRemote}
		}
		return approval.Reply{Answer: approval.AnswerAllow, Scope: approval.ScopeRemote}
	}
	dctx, cancel := context.WithCancel(context.WithValue(ctx, silentCancelKey{}, true))
	defer cancel()
	desk := make(chan approval.Reply, 1)
	go func() { desk <- a.askApprovalLocal(dctx, call, false) }()
	type outcome struct{ allow, answered bool }
	rem := make(chan outcome, 1)
	go func() {
		allow, answered := io.AskApproval(ctx, req)
		rem <- outcome{allow: allow, answered: answered}
	}()
	record := func(decision string) {
		a.post(func() {
			a.recordApproval(approvalRecord{
				Time:     time.Now(),
				Tool:     call.Name,
				Label:    call.Label(),
				Mode:     modeTitleName("Ask"),
				Decision: decision,
				ArgsHash: approval.ArgsHash(call.Name, call.Arguments),
			})
		})
	}
	select {
	case ans := <-desk:
		io.CloseApproval(ans.Answer == approval.AnswerAllow, "desktop")
		return ans
	case out := <-rem:
		cancel()
		<-desk
		if out.answered && out.allow {
			record(approvalDecisionAllowed)
			return approval.Reply{Answer: approval.AnswerAllow, Scope: approval.ScopeRemote}
		}
		record(approvalDecisionDenied)
		return approval.Reply{Answer: approval.AnswerDeny, Scope: approval.ScopeRemote}
	case <-ctx.Done():
		cancel()
		<-desk
		return approval.Reply{Answer: approval.AnswerCancel}
	}
}

// askApprovalLocal shows the approval dialog for a call and waits for the
// answer. allowRemember false hides the remember and always-allow options
// (remote turns never remember). It is called from the agent's goroutine.
func (a *app) askApprovalLocal(ctx context.Context, call approval.Call, allowRemember bool) approval.Reply {
	if a.c == nil {
		return approval.Reply{Answer: approval.AnswerDeny}
	}
	// The workspace and what the call would touch are worked out here, on
	// the run's goroutine: the dialog should not wait on a stat of a slow
	// drive while it draws.
	root := a.workspace(ctx).Root
	im := call.Impact(root)
	reply := make(chan approval.Reply, 1)
	a.post(func() {
		if a.askReply != nil {
			// One at a time: a second call is denied rather than queued.
			reply <- approval.Reply{Answer: approval.AnswerDeny}
			return
		}
		a.askName.Set(call.Label())
		a.askMode.Set(a.mode().Title())
		head, body, where := a.describeImpact(call, im)
		a.askHead.Set(head)
		a.askBody.Set(body)
		a.askWhere.Set(where)
		a.askCommand.Set(approvalCommand(call.Name, call.Arguments))
		a.askMeta.Set(call.Name + " · " + tr("Mode: ", "模式：") + modeTitleName(a.mode().Title()))
		a.askWhy.Set(call.Reason)
		a.askBasis.Set(call.Basis)
		lines, more := approvalPreview(call.Name, call.Arguments, root)
		a.askPreview.Set(lines)
		a.askPreviewMore.Set(more)
		key, rememberable, alwaysable := rememberOffer(call.Name, call.Arguments, root)
		if !allowRemember {
			rememberable, alwaysable = false, false
		}
		risk := approval.RiskFor(call.Name, call.Arguments, root)
		a.askRisk.Set(risk)
		// Medium-risk calls confirm the first time with "don't ask again"
		// checked by default; high-risk calls start at "only this once".
		// The suggested answer is that preselected scope and never the
		// persistent "always allow", which stays in the options menu.
		scope := scopeOnce
		if risk == approval.RiskMedium && rememberable {
			scope = scopeSession
		}
		a.askScope.Set(scope)
		a.askSuggested.Set(scope)
		a.askKey.Set(key)
		a.askRememberable.Set(rememberable)
		a.askAlwaysable.Set(alwaysable)
		a.askRulePath, a.askRuleOp = "", ""
		if op, p, ok := approval.PathRule(call.Name, call.Arguments, root); ok {
			a.askRulePath, a.askRuleOp = p, op.String()
		}
		a.askTool = call.Name
		a.askArgs = call.Arguments
		a.askReason.Set("")
		a.askReasonOpen.Set(false)
		a.markDialogCall(call.CallID)
		a.askOpenedAt = time.Now()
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
		// The run was stopped (or the phone answered first): close the
		// dialog and refuse the call.
		closeDialog()
		if !silentCancel(ctx) {
			a.recordUnanswered(call, approvalDecisionCancelled)
		}
		return approval.Reply{Answer: approval.AnswerCancel}
	case <-time.After(approvalTimeout):
		closeDialog()
		a.recordUnanswered(call, approvalDecisionExpired)
		return approval.Reply{Answer: approval.AnswerExpire}
	}
}

// syncAskMode keeps an open approval dialog in step with a mode switch made
// while it waits: the meta line names the new mode, and the answer is logged
// under it.
func (a *app) syncAskMode() {
	if a.askReply == nil {
		return
	}
	title := a.mode().Title()
	a.askMode.Set(title)
	a.askMeta.Set(a.askTool + " · " + tr("Mode: ", "模式：") + modeTitleName(title))
}

// askQuiet reports whether the dialog is still inside the quiet window right
// after it opened, when a stray key meant for the window behind it is
// ignored.
func (a *app) askQuiet() bool {
	return !a.askOpenedAt.IsZero() && time.Since(a.askOpenedAt) < approvalQuietWindow
}

// askDismiss closes the approval dialog without an answer, as Escape does:
// the call is cancelled, which the model and the approval log see apart
// from a denial. While the deny-with-reason box is open, Escape closes the
// box first; inside the quiet window it does nothing.
func (a *app) askDismiss() {
	r := a.askReply
	if r == nil {
		return
	}
	if a.askReasonOpen.Peek() {
		a.askReasonOpen.Set(false)
		a.askReason.Set("")
		return
	}
	if a.askQuiet() {
		return
	}
	label, mode := a.askName.Peek(), a.askMode.Peek()
	a.askReply = nil
	a.askOpen.Set(false)
	a.clearDialogCall()
	a.recordApproval(approvalRecord{
		Time:     time.Now(),
		Tool:     a.askTool,
		Label:    label,
		Mode:     mode,
		Decision: approvalDecisionCancelled,
		ArgsHash: approval.ArgsHash(a.askTool, a.askArgs),
	})
	a.resetAskDialog()
	r <- approval.Reply{Answer: approval.AnswerCancel}
}

// resetAskDialog clears the dialog's per-call state once it is answered, so
// the next call opens clean.
func (a *app) resetAskDialog() {
	a.askTool = ""
	a.askArgs = ""
	a.askScope.Set(scopeOnce)
	a.askSuggested.Set(scopeOnce)
	a.askRisk.Set(approval.RiskLow)
	a.askBasis.Set(approval.BasisUnchecked)
	a.askWhy.Set("")
	a.askKey.Set("")
	a.askAlwaysable.Set(false)
	a.askReason.Set("")
	a.askReasonOpen.Set(false)
	a.askRulePath, a.askRuleOp = "", ""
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
			ArgsHash: approval.ArgsHash(call.Name, call.Arguments),
		})
	})
}

// askAnswerAllow runs the call under the chosen authorization: a plain allow,
// which remembers the call for the session when that scope was chosen. The
// persistent "always allow" is a menu action of its own (askAnswerAlways).
func (a *app) askAnswerAllow() {
	a.askAnswer(approval.AnswerAllow, "")
}

// askAnswerDenyWithReason refuses the call with the words the person wrote
// in the reason box; an empty box is a plain denial.
func (a *app) askAnswerDenyWithReason() {
	reason := strings.TrimSpace(a.askReason.Peek())
	if reason == "" {
		a.askAnswer(approval.AnswerDeny, "")
		return
	}
	a.askAnswer(approval.AnswerDenyWithReason, reason)
}

// askAnswer closes the dialog with the user's answer. Allowing with the
// session scope chosen stops yy from asking about calls with the same tool
// and scope for the rest of the session; a denial may carry the person's
// reason, which goes to the approval log, the receipt and the model.
func (a *app) askAnswer(answer approval.Answer, reason string) {
	r := a.askReply
	name := a.askTool
	args := a.askArgs
	// The session scope stores one call-level key, not the whole tool: the
	// bash command line, the file path or the host the person allowed.
	// Calls with no such key (dynamic tools, dangerous commands) always ask.
	key := approval.RememberKey(name, args)
	remember := answer == approval.AnswerAllow && a.askScope.Peek() == scopeSession && key != ""
	label := a.askName.Peek()
	mode := a.askMode.Peek()
	waited := time.Since(a.askOpenedAt)
	reply := approval.Reply{Answer: answer, Reason: reason, Waited: waited}
	if answer == approval.AnswerAllow {
		reply.Scope = approval.ScopeOnce
		if remember {
			reply.Scope = approval.ScopeSession
		}
	}
	a.askReply = nil
	a.askOpen.Set(false)
	if answer != approval.AnswerAllow {
		a.clearDialogCall()
	}
	if remember {
		a.rememberCall(key)
	}
	decision := approvalDecisionDenied
	if answer == approval.AnswerAllow {
		decision = approvalDecisionAllowed
	}
	a.resetAskDialog()
	a.recordApproval(approvalRecord{
		Time:       time.Now(),
		Tool:       name,
		Label:      label,
		Mode:       mode,
		Decision:   decision,
		Reason:     reason,
		ArgsHash:   approval.ArgsHash(name, args),
		Remembered: remember,
	})
	if r != nil {
		r <- reply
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
	waited := time.Since(a.askOpenedAt)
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
		a.rememberCall(key)
	}
	a.askReply = nil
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
	a.resetAskDialog()
	a.recordApproval(approvalRecord{
		Time:       time.Now(),
		Tool:       name,
		Label:      label,
		Mode:       mode,
		Decision:   approvalDecisionAllowed,
		ArgsHash:   approval.ArgsHash(name, args),
		Remembered: key != "",
		Standing:   err == nil,
	})
	if r != nil {
		reply := approval.Reply{Answer: approval.AnswerAllow, Scope: approval.ScopeAlways, Waited: waited}
		if err != nil {
			// The call was allowed once; the rule was not kept.
			reply.Scope = approval.ScopeOnce
		}
		r <- reply
	}
}
