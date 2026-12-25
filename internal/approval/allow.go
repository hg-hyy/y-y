package approval

import (
	"context"
	"strings"

	"github.com/microsoft/agent-framework-go/agent/harness/toolapproval"

	"yy/internal/guard"
	"yy/internal/policy"
	"yy/internal/sandbox"
)

// ToolAllowedRule is an auto-approval rule that approves a call the person
// chose to remember for the session, matched by its call-level key (see
// RememberKey): a bash command prefix, one file path or one host, not the
// whole tool. The guard still refuses red lines before a tool runs, whatever
// this rule answers; dynamic execution surfaces are never remembered (see
// Rememberable); and a dangerous call is never approved by a remembered key.
func ToolAllowedRule(allowed func(name, argsJSON string) bool) toolapproval.AutoApprovalRule {
	return func(ctx context.Context, c *toolapproval.ToolAutoApprovalRuleContext) (bool, error) {
		if c == nil || c.FunctionCall == nil {
			return false, nil
		}
		// A remote turn never runs on remembered or standing allows.
		if NoAuto(ctx) {
			return false, nil
		}
		name, args := c.FunctionCall.Name, c.FunctionCall.Arguments
		if !Rememberable(name) {
			return false, nil
		}
		key := RememberKey(name, args)
		if key == "" {
			return false, nil
		}
		if policy.Explain(name, args) != nil || policy.IsDangerous(name, args) || policy.InterpreterWrite(name, args) {
			return false, nil
		}
		if guardAsksOrDenies(name, args) {
			// A user command or network rule that asks (or refuses) must not
			// be skipped by a remembered or standing key: leave the call to
			// the mode's own decision, which shows the dialog.
			return false, nil
		}
		if ws, ok := sandbox.WorkspaceFrom(ctx); ok && policy.ShellWritesOutside(name, args, ws.Root) {
			return false, nil
		}
		if StandingAllows(key) {
			return true, nil
		}
		if allowed == nil {
			return false, nil
		}
		return allowed(name, args), nil
	}
}

// guardAsksOrDenies reports whether the person's guard lists (or the built-in
// plain-http rule) would ask about or refuse this call. A remembered or
// standing allow may not skip an explicit ask rule.
func guardAsksOrDenies(name, argsJSON string) bool {
	if piiHits(name, argsJSON) {
		// A call that would send personal data to a network target always
		// asks; a remembered or standing allow may not skip that dialog.
		return true
	}
	if policy.PlaintextHTTP(name, argsJSON) != "" {
		return true
	}
	if v, _, ok := guard.DecideCommand(name, argsJSON); ok && v != "allow" {
		return true
	}
	if v, _, ok := guard.DecideNetwork(name, argsJSON); ok && v != "allow" {
		return true
	}
	return false
}

// neverRemember are the fixed tools that always ask and never offer "remember
// this call": dynamic execution surfaces, the installer tools, ssh_file
// (remote writes sit outside the sandbox, snapshots and /undo) and the
// read-only subagents. A gate test checks every name here exists in the tool
// registry (toolsurface) or is provided by the skills provider.
var neverRemember = map[string]bool{
	"run_skill_script": true,
	"run_script":       true,
	"browser_eval":     true,
	"skill_install":    true,
	"mcp_add":          true,
	"ssh_file":         true,
	"request_tools":    true,
	"research":         true,
	"fanout":           true,
	"library_add":      true,
	"library_index":    true,
}

// Rememberable reports whether "remember this tool for this session" applies
// to a tool. Fixed tools may be remembered; dynamic execution surfaces - MCP
// tools, skill scripts, browser_eval and the installer tools - always ask, so
// remembering one cannot silently approve arbitrary later code or config
// changes. ssh_file is never remembered either: its remote writes sit outside
// the sandbox, snapshots and /undo, and the host can change on every call.
// request_tools is never remembered: remembering it would unlock any MCP
// group without asking again. research is never remembered either: it is a
// network-capable read-only subagent whose question is arbitrary, so
// remembering one call would auto-approve every later research question.
func Rememberable(name string) bool {
	n := strings.ToLower(strings.TrimSpace(name))
	if n == "" || strings.HasPrefix(n, "mcp__") || policy.IsDesktopTool(n) {
		return false
	}
	if neverRemember[n] {
		return false
	}
	return true
}
