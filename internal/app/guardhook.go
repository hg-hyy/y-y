// The app side of the approval guard: the audit entry for a refusal by the
// guard lists, and the person's pre_tool hook, which runs before every tool
// call and refuses it with its stderr when the hook fails.
package app

import (
	"context"

	"yy/internal/approval"
	"yy/internal/audit"
	"yy/internal/hooks"
	"yy/internal/tools"
)

// ruleRefused writes a guard list refusal (program blacklist, command rule,
// network rule or the pre_tool hook) to the audit trail, with the rule id
// and note that decided it.
func (a *app) ruleRefused(ctx context.Context, call approval.Call, reason string) {
	a.auditEvent(ctx, audit.TypeFile, call.Name, "refused", reason)
}

// preToolHook adapts hooks.Runner.PreTool to approval.GuardConfig.PreTool. It
// runs the hook in the workspace folder behind the same OS sandbox as bash
// and the other hooks; a failing hook refuses the call and its reason becomes
// the tool result the model sees.
func (a *app) preToolHook(ctx context.Context, tool, args string) (string, bool) {
	if !(hooks.Runner{Config: a.cfg.Hooks}).Enabled(hooks.EventPreTool) {
		return "", false
	}
	ws := a.workspace(ctx)
	sh, err := tools.FindShell("")
	if err != nil {
		return "the pre_tool hook could not run: " + err.Error(), true
	}
	runner := hooks.Runner{Config: a.cfg.Hooks, Shell: sh, OnRun: a.hookRan(ctx), BlockProgram: programBlocker(),
		Sandbox: a.osSandbox(ws), BlockNetwork: a.cfg.shellNetworkBlocked()}
	reason, blocked := runner.PreTool(ctx, ws.Root, tool, args)
	if !blocked {
		return "", false
	}
	return "the call was refused by the pre_tool hook: " + reason, true
}
