// The app side of the approval guard: the audit entry for a refusal by the
// guard lists, the person's pre_tool hook, which runs before every tool
// call and refuses it with its stderr when the hook fails, and the observe-
// only post_tool hook, which runs after the call returns.
package app

import (
	"context"
	"fmt"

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

// postToolHook adapts hooks.Runner.PostTool to approval.GuardConfig.PostTool.
// It runs the observe-only hook in the workspace folder behind the same OS
// sandbox as bash and the other hooks. The hook's exit code never changes
// the tool's result, and a tool that does not match the configured matcher
// starts no hook process.
func (a *app) postToolHook(ctx context.Context, tool, args string, result any, err error) {
	cfg := a.cfg.Hooks
	if !(hooks.Runner{Config: cfg}).Enabled(hooks.EventPostTool) || !cfg.MatchesTool(tool) {
		return
	}
	ws := a.workspace(ctx)
	sh, findErr := tools.FindShell("")
	if findErr != nil {
		return
	}
	runner := hooks.Runner{Config: cfg, Shell: sh, OnRun: a.hookRan(ctx), BlockProgram: programBlocker(),
		Sandbox: a.osSandbox(ws), BlockNetwork: a.cfg.shellNetworkBlocked()}
	text, ok := toolResultSummary(result, err)
	runner.PostTool(ctx, ws.Root, tool, args, text, ok)
}

// toolResultSummary turns a tool call's return value into the text and
// success flag a post_tool hook sees.
func toolResultSummary(result any, err error) (string, bool) {
	if err != nil {
		return err.Error(), false
	}
	switch v := result.(type) {
	case nil:
		return "", true
	case string:
		return v, true
	case []byte:
		return string(v), true
	default:
		return fmt.Sprint(v), true
	}
}
