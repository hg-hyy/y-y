// The audit side of hooks: every hook run is recorded with its event, how it
// ended and a short hash of its command. The command text is never written,
// since a hook may carry a secret.
package app

import (
	"context"
	"strconv"
	"strings"

	"yy/internal/audit"
	"yy/internal/hooks"
)

// hookRan returns the hooks.Runner callback that appends one audit event per
// hook run: pre_bash, post_bash, on_session_start and post_turn all land in
// the trail with their outcome.
func (a *app) hookRan(ctx context.Context) func(event, command string, o hooks.Outcome) {
	return func(event, command string, o hooks.Outcome) {
		a.auditEvent(ctx, audit.TypeHook, event, hookOutcome(o), hookAuditDetail(command, o))
	}
}

// hookOutcome names how a hook run ended in one word.
func hookOutcome(o hooks.Outcome) string {
	switch {
	case o.Err != nil:
		return "error"
	case o.TimedOut:
		return "timeout"
	case len(o.Blocked) > 0:
		return "blocked"
	case o.Code != 0:
		return "failed"
	default:
		return "ok"
	}
}

// hookAuditDetail is the audit detail of one run: the command's hash and the
// exit code or error, never the command itself.
func hookAuditDetail(command string, o hooks.Outcome) string {
	detail := "command sha256:" + hooks.CommandHash(command)
	if o.Err != nil {
		return detail + " error:" + o.Err.Error()
	}
	if o.TimedOut {
		return detail + " timed out"
	}
	if len(o.Blocked) > 0 {
		return detail + " blocked:" + strings.Join(o.Blocked, ",") + " exit:" + strconv.Itoa(o.Code)
	}
	return detail + " exit:" + strconv.Itoa(o.Code)
}
