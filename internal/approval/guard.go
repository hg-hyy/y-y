package approval

import (
	"context"

	"github.com/microsoft/agent-framework-go/agent"

	"yy/internal/guard"
	"yy/internal/policy"
)

// GuardConfig configures the function guard.
type GuardConfig struct {
	// OnInvoke, when set, is called just before a permitted tool executes. It
	// lets the UI show a step for calls that were auto-approved and therefore
	// never surfaced as an approval request.
	OnInvoke func(ctx context.Context, call Call)
	// OnRefusal, when set, is called when a red line refuses a call, so the
	// refusal can be written to the audit trail.
	OnRefusal func(ctx context.Context, call Call, reason *policy.Prohibition)
	// OnRuleRefusal, when set, is called when a guard list (program
	// blacklist, command or network rule) refuses a call.
	OnRuleRefusal func(ctx context.Context, call Call, reason string)
	// PreTool, when set, runs the person's pre_tool hook before a permitted
	// call executes: a non-empty reason with blocked true refuses the call
	// and becomes its result string.
	PreTool func(ctx context.Context, tool, args string) (reason string, blocked bool)
	// PostTool, when set, is called after a permitted call returns, with the
	// tool's result (or error). It observes only: it cannot change the
	// result or fail the call.
	PostTool func(ctx context.Context, tool, args string, result any, err error)
	// Grants, when set, verifies the person's approval for each call that was
	// surfaced to the dialog: the approval must be for this exact tool and
	// arguments, not expired and not used before. When nil, the grants
	// carried by ctx (WithGrants) are used.
	Grants *Grants
}

// Guard is the second line of defense: a function middleware that refuses a
// prohibited call before the tool runs, even if it somehow got past the
// approval flow. It returns the refusal as the tool's result string so the
// model sees why, and the tool is never invoked.
func Guard(cfg GuardConfig) agent.Middleware {
	return agent.Hooks{Function: func(next func(context.Context) (any, error), ctx context.Context, inv *agent.FunctionInvocationContext) (any, error) {
		if inv == nil || inv.Function == nil {
			return next(ctx)
		}
		name := inv.Function.Name()
		call := Call{CallID: inv.CallID, Name: name, Arguments: inv.Arguments}
		if p := policy.Explain(name, inv.Arguments); p != nil {
			if cfg.OnRefusal != nil {
				cfg.OnRefusal(ctx, call, p)
			}
			return p.Refusal(), nil
		}
		if blocked := guard.BlockedProgram(name, inv.Arguments); blocked != "" {
			reason := programBlockedReason(blocked)
			if cfg.OnRuleRefusal != nil {
				cfg.OnRuleRefusal(ctx, call, reason)
			}
			return reason, nil
		}
		if verdict, id, ok := guard.DecideCommand(name, inv.Arguments); ok && verdict == "deny" {
			reason := commandRuleReason(id)
			if cfg.OnRuleRefusal != nil {
				cfg.OnRuleRefusal(ctx, call, reason)
			}
			return reason, nil
		}
		if host := policy.PlaintextHTTP(name, inv.Arguments); host != "" {
			reason := plaintextReason(host)
			if cfg.OnRuleRefusal != nil {
				cfg.OnRuleRefusal(ctx, call, reason)
			}
			return reason, nil
		}
		if verdict, id, ok := guard.DecideNetwork(name, inv.Arguments); ok && verdict == "deny" {
			reason := networkRuleReason(id)
			if cfg.OnRuleRefusal != nil {
				cfg.OnRuleRefusal(ctx, call, reason)
			}
			return reason, nil
		}
		// A call the dialog asked about runs only on the approval given for
		// this exact call, before it expires and only once. Calls the mode or
		// a remembered rule allowed have no grant entry and pass. The
		// explicit flag marks a call the person approved in the dialog, so a
		// tool can tell that approval apart from an auto-allowed call.
		grants := cfg.Grants
		if grants == nil {
			grants = GrantsFrom(ctx)
		}
		explicit, gerr := grants.ConsumeApproved(call)
		if gerr != nil {
			reason := "approval refused: " + gerr.Error()
			if cfg.OnRuleRefusal != nil {
				cfg.OnRuleRefusal(ctx, call, reason)
			}
			return reason, nil
		}
		ctx = WithPersonApproval(ctx, explicit)
		if cfg.PreTool != nil {
			if reason, blocked := cfg.PreTool(ctx, name, inv.Arguments); blocked {
				if cfg.OnRuleRefusal != nil {
					cfg.OnRuleRefusal(ctx, call, reason)
				}
				return reason, nil
			}
		}
		if cfg.OnInvoke != nil {
			cfg.OnInvoke(ctx, call)
		}
		result, err := next(WithCallID(ctx, inv.CallID))
		if cfg.PostTool != nil {
			// PostTool gets the call id in its context too, so the app can
			// journal which call completed.
			cfg.PostTool(WithCallID(ctx, inv.CallID), name, inv.Arguments, result, err)
		}
		return result, err
	}}
}
