package approval

import (
	"time"
)

// Answer is what the user answered in the approval dialog.
type Answer int

const (
	AnswerAllow Answer = iota
	AnswerDeny
	AnswerCancel
	AnswerExpire
	// AnswerDenyWithReason refuses the call and sends the person's words
	// back to the model with the refusal, so the next round can adjust
	// instead of retrying the same call.
	AnswerDenyWithReason
)

// Reasons sent back to the model with a rejected tool call. They are distinct
// on purpose: "the user said no", "the user closed the dialog" and "nobody
// answered in time" are different events, and the journal should say which.
const (
	ReasonDenied      = "the user denied this tool call"
	ReasonCancel      = "the user dismissed the approval dialog without answering"
	ReasonExpire      = "the approval request expired after 10 minutes without an answer"
	ReasonUnsupported = "the approval request did not name a function call"
	ReasonUnbound     = "the approval could not be bound to this call, so the call was not run"
)

// Reason is the rejection reason for an answer. It is empty for AnswerAllow.
// A denial with a reason reads as a denial here; the person's words travel
// in Reply.Reason and are joined to it by Reply.RefusalReason.
func (a Answer) Reason() string {
	switch a {
	case AnswerAllow:
		return ""
	case AnswerCancel:
		return ReasonCancel
	case AnswerExpire:
		return ReasonExpire
	default:
		return ReasonDenied
	}
}

// The scopes of an allow: how far the answer reaches. They are recorded with
// the answer so the receipt in the chat says what was authorized.
const (
	// ScopeOnce allows this one call only.
	ScopeOnce = "once"
	// ScopeSession remembers the call for the rest of the session.
	ScopeSession = "session"
	// ScopeAlways saves a signed rule that covers the call in later sessions.
	ScopeAlways = "always"
	// ScopeRemote was answered on the paired phone rather than at the window.
	ScopeRemote = "remote"
)

// Reply is the person's answer to one approval request: what they chose, the
// words they gave with a denial, how far an allow reaches, and how long the
// request waited for the answer.
type Reply struct {
	Answer Answer
	// Reason is what the person wrote when denying with a reason. It is
	// sent to the model as given (folded to one line) and shown in the
	// receipt.
	Reason string
	// Scope is one of the Scope constants for an allow; empty otherwise.
	Scope string
	// Waited is how long the request waited before it was answered.
	Waited time.Duration
}

// RefusalReason is the text sent back to the model when the call is refused:
// the answer's own wording, with the person's reason joined to it for
// AnswerDenyWithReason.
func (r Reply) RefusalReason() string {
	if r.Answer == AnswerDenyWithReason {
		if why := oneLine(r.Reason, 300); why != "" {
			return ReasonDenied + ": " + why
		}
		return ReasonDenied
	}
	return r.Answer.Reason()
}
