package app

import (
	"context"
	"fmt"
	"strings"
	"time"

	"yy/internal/approval"
)

// approvalReceipt is the one-line record left under a tool call's step once
// the person answered the approval dialog: what was decided, how far an
// allow reaches, how long the dialog waited and, for a denial with a reason,
// the person's words. A dismissed or expired dialog leaves no line.
func approvalReceipt(r approval.Reply) string {
	switch r.Answer {
	case approval.AnswerAllow:
		scope := tr("only this once", "仅本次")
		switch r.Scope {
		case approval.ScopeSession:
			scope = tr("remembered for this session", "本会话内记住")
		case approval.ScopeAlways:
			scope = tr("always allowed", "已始终允许")
		case approval.ScopeRemote:
			scope = tr("answered on the phone", "已在手机端处理")
		}
		parts := []string{tr("✓ Approved", "✓ 已允许")}
		if w := receiptWaited(r.Waited); w != "" {
			parts = append(parts, w)
		}
		parts = append(parts, scope)
		return strings.Join(parts, " · ")
	case approval.AnswerDeny, approval.AnswerDenyWithReason:
		if why := strings.TrimSpace(r.Reason); why != "" {
			return tr("⊘ Denied", "⊘ 已拒绝") + " · " + clipReceipt(why, 200)
		}
		return tr("⊘ Denied", "⊘ 已拒绝")
	}
	return ""
}

// approvalApprover answers the dialog and leaves a receipt under the call's
// step: what was decided, how far it reaches and, for a denial with a reason,
// the person's words. A dismissed or expired dialog leaves none.
func (a *app) approvalApprover(t *turn) func(context.Context, approval.Call) approval.Reply {
	return func(ctx context.Context, call approval.Call) approval.Reply {
		reply := a.askApproval(ctx, call)
		if note := approvalReceipt(reply); note != "" {
			a.post(func() { a.noteApproval(t, call.CallID, note) })
		}
		return reply
	}
}

// receiptWaited says how long the dialog waited, once that is a whole second
// or more.
func receiptWaited(d time.Duration) string {
	secs := int(d / time.Second)
	if secs < 1 {
		return ""
	}
	return fmt.Sprintf(tr("waited %ds", "等待 %d 秒"), secs)
}

// clipReceipt folds the person's reason to one line for the receipt and cuts
// it at max runes; the words themselves are not changed.
func clipReceipt(s string, max int) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > max {
		return string(r[:max]) + "…"
	}
	return s
}
