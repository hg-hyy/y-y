package approval

import (
	"context"
	"encoding/json"
	"net/url"
	"strings"

	"github.com/microsoft/agent-framework-go/agent"
	"github.com/microsoft/agent-framework-go/agent/harness/toolapproval"

	"yy/internal/guard"
	"yy/internal/mcp"
	"yy/internal/policy"
)

// Verdict is what the policy and the mode say about one tool call.
type Verdict int

const (
	// Allow runs the call without asking.
	Allow Verdict = iota
	// Ask shows the approval dialog; the user decides.
	Ask
	// Deny refuses the call without asking: a red line, or the user said no.
	Deny
)

// Decision is the verdict on one call, with the refusal reason when denied.
type Decision struct {
	Verdict Verdict
	Reason  string
}

// Decide answers what to do with one tool call in mode m.
//
// The red line is checked first and does not depend on m: no mode, including
// unsafe, and no user answer, may let a prohibited call run.
func (m Mode) Decide(name, argsJSON string) Decision {
	if p := policy.Explain(name, argsJSON); p != nil {
		return Decision{Verdict: Deny, Reason: p.Refusal()}
	}
	if blocked := guard.BlockedProgram(name, argsJSON); blocked != "" {
		return Decision{Verdict: Deny, Reason: programBlockedReason(blocked)}
	}
	if m != Unsafe && fetchURLSecrets(name, argsJSON) {
		return Decision{Verdict: Ask, Reason: fetchSecretsReason}
	}
	if d, ok := piiEgressAsk(m, name, argsJSON); ok {
		return d
	}
	if d, ok := guardListDecision(m, name, argsJSON); ok {
		return d
	}
	n := strings.ToLower(strings.TrimSpace(name))
	if n == "memory_write" || n == "memory_delete" || n == "worklog_write" {
		// A memory or work-log write follows the capability table: a global
		// memory write asks in every mode but unsafe, a project write and a
		// work-log entry follow their file-write capability. With no
		// workspace in ctx the chat may have a project, so only an explicit
		// global scope is caught here.
		return DecideCaps(m, ToolCaps(n, argsJSON), n, argsJSON)
	}
	switch m {
	case Unsafe:
		return Decision{Verdict: Allow}
	case AskAll:
		if RequiresApproval(n) || policy.IsDangerous(n, argsJSON) || externalTool(n) {
			return Decision{Verdict: Ask}
		}
		return Decision{Verdict: Allow}
	default: // Auto
		if policy.IsDangerous(n, argsJSON) || externalTool(n) {
			return Decision{Verdict: Ask}
		}
		return Decision{Verdict: Allow}
	}
}

// RequiresApproval reports whether a tool is wrapped so that every call goes
// through the approval flow (and the mode rules decide whether to ask).
// Read-only local tools (read_file, calculate, load_skill, read_skill_resource)
// are not wrapped.
func RequiresApproval(name string) bool {
	n := strings.ToLower(strings.TrimSpace(name))
	return policy.IsCommandTool(n) || policy.IsWriteTool(n) || n == "fetch_url" || n == "web_search" ||
		n == "research" || n == "fanout" || policy.IsBrowserTool(n) || externalTool(n)
}

// externalTool reports whether name runs code yy's own sandbox and red lines
// do not cover: a mounted MCP tool (mcp__<server>__<tool>), a skill's script
// runner, browser_eval, which runs arbitrary JavaScript in the page with the
// person's sessions on that site, the two installers (skill_install and
// mcp_add), which write into the person's .yy folder outside the file sandbox
// and make instructions or a command part of later chats, ssh_file, which
// reads and writes files on a remote host outside the local sandbox, per-turn
// snapshots and /undo, request_tools, which unlocks an MCP server's tools for
// the turn (those still ask on their own), or the desktop_* tools, which
// drive this computer's screen, mouse and keyboard outside the workspace
// sandbox. Every mode but unsafe asks before running them.
func externalTool(n string) bool {
	return strings.HasPrefix(n, "mcp__") || n == "run_skill_script" || n == "run_script" || n == "browser_eval" ||
		n == "skill_install" || n == "mcp_add" || n == "ssh_file" || n == "request_tools" || policy.IsDesktopTool(n)
}

