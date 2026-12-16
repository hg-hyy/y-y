package approval

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"

	"github.com/microsoft/agent-framework-go/agent"
	"github.com/microsoft/agent-framework-go/agent/harness/toolapproval"
	"github.com/microsoft/agent-framework-go/message"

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
	n := strings.ToLower(strings.TrimSpace(name))
	switch m {
	case Unsafe:
		return Decision{Verdict: Allow}
	case Always:
		if RequiresApproval(n) {
			return Decision{Verdict: Ask}
		}
		return Decision{Verdict: Allow}
	case Network:
		if policy.ReachesNetwork(n, argsJSON) || policy.IsDangerous(n, argsJSON) || externalTool(n) {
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
		policy.IsBrowserTool(n) || externalTool(n)
}

// externalTool reports whether name runs code yy's own sandbox and red lines
// do not cover: a mounted MCP tool (mcp__<server>__<tool>), a skill's script
// runner, browser_eval, which runs arbitrary JavaScript in the page with the
// person's sessions on that site, the two installers (skill_install and
// mcp_add), which write into the person's .yy folder outside the file sandbox
// and make instructions or a command part of later chats, or ssh_file, which
// reads and writes files on a remote host outside the local sandbox, per-turn
// snapshots and /undo. Every mode but unsafe asks before running them.
func externalTool(n string) bool {
	return strings.HasPrefix(n, "mcp__") || n == "run_skill_script" || n == "browser_eval" ||
		n == "skill_install" || n == "mcp_add" || n == "ssh_file"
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
type Call struct {
	CallID    string
	Name      string
	Arguments string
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

// browserTarget names the element a browser_click or browser_type call acts
// on: its CSS selector, or its snapshot ref as #N.
func browserTarget(args map[string]string, ref int) string {
	if s := oneLine(args["selector"], 80); s != "" {
		return s
	}
	if ref > 0 {
		return fmt.Sprintf("#%d", ref)
	}
	return ""
}

// Label is the one-line call shown in the approval dialog, such as
// "bash rm -rf build" or "fetch_url example.com".
func (c Call) Label() string {
	args := c.args()
	if server, tool, ok := mcp.ParseToolName(c.Name); ok {
		label := "mcp " + oneLine(server, 60) + " " + oneLine(tool, 100)
		if a := oneLine(c.Arguments, 100); a != "" && a != "{}" && a != "null" {
			label += " " + a
		}
		return label
	}
	switch c.Name {
	case "bash":
		if cmd := oneLine(args["command"], 100); cmd != "" {
			return "bash " + cmd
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
	case "browser_snapshot":
		return "browser_snapshot"
	case "browser_click":
		if t := browserTarget(args, c.num("ref")); t != "" {
			return "browser_click " + t
		}
	case "browser_type":
		if text := oneLine(args["text"], 80); text != "" {
			return "browser_type " + text
		}
	case "browser_eval":
		if s := oneLine(args["script"], 100); s != "" {
			return "browser_eval " + s
		}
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
	case "read_file", "write_file", "edit_file":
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
	}
	if a := oneLine(c.Arguments, 100); a != "" {
		return c.Name + " " + a
	}
	return c.Name
}

// Detail is the sentence under the call in the approval dialog: what the tool
// is about to do.
func (c Call) Detail() string {
	args := c.args()
	if server, tool, ok := mcp.ParseToolName(c.Name); ok {
		return "Calls the MCP tool " + oneLine(tool, 100) + " on server " + oneLine(server, 100) + "."
	}
	switch c.Name {
	case "bash":
		if cmd := args["command"]; cmd != "" {
			return "Runs: " + oneLine(cmd, 200)
		}
		return "Runs a shell command on this computer."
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
	case "browser_snapshot":
		return "Reads the page in the right-panel browser."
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
	}
	return "Runs the tool on this computer."
}

func oneLine(s string, max int) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > max {
		return string(r[:max]) + "…"
	}
	return s
}

// AutoRule turns the mode into an auto-approval rule for toolapproval. It only
// ever approves calls the mode allows; Ask and Deny both return false so the
// request is surfaced to the Bridge, which asks the user or refuses a red line.
func AutoRule(mode func() Mode) toolapproval.AutoApprovalRule {
	return func(_ context.Context, c *toolapproval.ToolAutoApprovalRuleContext) (bool, error) {
		if c == nil || c.FunctionCall == nil {
			return false, nil
		}
		m := Auto
		if mode != nil {
			m = mode()
		}
		return m.Decide(c.FunctionCall.Name, c.FunctionCall.Arguments).Verdict == Allow, nil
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
		if m == Always {
			return false, nil
		}
		name, args := c.FunctionCall.Name, c.FunctionCall.Arguments
		if policy.Explain(name, args) != nil {
			return false, nil
		}
		return classify(ctx, name, args), nil
	}
}

// ToolAllowedRule is an auto-approval rule that approves a tool name the
// person chose to remember for the session. The guard still refuses red lines
// before a tool runs, whatever this rule answers. Dynamic execution surfaces
// are never remembered (see Rememberable), so a remembered name cannot become
// standing approval for arbitrary scripts or MCP calls.
func ToolAllowedRule(allowed func(name string) bool) toolapproval.AutoApprovalRule {
	return func(_ context.Context, c *toolapproval.ToolAutoApprovalRuleContext) (bool, error) {
		if allowed == nil || c == nil || c.FunctionCall == nil {
			return false, nil
		}
		if !Rememberable(c.FunctionCall.Name) {
			return false, nil
		}
		return allowed(c.FunctionCall.Name), nil
	}
}

// Rememberable reports whether "remember this tool for this session" applies
// to a tool. Fixed tools may be remembered; dynamic execution surfaces - MCP
// tools, skill scripts, browser_eval and the installer tools - always ask, so
// remembering one cannot silently approve arbitrary later code or config
// changes. ssh_file is never remembered either: its remote writes sit outside
// the sandbox, snapshots and /undo, and the host can change on every call.
func Rememberable(name string) bool {
	n := strings.ToLower(strings.TrimSpace(name))
	if n == "" || strings.HasPrefix(n, "mcp__") {
		return false
	}
	switch n {
	case "run_skill_script", "browser_eval", "skill_install", "mcp_add", "ssh_file":
		return false
	}
	return true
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

// GuardConfig configures the function guard.
type GuardConfig struct {
	// OnInvoke, when set, is called just before a permitted tool executes. It
	// lets the UI show a step for calls that were auto-approved and therefore
	// never surfaced as an approval request.
	OnInvoke func(ctx context.Context, call Call)
	// OnRefusal, when set, is called when a red line refuses a call, so the
	// refusal can be written to the audit trail.
	OnRefusal func(ctx context.Context, call Call, reason *policy.Prohibition)
}

// Guard is the second line of defense: a function middleware that refuses a
// prohibited call before the tool runs, even if it somehow got past the
// approval flow. It returns the refusal as the tool's result string so the
// model sees why, and the tool is never invoked.
func Guard(cfg GuardConfig) agent.Middleware {
	return agent.Hooks{Function: func(next func(context.Context) (any, error), ctx context.Context, inv *agent.FunctionInvocationContext) (any, error) {
		if inv == nil || inv.Function == nil {
			return next(ctx)
		}
		name := inv.Function.Name()
		if p := policy.Explain(name, inv.Arguments); p != nil {
			if cfg.OnRefusal != nil {
				cfg.OnRefusal(ctx, Call{CallID: inv.CallID, Name: name, Arguments: inv.Arguments}, p)
			}
			return p.Refusal(), nil
		}
		if cfg.OnInvoke != nil {
			cfg.OnInvoke(ctx, Call{CallID: inv.CallID, Name: name, Arguments: inv.Arguments})
		}
		return next(WithCallID(ctx, inv.CallID))
	}}
}

// Bridge drives an agent run through the tool-approval flow: it runs the
// agent, and whenever a tool-approval request surfaces it decides it (refusing
// red lines, asking the user when the mode says so), sends the answer back with
// a follow-up run, and repeats until the agent has no more requests.
type Bridge struct {
	// Mode is read on each request, so switching mode takes effect at once.
	Mode func() Mode
	// Ask shows the approval dialog and waits for the user's answer. When nil,
	// an Ask decision is denied.
	Ask func(ctx context.Context, call Call) Answer
}

// maxApprovalRounds bounds how many approval round-trips one user turn may
// make, so a model that keeps calling approval-required tools cannot loop
// forever.
const maxApprovalRounds = 200

// Run executes the agent and answers its approval requests. onUpdate, when set,
// receives every streamed update (including the approval requests and tool
// results) as they arrive.
func (b *Bridge) Run(ctx context.Context, ag *agent.Agent, opts []agent.Option, messages []*message.Message, onUpdate func(*agent.ResponseUpdate)) error {
	pending := messages
	for round := 0; round < maxApprovalRounds; round++ {
		var requests []*message.ToolApprovalRequestContent
		for update, err := range ag.Run(ctx, pending, opts...) {
			if err != nil {
				return err
			}
			if update == nil {
				continue
			}
			for _, content := range update.Contents {
				if req, ok := content.(*message.ToolApprovalRequestContent); ok && req != nil {
					requests = append(requests, req)
				}
			}
			if onUpdate != nil {
				onUpdate(update)
			}
		}
		if len(requests) == 0 {
			return nil
		}
		responses := make([]message.Content, 0, len(requests))
		for _, req := range requests {
			if resp := b.Respond(ctx, req); resp != nil {
				responses = append(responses, resp)
			}
		}
		pending = []*message.Message{message.New(responses...)}
	}
	return fmt.Errorf("approval: more than %d approval rounds in one turn; stopping", maxApprovalRounds)
}

// Respond decides one surfaced approval request and builds the response the
// framework sends back: a red line is refused without asking, an Ask decision
// goes to the user, and anything else is approved.
func (b *Bridge) Respond(ctx context.Context, req *message.ToolApprovalRequestContent) *message.ToolApprovalResponseContent {
	if req == nil {
		return nil
	}
	fc, ok := req.ToolCall.(*message.FunctionCallContent)
	if !ok || fc == nil {
		return req.CreateResponse(false, ReasonUnsupported)
	}
	call := Call{CallID: fc.CallID, Name: fc.Name, Arguments: fc.Arguments}
	mode := Auto
	if b.Mode != nil {
		mode = b.Mode()
	}
	switch d := mode.Decide(call.Name, call.Arguments); d.Verdict {
	case Deny:
		return req.CreateResponse(false, d.Reason)
	case Ask:
		answer := AnswerDeny
		if b.Ask != nil {
			answer = b.Ask(ctx, call)
		}
		if answer == AnswerAllow {
			return req.CreateResponse(true, "")
		}
		return req.CreateResponse(false, answer.Reason())
	default:
		return req.CreateResponse(true, "")
	}
}
