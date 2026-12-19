// Package hooks runs the person's lifecycle hooks: shell commands kept in
// the user's hooks.json file. A pre_bash hook that fails refuses the command
// and its stderr becomes the reason the model sees; a pre_tool hook that
// fails refuses the tool call the same way; the other hooks are best effort
// and never stop a turn. An optional matcher filters the tool hooks by tool
// name, so a post_tool hook can run only after the tools it names.
package hooks

import (
	"context"
	"strconv"
	"strings"
	"time"

	"yy/internal/tools"
)

// The hook events.
const (
	EventSessionStart = "on_session_start"
	EventPreBash      = "pre_bash"
	EventPreTool      = "pre_tool"
	EventPostTool     = "post_tool"
	EventPostBash     = "post_bash"
	EventPreCompact   = "pre_compact"
	EventPostTurn     = "post_turn"
)

// DefaultTimeout bounds one hook run.
const DefaultTimeout = 30 * time.Second

// ResultSummaryChars bounds the tool result text a post_tool hook sees in
// YY_TOOL_RESULT, so a large result never overflows the environment block.
const ResultSummaryChars = 2000

// Config is the hooks section of the user's hooks.json file.
type Config struct {
	OnSessionStart string `json:"on_session_start,omitempty"`
	PreBash        string `json:"pre_bash,omitempty"`
	PreTool        string `json:"pre_tool,omitempty"`
	PostTool       string `json:"post_tool,omitempty"`
	PostBash       string `json:"post_bash,omitempty"`
	PreCompact     string `json:"pre_compact,omitempty"`
	PostTurn       string `json:"post_turn,omitempty"`
	// Matcher filters the pre_tool and post_tool hooks by tool name: empty
	// or "*" matches every tool, a trailing "*" matches a prefix (so
	// "mcp__*" matches the MCP tools), and anything else must be the exact
	// tool name. A tool that does not match starts no hook process.
	Matcher string `json:"matcher,omitempty"`
	// TimeoutSeconds bounds one hook run; zero means DefaultTimeout.
	TimeoutSeconds int `json:"timeout_seconds,omitempty"`
}

// Empty reports whether no hook is configured.
func (c Config) Empty() bool {
	return strings.TrimSpace(c.OnSessionStart) == "" && strings.TrimSpace(c.PreBash) == "" &&
		strings.TrimSpace(c.PreTool) == "" && strings.TrimSpace(c.PostTool) == "" &&
		strings.TrimSpace(c.PostBash) == "" && strings.TrimSpace(c.PreCompact) == "" &&
		strings.TrimSpace(c.PostTurn) == ""
}

// MatchesTool reports whether the matcher lets a tool hook run for the named
// tool.
func (c Config) MatchesTool(tool string) bool {
	m := strings.TrimSpace(c.Matcher)
	if m == "" || m == "*" {
		return true
	}
	if strings.HasSuffix(m, "*") {
		return strings.HasPrefix(tool, strings.TrimSuffix(m, "*"))
	}
	return tool == m
}

// timeout returns the bound for one hook run: the runner's own timeout wins,
// then the configured timeout_seconds, then DefaultTimeout.
func (c Config) timeout(override time.Duration) time.Duration {
	if override > 0 {
		return override
	}
	if c.TimeoutSeconds > 0 {
		return time.Duration(c.TimeoutSeconds) * time.Second
	}
	return DefaultTimeout
}

// command returns the command configured for an event.
func (c Config) command(event string) string {
	switch event {
	case EventSessionStart:
		return strings.TrimSpace(c.OnSessionStart)
	case EventPreBash:
		return strings.TrimSpace(c.PreBash)
	case EventPreTool:
		return strings.TrimSpace(c.PreTool)
	case EventPostTool:
		return strings.TrimSpace(c.PostTool)
	case EventPostBash:
		return strings.TrimSpace(c.PostBash)
	case EventPreCompact:
		return strings.TrimSpace(c.PreCompact)
	case EventPostTurn:
		return strings.TrimSpace(c.PostTurn)
	}
	return ""
}

// Runner runs hooks through a shell.
type Runner struct {
	Config Config
	// Shell is the interpreter; empty finds one.
	Shell tools.Shell
	// Timeout bounds each hook; zero means DefaultTimeout.
	Timeout time.Duration
	// Env is added to every hook run.
	Env []string
	// BlockProgram, when set, is the runtime program blacklist check every
	// hook command's child processes go through, the same one bash and the
	// skill runner use: a non-empty return value names a blocked program
	// and stops that process.
	BlockProgram func(exePath string) string
	// OnRun, when set, is called after every hook run with the event, the
	// command that ran and how it ended, so the caller can audit it. The
	// command is handed over for hashing only: never log it as it is, since
	// a hook may carry a secret.
	OnRun func(event, command string, o Outcome)
	// Sandbox, when set, runs the hook command behind the OS-level sandbox
	// (the same one bash uses): the hook's folder and a per-command temp
	// folder are the only writable places. The caller sets it from the
	// workspace's sandbox mode.
	Sandbox bool
	// BlockNetwork is passed through to the shell call together with
	// Sandbox (a proxy-based soft block, see tools.ShellRun).
	BlockNetwork bool
}

// Outcome is what one hook run did.
type Outcome struct {
	Ran    bool
	Code   int
	Stdout string
	Stderr string
	// TimedOut is true when the hook was stopped at its timeout.
	TimedOut bool
	// Blocked names the programs the runtime program blacklist stopped
	// while the hook ran, without repeats.
	Blocked []string
	// Err is a hook that could not be started or was cancelled.
	Err error
}

