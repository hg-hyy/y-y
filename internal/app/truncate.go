package app

import (
	"context"
	"iter"

	"github.com/microsoft/agent-framework-go/agent"
	"github.com/microsoft/agent-framework-go/agent/harness/toolapproval"
	"github.com/microsoft/agent-framework-go/message"

	"yy/internal/applog"
	"yy/internal/runtime"
)

// truncationMiddleware refuses tool calls that arrived in a model response cut
// off by the output token limit (finish=length): the arguments may be
// incomplete, so the call must not run. The provider hook watches each
// response, records its streamed call ids and marks the response when a chunk
// says length; the function hook, first in the chain, returns the fixed
// receipt without calling next, so the call skips the budget, the guard, the
// approval flow and the side-effect ledger while every call still gets a
// result. Outside a core turn the guard is absent and the hooks pass through.
func (a *app) truncationMiddleware() agent.Middleware {
	return agent.Hooks{
		Provider: func(next agent.RunFunc, ctx context.Context, messages []*message.Message, opts ...agent.Option) iter.Seq2[*agent.ResponseUpdate, error] {
			g := runtime.TruncationGuardFrom(ctx)
			if g == nil {
				return next(ctx, messages, opts...)
			}
			return func(yield func(*agent.ResponseUpdate, error) bool) {
				g.BeginResponse()
				for update, err := range next(ctx, messages, opts...) {
					if err != nil {
						yield(nil, err)
						return
					}
					if update != nil {
						for _, c := range update.Contents {
							if fc, ok := c.(*message.FunctionCallContent); ok && fc != nil {
								g.Pending(fc.CallID)
							}
						}
						if update.FinishReason == "length" {
							g.MarkTruncated()
						}
					}
					if !yield(update, nil) {
						return
					}
				}
			}
		},
		Function: func(next func(context.Context) (any, error), ctx context.Context, inv *agent.FunctionInvocationContext) (any, error) {
			g := runtime.TruncationGuardFrom(ctx)
			if g == nil || inv == nil || inv.Function == nil {
				return next(ctx)
			}
			if g.TruncatedResponse() || g.BlockedCall(inv.CallID) {
				g.NoteBlocked()
				name := inv.Function.Name()
				if g.StopLoop() {
					inv.Terminate = true
				}
				applog.Printf("blocked tool call %s: the model response hit the output token limit", name)
				return runtime.TruncatedToolReceipt, nil
			}
			res, err := next(ctx)
			g.NoteExecuted()
			return res, err
		},
	}
}

// truncatedCallRule auto-approves a call whose response was cut off: the
// truncation middleware refuses it anyway, so the person is not asked about a
// call that will not run.
func truncatedCallRule() toolapproval.AutoApprovalRule {
	return func(ctx context.Context, _ *toolapproval.ToolAutoApprovalRuleContext) (bool, error) {
		g := runtime.TruncationGuardFrom(ctx)
		return g != nil && g.TruncatedResponse(), nil
	}
}