// Answer is what the user answered in the approval dialog.
type Answer int

const (
	AnswerAllow Answer = iota
	AnswerDeny
	AnswerCancel
	AnswerExpire
)

// Reasons sent back to the model with a rejected tool call. They are distinct
// on purpose: "the user said no", "the user closed the dialog" and "nobody
// answered in time" are different events, and the journal should say which.
const (
	ReasonDenied      = "the user denied this tool call"
	ReasonCancel      = "the user dismissed the approval dialog without answering"
	ReasonExpire      = "the approval request expired after 10 minutes without an answer"
	ReasonUnsupported = "the approval request did not name a function call"
	ReasonUnbound     = "the approval could not be bound to this call, so the call was not run"
)

// Reason is the rejection reason for an answer. It is empty for AnswerAllow.
func (a Answer) Reason() string {
	switch a {
	case AnswerAllow:
		return ""
	case AnswerCancel:
		return ReasonCancel
	case AnswerExpire:
		return ReasonExpire
	default:
		return ReasonDenied
	}
}

// Call is one tool call that the approval layer is deciding or asking about.
// Reason, when set on an Ask, says why the call needs the person's answer
// (for example the sandbox rule that asks about this path).
type Call struct {
	CallID    string
	Name      string
	Arguments string
	Reason    string
}

// callIDKey carries the ID of the call a tool is running for.
type callIDKey struct{}

// WithCallID returns ctx carrying the ID of the tool call being invoked, so a
// tool that reports something back to the window, as ask_user does with its
// answer, can find its own step.
func WithCallID(ctx context.Context, id string) context.Context {
	if id == "" {
		return ctx
	}
	return context.WithValue(ctx, callIDKey{}, id)
}

// CallIDFromContext returns the call ID Guard attached to ctx, or "".
func CallIDFromContext(ctx context.Context) string {
	id, _ := ctx.Value(callIDKey{}).(string)
	return id
}

func (c Call) args() map[string]string {
	var raw map[string]any
	if json.Unmarshal([]byte(c.Arguments), &raw) != nil {
		return nil
	}
	out := make(map[string]string, len(raw))
	for k, v := range raw {
		if s, ok := v.(string); ok {
			out[k] = s
		}
	}
	return out
}

// num returns a numeric argument, or 0 when it is missing or not a number.
func (c Call) num(key string) int {
	var raw map[string]any
	if json.Unmarshal([]byte(c.Arguments), &raw) != nil {
		return 0
	}
	if f, ok := raw[key].(float64); ok {
		return int(f)
	}
	return 0
}

