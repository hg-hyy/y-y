package approval

import (
	"context"
	"fmt"

	"github.com/microsoft/agent-framework-go/agent"
	"github.com/microsoft/agent-framework-go/message"

	"yy/internal/policy"
)

// Bridge drives an agent run through the tool-approval flow: it runs the
// agent, and whenever a tool-approval request surfaces it decides it (refusing
// red lines, asking the user when the mode says so), sends the answer back with
// a follow-up run, and repeats until the agent has no more requests.
type Bridge struct {
	// Mode is read on each request, so switching mode takes effect at once.
	Mode func() Mode
	// Ask shows the approval dialog and waits for the user's answer, which
	// may carry the person's reason for a denial and the scope of an allow.
	// When nil, an Ask decision is denied.
	Ask func(ctx context.Context, call Call) Reply
	// OnRefusal, when set, is called when a red line refuses a call in
	// Respond. A red line never surfaces as a request, so this is where the
	// refusal reaches the audit trail.
	OnRefusal func(ctx context.Context, call Call, reason *policy.Prohibition)
	// OnRuleRefusal, when set, is called when a sandbox rule refuses a call
	// in Respond, with the rule's reason.
	OnRuleRefusal func(ctx context.Context, call Call, reason string)
	// Grants, when set, binds each answer the person gives to the call it
	// was given for: the bridge records the call before asking, marks it
	// approved (with an expiry) only when the answer is Allow, and releases
	// it otherwise. When nil, the grants carried by ctx are used.
	Grants *Grants
}

// maxApprovalRounds bounds how many approval round-trips one user turn may
// make, so a model that keeps calling approval-required tools cannot loop
// forever.
const maxApprovalRounds = 200

// Run executes the agent and answers its approval requests. onUpdate, when set,
// receives every streamed update (including the approval requests and tool
// results) as they arrive.
func (b *Bridge) Run(ctx context.Context, ag *agent.Agent, opts []agent.Option, messages []*message.Message, onUpdate func(*agent.ResponseUpdate)) error {
	pending := messages
	for round := 0; round < maxApprovalRounds; round++ {
		var requests []*message.ToolApprovalRequestContent
		for update, err := range ag.Run(ctx, pending, opts...) {
			if err != nil {
				return err
			}
			if update == nil {
				continue
			}
			for _, content := range update.Contents {
				if req, ok := content.(*message.ToolApprovalRequestContent); ok && req != nil {
					requests = append(requests, req)
				}
			}
			if onUpdate != nil {
				onUpdate(update)
			}
		}
		if len(requests) == 0 {
			return nil
		}
		responses := make([]message.Content, 0, len(requests))
		for _, req := range requests {
			if resp := b.Respond(ctx, req); resp != nil {
				responses = append(responses, resp)
			}
		}
		pending = []*message.Message{message.New(responses...)}
	}
	return fmt.Errorf("approval: more than %d approval rounds in one turn; stopping", maxApprovalRounds)
}

// Respond decides one surfaced approval request and builds the response the
// framework sends back: a red line is refused without asking, an Ask decision
// goes to the user, and anything else is approved.
func (b *Bridge) Respond(ctx context.Context, req *message.ToolApprovalRequestContent) *message.ToolApprovalResponseContent {
	if req == nil {
		return nil
	}
	fc, ok := req.ToolCall.(*message.FunctionCallContent)
	if !ok || fc == nil {
		return req.CreateResponse(false, ReasonUnsupported)
	}
	call := Call{CallID: fc.CallID, Name: fc.Name, Arguments: fc.Arguments}
	mode := Auto
	if b.Mode != nil {
		mode = b.Mode()
	}
	switch d := decide(ctx, mode, call.Name, call.Arguments); d.Verdict {
	case Deny:
		if p := policy.Explain(call.Name, call.Arguments); p != nil {
			if b.OnRefusal != nil {
				b.OnRefusal(ctx, call, p)
			}
		} else if b.OnRuleRefusal != nil {
			b.OnRuleRefusal(ctx, call, d.Reason)
		}
		return req.CreateResponse(false, d.Reason)
	case Ask:
		call.Reason = d.Reason
		call.Basis = d.Basis
		grants := b.Grants
		if grants == nil {
			grants = GrantsFrom(ctx)
		}
		if grants != nil {
			grants.Begin(call)
		}
		reply := Reply{Answer: AnswerDeny}
		if b.Ask != nil {
			reply = b.Ask(ctx, call)
		}
		if reply.Answer == AnswerAllow {
			if grants != nil && !grants.Approve(call) {
				return req.CreateResponse(false, ReasonUnbound)
			}
			return req.CreateResponse(true, "")
		}
		if grants != nil {
			grants.Release(call)
		}
		return req.CreateResponse(false, reply.RefusalReason())
	default:
		return req.CreateResponse(true, "")
	}
}
