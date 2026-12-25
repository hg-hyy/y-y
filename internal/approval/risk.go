package approval

import (
	"strings"

	"yy/internal/policy"
)

// Risk is how much a tool call can change, which decides how the approval
// dialog asks: high confirms every time, medium confirms the first time with
// "don't ask again" checked by default, and low is explained inline without
// a dialog.
type Risk int

const (
	RiskLow Risk = iota
	RiskMedium
	RiskHigh
)

// String names the tier for logs and tests.
func (r Risk) String() string {
	switch r {
	case RiskHigh:
		return "high"
	case RiskMedium:
		return "medium"
	}
	return "low"
}

// RiskFor rates one call in root. High is a dangerous command, a tool that
// runs outside yy's sandbox (MCP, skill scripts, browser_eval, installers,
// ssh, desktop input), or a shell call that writes outside the workspace.
// Medium is a file write or edit, a shell command inside the workspace, a
// network fetch or search, a subagent, or a memory/work-log write. Everything
// else is read-only and low.
func RiskFor(name, argsJSON, root string) Risk {
	n := strings.ToLower(strings.TrimSpace(name))
	if policy.IsDangerous(n, argsJSON) || externalTool(n) || n == "ssh" {
		return RiskHigh
	}
	if policy.ShellWritesOutside(n, argsJSON, root) || policy.InterpreterWrite(n, argsJSON) ||
		piiHits(name, argsJSON) {
		return RiskHigh
	}
	if policy.IsWriteTool(n) || policy.IsCommandTool(n) ||
		n == "fetch_url" || n == "web_search" || n == "research" || n == "fanout" ||
		n == "memory_write" || n == "memory_delete" || n == "worklog_write" {
		return RiskMedium
	}
	return RiskLow
}
