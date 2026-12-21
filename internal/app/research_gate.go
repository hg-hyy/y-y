package app

import (
	"context"
	"fmt"

	"github.com/microsoft/agent-framework-go/agent"

	"yy/internal/approval"
	"yy/internal/policy"
	"yy/internal/sandbox"
)

// researchGate enforces the read-only policy on the research subagent's own
// tool calls. The parent's call to research was already approved by the
// person's mode, so the allowed read-only calls inside need no second prompt.
func researchGate(a *app) agent.Middleware {
	return readOnlyGate(a, "the read-only research subagent")
}

// readOnlyGate enforces the read-only policy on an agent's tool calls (the
// research subagent, a side chat): only the research tool set may run, red
// lines and sandbox denials refuse the call, and an ask (a path rule, a
// dangerous call) fails closed because the agent has no dialog to ask
// through. who names the agent in the refusal texts.
func readOnlyGate(a *app, who string) agent.Middleware {
	return readOnlyGateFor(a, who, researchTools)
}

// readOnlyGateFor is readOnlyGate with the allowed tool set given by the
// caller: the role's tool set narrowed by the task contract's whitelist.
func readOnlyGateFor(a *app, who string, allowed map[string]bool) agent.Middleware {
	return agent.Hooks{Function: func(next func(context.Context) (any, error), ctx context.Context, inv *agent.FunctionInvocationContext) (any, error) {
		if inv == nil || inv.Function == nil {
			return next(ctx)
		}
		name := inv.Function.Name()
		if !allowed[name] {
			return fmt.Sprintf("Error: %s may not call %s.", who, name), nil
		}
		call := approval.Call{CallID: inv.CallID, Name: name, Arguments: inv.Arguments}
		if p := policy.Explain(name, inv.Arguments); p != nil {
			if a != nil {
				a.redlineRefused(ctx, call, p)
			}
			return p.Refusal(), nil
		}
		d := approval.Auto.Decide(name, inv.Arguments)
		if ws, ok := sandbox.WorkspaceFrom(ctx); ok {
			d = approval.DecideCall(approval.Auto, name, inv.Arguments, ws)
		}
		switch d.Verdict {
		case approval.Allow:
			return next(ctx)
		case approval.Deny:
			return "Error: " + d.Reason, nil
		default:
			reason := d.Reason
			if reason == "" {
				reason = "this call needs approval and " + who + " cannot ask the user"
			}
			return "Error: " + who + " may not run " + name + " here: " + reason, nil
		}
	}}
}