// Label is the one-line call shown in the approval dialog; pii.go wraps it
// with PII redaction.
func (c Call) label() string {
	args := c.args()
	if server, tool, ok := mcp.ParseToolName(c.Name); ok {
		// Only the server and tool names: the arguments can hold passwords or
		// commands, and the label is written to the audit trail and
		// approvals.json.
		return "mcp " + oneLine(server, 60) + " " + oneLine(tool, 100)
	}
	if policy.IsDesktopTool(c.Name) {
		return desktopLabel(c)
	}
	switch c.Name {
	case "bash", "bash_async":
		if cmd := oneLine(args["command"], 100); cmd != "" {
			return c.Name + " " + cmd
		}
	case "fetch_url":
		if raw := args["url"]; raw != "" {
			if u, err := url.Parse(raw); err == nil && u.Host != "" {
				return "fetch_url " + u.Host
			}
			return "fetch_url " + oneLine(raw, 100)
		}
	case "web_search":
		if q := oneLine(args["query"], 100); q != "" {
			return "web_search " + q
		}
	case "browser_open":
		if raw := args["url"]; raw != "" {
			if u, err := url.Parse(raw); err == nil && u.Host != "" {
				return "browser_open " + u.Host
			}
			return "browser_open " + oneLine(raw, 100)
		}
	case "browser_snapshot", "browser_screenshot":
		return c.Name
	case "browser_click":
		if t := browserTarget(args, c.num("ref")); t != "" {
			return "browser_click " + t
		}
	case "browser_type":
		// The typed text can be a password: name the target, not the text.
		if t := browserTarget(args, c.num("ref")); t != "" {
			return "browser_type " + t
		}
		return "browser_type"
	case "browser_eval":
		if s := oneLine(args["script"], 100); s != "" {
			return "browser_eval " + s
		}
	case "run_script":
		return scriptLabel(args)
	case "ssh":
		if host := args["host"]; host != "" {
			label := "ssh " + oneLine(host, 80)
			if cmd := oneLine(args["command"], 100); cmd != "" {
				label += " " + cmd
			}
			return label
		}
	case "ssh_file":
		label := "ssh_file"
		if op := oneLine(args["op"], 20); op != "" {
			label += " " + op
		}
		if host := oneLine(args["host"], 60); host != "" {
			label += " " + host
		}
		if p := oneLine(args["path"], 100); p != "" {
			label += " " + p
		}
		if label != "ssh_file" {
			return label
		}
	case "read_file", "write_file", "edit_file", "open_artifact":
		if p := args["path"]; p != "" {
			return c.Name + " " + oneLine(p, 100)
		}
	case "calculate":
		if e := args["expression"]; e != "" {
			return "calculate " + oneLine(e, 100)
		}
	case "run_skill_script":
		if s := args["scriptName"]; s != "" {
			if k := args["skillName"]; k != "" {
				return "run_skill_script " + oneLine(k, 60) + " " + oneLine(s, 100)
			}
			return "run_skill_script " + oneLine(s, 100)
		}
	case "skill_install":
		if n := oneLine(args["name"], 80); n != "" {
			return "skill_install " + n
		}
		return "skill_install"
	case "mcp_add":
		if n := oneLine(args["name"], 80); n != "" {
			label := "mcp_add " + n
			if cmd := oneLine(args["command"], 100); cmd != "" {
				return label + " " + cmd
			}
			if u := args["url"]; u != "" {
				return label + " " + oneLine(u, 100)
			}
			return label
		}
	case "research":
		// The question stays out of the label: it is stored in the audit trail
		// and approvals.json, and may quote private text. Detail shows it in
		// the dialog.
		return "research"
	case "fanout":
		// Like research: the questions stay out of the label; fanoutDetail
		// shows the count and the first question in the dialog.
		return "fanout"
	case "request_tools":
		if g := oneLine(args["group"], 80); g != "" {
			return "request_tools " + g
		}
		return "request_tools"
	case "memory_read", "memory_write", "memory_delete", "memory_search", "memory_list":
		return memoryLabel(c.Name, args)
	case "worklog_write", "worklog_search", "worklog_read":
		return worklogLabel(c.Name, args)
	}
	if a := oneLine(c.Arguments, 100); a != "" {
		return c.Name + " " + a
	}
	return c.Name
}

