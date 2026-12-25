package remote

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"yy/internal/guard"
	"yy/internal/policy"
	"yy/internal/tools"
)

// DirectBashApprover asks the desktop and the initiating phone for a direct
// remote yy_bash call. The app host implements it with the same dual-ended
// approval dialog as a remote turn; without it the phone-only approval event
// is used and timeout or silence refuses.
type DirectBashApprover interface {
	ApproveDirectBash(ctx context.Context, io TurnIO, command string) (bool, error)
}

// runRemoteBash approves one direct yy_bash call and runs it under the OS
// sandbox rooted at the remote workspace.
func (s *Server) runRemoteBash(ctx context.Context, deviceID, command string, timeoutS int) (string, error) {
	if !HasScope(s.liveScopes(deviceID), ScopeWrite) {
		return "", ErrForbidden
	}
	command = strings.TrimSpace(command)
	if command == "" {
		return "", errors.New("the command is empty")
	}
	if len(command) > 32*1024 {
		return "", errors.New("command is too long")
	}
	argsJSON, _ := json.Marshal(map[string]string{"command": command})
	if p := policy.Explain("bash", string(argsJSON)); p != nil {
		s.audit("remote.bash_refused", "device "+deviceID+" red line "+p.Code)
		return "", errors.New(p.Refusal())
	}
	if host := policy.PlaintextHTTP("bash", string(argsJSON)); host != "" {
		return "", fmt.Errorf("plain http is not allowed for %s; use https", host)
	}
	if policy.ShellWritesOutside("bash", string(argsJSON), s.opts.Workspace) {
		return "", errors.New("this command writes outside the remote workspace")
	}
	turnID := "mcp_bash_" + randomHex(6)
	io := &turnIO{s: s, turn: turnID, device: deviceID}
	label := policy.RedactPII(command)
	if r := []rune(label); len(r) > 200 {
		label = string(r[:200]) + "…"
	}
	req := ApprovalRequest{Tool: "yy_bash", Summary: label, Impact: "Run a shell command inside the remote workspace sandbox"}
	allow := false
	if approver, ok := s.opts.Host.(DirectBashApprover); ok {
		got, err := approver.ApproveDirectBash(ctx, io, command)
		if err != nil {
			return "", err
		}
		allow = got
	} else {
		got, answered := io.AskApproval(ctx, req)
		allow = got && answered
	}
	if !allow {
		s.audit("remote.bash_refused", "device "+deviceID+" approval denied")
		return "", errors.New("remote bash was not approved")
	}
	// Scope or device may have been revoked while the approval dialog waited.
	if !HasScope(s.liveScopes(deviceID), ScopeWrite) {
		return "", ErrForbidden
	}
	sh, err := tools.FindShell("")
	if err != nil {
		return "", err
	}
	timeout := tools.TimeoutFromSeconds(timeoutS)
	res, err := sh.Exec(ctx, tools.ShellRun{
		Command:      command,
		Dir:          s.opts.Workspace,
		Timeout:      timeout,
		MaxChars:     tools.DefaultOutputMaxChars,
		Sandbox:      true,
		BlockProgram: guard.ProgramBlocker(),
	})
	if err != nil {
		return "", err
	}
	for _, program := range res.Blocked {
		s.audit("remote.bash_blocked", "device "+deviceID+" program "+program)
	}
	return tools.FormatShellResult(res, timeout, tools.DefaultOutputMaxChars), nil
}
