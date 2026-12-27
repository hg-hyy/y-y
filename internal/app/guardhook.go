// The app side of the approval guard: the audit entry for a refusal by the
// guard lists, the person's pre_tool hook, which runs before every tool
// call and refuses it with its stderr when the hook fails, and the observe-
// only post_tool hook, which runs after the call returns.
package app

import (
	"context"
	"fmt"
	"time"

	"yy/internal/approval"
	"yy/internal/audit"
	"yy/internal/hooks"
	"yy/internal/resilience"
	"yy/internal/session"
	"yy/internal/trace"
	"yy/internal/transcript"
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
	cfg := a.cfgCopy()
	if !(hooks.Runner{Config: cfg.Hooks}).Enabled(hooks.EventPreTool) {
		return "", false
	}
	ws := a.workspace(ctx)
	sh, err := a.shell()
	if err != nil {
		return "the pre_tool hook could not run: " + err.Error(), true
	}
	runner := hooks.Runner{Config: cfg.Hooks, Shell: sh, OnRun: a.hookRan(ctx), BlockProgram: programBlocker(),
		Sandbox: a.osSandbox(ws), BlockNetwork: cfg.shellNetworkBlocked()}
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
	// Every completed tool call is journaled (and folded into the chat's
	// state index) before the user's own post_tool hook, whether or not one
	// is configured: a turn interrupted later can then list what already
	// ran.
	a.journalToolStep(ctx, tool, args, result, err)
	cfg := a.cfgCopy()
	hcfg := cfg.Hooks
	if !(hooks.Runner{Config: hcfg}).Enabled(hooks.EventPostTool) || !hcfg.MatchesTool(tool) {
		return
	}
	ws := a.workspace(ctx)
	sh, findErr := a.shell()
	if findErr != nil {
		return
	}
	runner := hooks.Runner{Config: hcfg, Shell: sh, OnRun: a.hookRan(ctx), BlockProgram: programBlocker(),
		Sandbox: a.osSandbox(ws), BlockNetwork: cfg.shellNetworkBlocked()}
	text, ok := toolResultSummary(result, err)
	runner.PostTool(ctx, ws.Root, tool, args, text, ok)
}

// journalToolStep appends a tool event to the chat's journal, which also
// folds it into state.json: the call id, tool, argument digest and whether
// it failed, so a turn interrupted mid-way can list the calls that already
// completed.
func (a *app) journalToolStep(ctx context.Context, tool, args string, result any, err error) {
	rc := runFrom(ctx)
	if rc == nil || rc.sessionID == "" {
		return
	}
	dir, derr := transcript.SessionDir(rc.sessionID)
	if derr != nil || dir == "" {
		return
	}
	text, ok := toolResultSummary(result, err)
	callID := approval.CallIDFromContext(ctx)
	ev := session.Event{
		Type:   "tool",
		Turn:   rc.turn,
		CallID: callID,
		Tool:   tool,
		Digest: resilience.Digest(args),
		Failed: !ok || isFailure(text),
		Text:   brief(text),
	}
	if tr := trace.From(ctx); tr != nil {
		status := "ok"
		if ev.Failed {
			status = "failed"
		}
		if sp, finished := tr.FinishKeyed(callID, status, nil); finished {
			ev.TraceID, ev.SpanID, ev.ParentID, ev.DurationMS = sp.TraceID, sp.SpanID, sp.ParentID, sp.DurationMS
			if lim := turnLimitsFrom(ctx); lim != nil {
				lim.NoteToolDuration(time.Duration(sp.DurationMS) * time.Millisecond)
			}
		}
	}
	_ = session.AppendEvent(dir, ev)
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