// Detail is the sentence under the call in the approval dialog: what the tool
// is about to do; pii.go wraps it with PII redaction.
func (c Call) detail() string {
	args := c.args()
	if server, tool, ok := mcp.ParseToolName(c.Name); ok {
		if tool == mcp.GatewayCallTool {
			// The call gateway names the real tool in its arguments; say which
			// one it will run.
			if inner := strings.TrimSpace(args["tool"]); inner != "" {
				return "Calls the MCP tool " + oneLine(inner, 100) + " on server " + oneLine(server, 100) + "."
			}
		}
		return "Calls the MCP tool " + oneLine(tool, 100) + " on server " + oneLine(server, 100) + "."
	}
	if policy.IsDesktopTool(c.Name) {
		return desktopDetail(c)
	}
	switch c.Name {
	case "bash":
		if cmd := args["command"]; cmd != "" {
			return "Runs: " + oneLine(cmd, 200)
		}
		return "Runs a shell command on this computer."
	case "bash_async":
		if cmd := args["command"]; cmd != "" {
			return "Runs in the background: " + oneLine(cmd, 200)
		}
		return "Runs a shell command in the background on this computer."
	case "fetch_url":
		return "Reads the page or file at that address through the network."
	case "web_search":
		if q := args["query"]; q != "" {
			return "Searches the web for: " + oneLine(q, 200)
		}
		return "Searches the web."
	case "browser_open":
		if raw := args["url"]; raw != "" {
			return "Opens " + oneLine(raw, 200) + " in the right-panel browser."
		}
		return "Opens a page in the right-panel browser."
	case "browser_snapshot", "browser_screenshot":
		return "Reads the page or takes a picture of it in the right-panel browser."
	case "browser_click":
		if t := browserTarget(args, c.num("ref")); t != "" {
			return "Clicks " + oneLine(t, 120) + " in the right-panel browser."
		}
		return "Clicks an element in the right-panel browser."
	case "browser_type":
		if text := oneLine(args["text"], 120); text != "" {
			return "Types " + text + " into a field in the right-panel browser."
		}
		return "Types into a field in the right-panel browser."
	case "browser_eval":
		if s := oneLine(args["script"], 200); s != "" {
			return "Runs this JavaScript in the right-panel browser: " + s
		}
		return "Runs JavaScript in the page shown in the right-panel browser."
	case "run_script":
		return scriptDetail(args)
	case "ssh":
		host := args["host"]
		if host == "" {
			host = "a remote host"
		}
		if cmd := args["command"]; cmd != "" {
			return "Runs this command on " + oneLine(host, 120) + " over SSH: " + oneLine(cmd, 200)
		}
		return "Runs a command on " + oneLine(host, 120) + " over SSH."
	case "ssh_file":
		host := args["host"]
		if host == "" {
			host = "a remote host"
		}
		p := oneLine(args["path"], 200)
		switch strings.ToLower(strings.TrimSpace(args["op"])) {
		case "write":
			if p != "" {
				return "Writes " + p + " on " + oneLine(host, 120) + " over SFTP, replacing its content."
			}
			return "Writes a file on " + oneLine(host, 120) + " over SFTP."
		case "list":
			if p != "" {
				return "Lists the folder " + p + " on " + oneLine(host, 120) + " over SFTP."
			}
			return "Lists a folder on " + oneLine(host, 120) + " over SFTP."
		default:
			if p != "" {
				return "Reads " + p + " on " + oneLine(host, 120) + " over SFTP."
			}
			return "Reads a file on " + oneLine(host, 120) + " over SFTP."
		}
	case "now":
		return "Reads the current date and time on this computer."
	case "write_file":
		if p := args["path"]; p != "" {
			return "Writes " + oneLine(p, 200) + "."
		}
		return "Writes a file on this computer."
	case "edit_file":
		if p := args["path"]; p != "" {
			return "Edits " + oneLine(p, 200) + "."
		}
		return "Edits a file on this computer."
	case "read_file":
		if p := args["path"]; p != "" {
			return "Reads " + oneLine(p, 200) + "."
		}
		return "Reads a file on this computer."
	case "open_artifact":
		if p := args["path"]; p != "" {
			return "Shows " + oneLine(p, 200) + " in the side panel."
		}
		return "Shows a file in the side panel."
	case "calculate":
		if e := args["expression"]; e != "" {
			return "Evaluates " + oneLine(e, 200) + " on this computer."
		}
	case "run_skill_script":
		if s := args["scriptName"]; s != "" {
			return "Runs the skill's script " + oneLine(s, 200) + " on this computer."
		}
		return "Runs a skill's script on this computer."
	case "skill_install":
		name := oneLine(args["name"], 80)
		if name == "" {
			name = "a new skill"
		}
		return "Installs the skill " + name + " as SKILL.md in the user's skills folder, so later chats list it."
	case "mcp_add":
		name := oneLine(args["name"], 80)
		if name == "" {
			name = "a new server"
		}
		if cmd := oneLine(args["command"], 200); cmd != "" {
			return "Adds the MCP server " + name + " to config.json; it runs: " + cmd + " (its tools can run with your account in later chats)."
		}
		if u := args["url"]; u != "" {
			return "Adds the MCP server " + name + " to config.json at " + oneLine(u, 200) + "."
		}
		return "Adds an MCP server to config.json."
	case "research":
		if q := oneLine(args["question"], 200); q != "" {
			return "Runs a read-only research subagent in its own context to answer: " + q +
				". It may read files, search the workspace, read memory or search the web, and returns a report; it cannot write files, run commands or ask you."
		}
		return "Runs a read-only research subagent in its own context: it may read files, search the workspace, read memory or search the web, and returns a report; it cannot write files, run commands or ask you."
	case "fanout":
		return fanoutDetail(c)
	case "request_tools":
		if g := oneLine(args["group"], 80); g != "" {
			return "Unlocks the MCP server group " + g + " for this turn so its tools can be called by name; each of its tools still asks before it runs."
		}
		return "Lists the configured MCP tool groups; nothing runs."
	case "memory_read", "memory_search", "memory_list", "memory_write", "memory_delete":
		return memoryDetail(args)
	case "worklog_write", "worklog_search", "worklog_read":
		return worklogDetail(c.Name)
	}
	return "Runs the tool on this computer."
}