// Enabled reports whether an event has a hook command.
func (r Runner) Enabled(event string) bool {
	return r.Config.command(event) != ""
}

// Run runs one event's hook in dir. A missing hook is a no-op. Errors and
// non-zero exits are reported in the Outcome, never as a panic.
func (r Runner) Run(ctx context.Context, event, dir string, extraEnv ...string) Outcome {
	cmd := r.Config.command(event)
	if cmd == "" {
		return Outcome{}
	}
	out := r.run(ctx, cmd, event, dir, extraEnv...)
	if r.OnRun != nil {
		r.OnRun(event, cmd, out)
	}
	return out
}

// run executes one hook command and reports how it ended.
func (r Runner) run(ctx context.Context, cmd, event, dir string, extraEnv ...string) Outcome {
	sh := r.Shell
	if sh.Path == "" {
		found, err := tools.FindShell("")
		if err != nil {
			return Outcome{Ran: true, Err: err}
		}
		sh = found
	}
	timeout := r.Config.timeout(r.Timeout)
	env := []string{"YY_HOOK=" + event}
	env = append(env, r.Env...)
	env = append(env, extraEnv...)
	res, err := sh.Exec(ctx, tools.ShellRun{
		Command:      cmd,
		Dir:          dir,
		Timeout:      timeout,
		MaxChars:     4000,
		Env:          env,
		BlockProgram: r.BlockProgram,
		Sandbox:      r.Sandbox,
		BlockNetwork: r.BlockNetwork,
	})
	if err != nil {
		return Outcome{Ran: true, Err: err}
	}
	return Outcome{
		Ran:      true,
		Code:     res.Code,
		Stdout:   res.Stdout,
		Stderr:   res.Stderr,
		TimedOut: res.TimedOut,
		Blocked:  res.Blocked,
	}
}

// PreBash runs the pre_bash hook before a shell command. When the hook fails,
// times out or exits non-zero, blocked is true and refusal is the text to
// hand back to the model: the hook's stderr, or stdout when stderr is empty.
func (r Runner) PreBash(ctx context.Context, dir, command string) (refusal string, blocked bool) {
	if !r.Enabled(EventPreBash) {
		return "", false
	}
	return refusalFor(EventPreBash, r.Run(ctx, EventPreBash, dir, "YY_BASH_COMMAND="+command))
}

// PreTool runs the pre_tool hook before any tool call. The tool's name is in
// YY_TOOL and its arguments JSON in YY_TOOL_ARGS. A failing hook refuses the
// call with the same rules as pre_bash. A tool that does not match the
// configured matcher starts no hook.
func (r Runner) PreTool(ctx context.Context, dir, tool, args string) (refusal string, blocked bool) {
	if !r.Enabled(EventPreTool) || !r.Config.MatchesTool(tool) {
		return "", false
	}
	return refusalFor(EventPreTool, r.Run(ctx, EventPreTool, dir, "YY_TOOL="+tool, "YY_TOOL_ARGS="+args))
}

// PostTool runs the post_tool hook after a tool call. It is observe-only: a
// failing or timed-out hook never changes the tool's result. The tool's name
// is in YY_TOOL, its arguments JSON in YY_TOOL_ARGS, a bounded summary of
// the result in YY_TOOL_RESULT and "1"/"0" in YY_TOOL_OK. A tool that does
// not match the configured matcher starts no hook.
func (r Runner) PostTool(ctx context.Context, dir, tool, args, result string, ok bool) {
	if !r.Enabled(EventPostTool) || !r.Config.MatchesTool(tool) {
		return
	}
	okText := "0"
	if ok {
		okText = "1"
	}
	_ = r.Run(ctx, EventPostTool, dir,
		"YY_TOOL="+tool, "YY_TOOL_ARGS="+args,
		"YY_TOOL_RESULT="+SummarizeResult(result), "YY_TOOL_OK="+okText)
}

// SummarizeResult trims a tool result to the bounded text a post_tool hook
// sees in YY_TOOL_RESULT.
func SummarizeResult(result string) string {
	s := strings.TrimSpace(result)
	if r := []rune(s); len(r) > ResultSummaryChars {
		return string(r[:ResultSummaryChars]) + "…[truncated]"
	}
	return s
}

// refusalFor turns one blocking hook run into the refusal the model sees.
func refusalFor(event string, out Outcome) (refusal string, blocked bool) {
	if out.Err != nil {
		return "the " + event + " hook could not run: " + out.Err.Error(), true
	}
	if out.TimedOut {
		return "the " + event + " hook timed out", true
	}
	if len(out.Blocked) > 0 {
		return "the program blacklist stopped: " + strings.Join(out.Blocked, ", "), true
	}
	if out.Code == 0 {
		return "", false
	}
	reason := strings.TrimSpace(out.Stderr)
	if reason == "" {
		reason = strings.TrimSpace(out.Stdout)
	}
	if reason == "" {
		reason = "the hook exited with code " + strconv.Itoa(out.Code)
	}
	return reason, true
}

// Fire runs a best-effort hook: a missing hook is skipped and a failure is
// ignored, so the session goes on.
func (r Runner) Fire(ctx context.Context, event, dir string, extraEnv ...string) {
	if !r.Enabled(event) {
		return
	}
	_ = r.Run(ctx, event, dir, extraEnv...)
}
