package approval

import (
	"context"
	"strings"

	"github.com/microsoft/agent-framework-go/agent/harness/toolapproval"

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
	switch n {
	case "run_skill_script", "run_script", "browser_eval", "skill_install", "mcp_add", "ssh_file", "request_tools", "research":
		return false
	}
	return true
}