// AutoRule turns the mode into an auto-approval rule for toolapproval. It only
// ever approves calls the mode allows; Ask and Deny both return false so the
// request is surfaced to the Bridge, which asks the user or refuses a red line.
func AutoRule(mode func() Mode) toolapproval.AutoApprovalRule {
	return func(ctx context.Context, c *toolapproval.ToolAutoApprovalRuleContext) (bool, error) {
		if c == nil || c.FunctionCall == nil {
			return false, nil
		}
		m := Auto
		if mode != nil {
			m = mode()
		}
		m = ModeFor(ctx, m)
		return decide(ctx, m, c.FunctionCall.Name, c.FunctionCall.Arguments).Verdict == Allow, nil
	}
}

// ClassifyFunc decides whether a tool call may run without asking the user.
type ClassifyFunc func(ctx context.Context, name, argsJSON string) bool

// ClassifierRule is an auto-approval rule that asks a classifier about calls
// the mode would not auto-approve. Red lines are never offered to the
// classifier and Always mode never uses it. A false result, or a classifier
// that fails, falls back to the approval dialog: fail-closed.
func ClassifierRule(mode func() Mode, classify ClassifyFunc) toolapproval.AutoApprovalRule {
	return func(ctx context.Context, c *toolapproval.ToolAutoApprovalRuleContext) (bool, error) {
		if classify == nil || c == nil || c.FunctionCall == nil {
			return false, nil
		}
		m := Auto
		if mode != nil {
			m = mode()
		}
		if m == AskAll || NoAuto(ctx) {
			return false, nil
		}
		name, args := c.FunctionCall.Name, c.FunctionCall.Arguments
		if policy.Explain(name, args) != nil || piiHits(name, args) {
			return false, nil
		}
		return classify(ctx, name, args), nil
	}
}

// ToolApproval is the framework approval middleware: requests for tools that
// require approval are auto-approved when the mode allows, and surfaced to the
// caller otherwise. Extra rules, such as a classifier, run after the mode's
// own rule.
func ToolApproval(mode func() Mode, extra ...toolapproval.AutoApprovalRule) agent.Middleware {
	rules := []toolapproval.AutoApprovalRule{AutoRule(mode)}
	rules = append(rules, extra...)
	return toolapproval.New(toolapproval.Config{
		AutoApprovalRules: rules,
	})
}
