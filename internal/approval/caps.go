// Capability-level approval: every tool declares what it can do (read or
// write files, execute, reach the network, take screen pictures, touch
// credentials or yy's own metadata) and the mode decides per capability.
// The per-path rule table runs first for the file tools, so a path rule can
// refuse or ask before the capability default applies.
package approval

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"path/filepath"
	"runtime"
	"strings"

	"yy/internal/guard"
	"yy/internal/policy"
	"yy/internal/sandbox"
)

// Capability is one kind of side effect a tool call can have.
type Capability uint8

const (
	// CapFSRead reads files on this computer.
	CapFSRead Capability = 1 << iota
	// CapFSWrite creates, changes or deletes files on this computer.
	CapFSWrite
	// CapExec runs a command or script.
	CapExec
	// CapNet reaches the network.
	CapNet
	// CapScreen takes a screen picture or drives the screen, mouse and keyboard.
	CapScreen
	// CapCred reads credentials or changes authentication.
	CapCred
	// CapMeta changes yy's own metadata (config, hooks, approvals, rules).
	// No mode allows it, including unsafe.
	CapMeta
)

// Has reports whether c includes x.
func (c Capability) Has(x Capability) bool { return c&x != 0 }

// String names the capabilities in the order they are declared.
func (c Capability) String() string {
	var parts []string
	for _, it := range []struct {
		bit  Capability
		name string
	}{
		{CapFSRead, "fs.read"}, {CapFSWrite, "fs.write"}, {CapExec, "exec"},
		{CapNet, "net"}, {CapScreen, "screen"}, {CapCred, "cred"}, {CapMeta, "meta"},
	} {
		if c.Has(it.bit) {
			parts = append(parts, it.name)
		}
	}
	if len(parts) == 0 {
		return "none"
	}
	return strings.Join(parts, "|")
}

// ToolCaps is the capability set of one tool call. The arguments can narrow
// or widen a tool's capabilities: bash gains CapNet when the command reaches
// the network, and ssh_file reads or writes depending on op.
func ToolCaps(name, argsJSON string) Capability {
	n := strings.ToLower(strings.TrimSpace(name))
	switch {
	case n == "read_file" || n == "rg":
		return CapFSRead
	case n == "memory_read" || n == "memory_search" || n == "memory_list" ||
		n == "worklog_read" || n == "worklog_search":
		return CapFSRead
	case n == "memory_write" || n == "memory_delete" || n == "worklog_write":
		return CapFSWrite
	case n == "write_file" || n == "edit_file":
		return CapFSWrite
	case n == "bash" || n == "bash_async":
		c := CapExec
		if policy.ReachesNetwork(n, argsJSON) {
			c |= CapNet
		}
		return c
	case n == "fetch_url" || n == "web_search" || n == "browser_open" ||
		n == "browser_snapshot" || n == "browser_click" || n == "browser_type":
		return CapNet
	case n == "browser_screenshot":
		return CapScreen
	case n == "browser_eval":
		return CapExec | CapNet
	case n == "ssh":
		return CapExec | CapNet
	case n == "ssh_file":
		if strings.EqualFold(stringArg(argsJSON, "op"), "write") {
			return CapFSWrite | CapNet
		}
		return CapFSRead | CapNet
	case n == "run_skill_script" || n == "run_script":
		return CapExec
	case n == "skill_install" || n == "mcp_add":
		return CapFSWrite | CapExec
	case policy.IsDesktopTool(n):
		return CapScreen
	case strings.HasPrefix(n, "mcp__"):
		return CapExec | CapNet
	case n == "calculate" || n == "now" || n == "ask_user" || n == "request_tools" || n == "open_artifact" ||
		n == "search_chats" || n == "task_status" || n == "task_stop":
		// request_tools runs nothing itself: it lists or unlocks one MCP
		// group, and each of that group's tools asks on its own. search_chats
		// only scans transcripts. task_status reads and task_stop stops
		// background tasks the assistant itself started; none of them touch
		// files, run a new command or reach the network.
		return 0
	case n == "library_add":
		return CapFSWrite | CapNet
	case n == "library_search" || n == "library_open":
		return CapFSRead
	case n == "library_index":
		return CapFSWrite
	case n == "research", n == "fanout":
		// The subagent reads files and may reach the network, so the
		// stricter modes ask once for the whole call; inside, the subagents
		// only run read-only tools.
		return CapFSRead | CapNet
	}
	return 0
}

// DecideCall answers what to do with one tool call in mode m for a run whose
// workspace is ws. The order is fixed:
//
//  1. A red line refuses the call in every mode.
//  2. CapMeta refuses the call in every mode.
//  3. The path rules decide read/write tools: deny refuses, ask opens the
//     dialog (except in unsafe, which never prompts), and a rule the person
//     wrote that allows the path is honored.
//  4. Otherwise the call's capabilities against the mode decide: unsafe
//     allows, ask asks for writes, commands, network, screen and external
//     calls, and auto asks only for dangerous or external calls.
func DecideCall(m Mode, name, argsJSON string, ws sandbox.WorkspaceInfo) Decision {
	if p := policy.Explain(name, argsJSON); p != nil {
		return Decision{Verdict: Deny, Reason: p.Refusal()}
	}
	if blocked := guard.BlockedProgram(name, argsJSON); blocked != "" {
		return Decision{Verdict: Deny, Reason: programBlockedReason(blocked)}
	}
	if m != Unsafe && fetchURLSecrets(name, argsJSON) {
		return Decision{Verdict: Ask, Reason: fetchSecretsReason, Basis: BasisRule}
	}
	if d, ok := piiEgressAsk(m, name, argsJSON); ok {
		return d
	}
	if d, ok := guardListDecision(m, name, argsJSON); ok {
		return d
	}
	caps := ToolCaps(name, argsJSON)
	if caps.Has(CapMeta) {
		return Decision{Verdict: Deny, Reason: "this call would change yy's own metadata, which no mode allows"}
	}
	if m != Unsafe && MemoryGlobalWrite(name, argsJSON, ws.Project != "") {
		return Decision{Verdict: Ask, Reason: "this writes the global memory shared by every project", Basis: BasisRule}
	}
	if m != Unsafe && policy.IsShellCommandTool(name) {
		if policy.DesktopInputCommand(name, argsJSON) {
			return Decision{Verdict: Ask, Reason: "this command drives the desktop keyboard or mouse through Windows APIs; use the desktop_* tools so approval and the emergency stop apply", Basis: BasisRule}
		}
		if policy.InterpreterWrite(name, argsJSON) {
			reason := "this command writes files through an interpreter or an in-place edit, whose target path cannot be checked against the workspace"
			if ws.Mode == sandbox.WorkspaceWrite {
				return Decision{Verdict: Deny, Reason: reason + "; use the file tools or switch the sandbox mode"}
			}
			return Decision{Verdict: Ask, Reason: reason, Basis: BasisRule}
		}
		if ws.Root != "" && policy.ShellWritesOutside(name, argsJSON, ws.Root) {
			reason := "this command writes outside the workspace: " + ws.Root
			if ws.Mode == sandbox.WorkspaceWrite {
				return Decision{Verdict: Deny, Reason: reason}
			}
			return Decision{Verdict: Ask, Reason: reason, Basis: BasisRule}
		}
		if n := policy.BulkDeleteFiles(name, argsJSON, ws.Root); n >= policy.BulkDeleteThreshold {
			reason := fmt.Sprintf("this command deletes at least %d files; confirm before it runs (the turn's snapshot can still undo the change with /undo)", n)
			return Decision{Verdict: Ask, Reason: reason, Basis: BasisRule}
		}
	}
	if op, p, ok := pathCall(name, argsJSON); ok {
		// The path rules run even when the workspace root is empty: the
		// floor rules (hosts, keys, yy's own data) name absolute locations
		// and must hold without a root, and an unmatched write falls back to
		// ask/deny rather than silently allowing.
		d := sandbox.NewRuleset(ws.Root).DecideForMode(ws.Mode, op, p)
		switch d.Verdict {
		case sandbox.Deny:
			return Decision{Verdict: Deny, Reason: ruleReason(d)}
		case sandbox.Ask:
			if m == Unsafe {
				return Decision{Verdict: Allow}
			}
			if d.Source == "default" && m == Auto {
				// Auto asks only for dangerous calls; the capability
				// default below decides an unremarkable path.
				break
			}
			return Decision{Verdict: Ask, Reason: ruleReason(d), Basis: BasisRule}
		}
		if d.Verdict == sandbox.Allow {
			if d.Source == "user" {
				return Decision{Verdict: Allow}
			}
			// A read the path rules only allow by default (outside the
			// workspace) asks in the stricter modes.
			if caps.Has(CapFSRead) && d.Source == "default" && m == AskAll {
				return Decision{Verdict: Ask, Basis: BasisMode}
			}
		}
	}
	return DecideCaps(m, caps, name, argsJSON)
}

// programBlockedReason is the refusal for a program the blacklist blocks.
func programBlockedReason(program string) string {
	return "the program " + program + " is blocked by the program blacklist"
}

func ruleReason(d sandbox.Decision) string {
	reason := "sandbox rule " + d.RuleID
	if d.Reason != "" {
		reason += ": " + d.Reason
	}
	return reason
}

// DecideCaps applies the capability table for the mode. CapMeta is refused
// in every mode, including unsafe.
func DecideCaps(m Mode, caps Capability, name, argsJSON string) Decision {
	if m != Unsafe && fetchURLSecrets(name, argsJSON) {
		return Decision{Verdict: Ask, Reason: fetchSecretsReason, Basis: BasisRule}
	}
	if d, ok := piiEgressAsk(m, name, argsJSON); ok {
		return d
	}
	if caps.Has(CapMeta) {
		return Decision{Verdict: Deny, Reason: "this call would change yy's own metadata, which no mode allows"}
	}
	// Only the explicit global scope is caught here; DecideCall also catches
	// a memory write with no scope in a chat that has no project folder.
	if m != Unsafe && MemoryGlobalWrite(name, argsJSON, true) {
		return Decision{Verdict: Ask, Reason: "this writes the global memory shared by every project", Basis: BasisRule}
	}
	n := strings.ToLower(strings.TrimSpace(name))
	if m == Unsafe {
		return Decision{Verdict: Allow}
	}
	if policy.IsDangerous(n, argsJSON) || externalTool(n) {
		return Decision{Verdict: Ask, Basis: BasisRule}
	}
	if !RequiresApproval(n) && caps == 0 {
		return Decision{Verdict: Allow}
	}
	switch m {
	case AskAll:
		if RequiresApproval(n) || caps.Has(CapFSWrite|CapExec|CapNet|CapScreen|CapCred) || policy.ReachesNetwork(n, argsJSON) {
			return Decision{Verdict: Ask, Basis: BasisMode}
		}
		return Decision{Verdict: Allow}
	default: // Auto
		return Decision{Verdict: Allow}
	}
}

// pathCall returns the file operation a tool call does on a local path.
func pathCall(name, argsJSON string) (sandbox.Op, string, bool) {
	n := strings.ToLower(strings.TrimSpace(name))
	switch n {
	case "read_file", "rg":
		p := strings.TrimSpace(stringArg(argsJSON, "path"))
		if p == "" {
			return sandbox.OpRead, "", false
		}
		return sandbox.OpRead, p, true
	case "write_file", "edit_file":
		p := strings.TrimSpace(stringArg(argsJSON, "path"))
		if p == "" {
			return sandbox.OpWrite, "", false
		}
		return sandbox.OpWrite, p, true
	}
	return sandbox.OpRead, "", false
}

// PathRule is the user rule the approval dialog adds when the person chooses
// to always allow a file call: the absolute path of the file the call names
// (a relative path is inside the workspace folder root) and the operation it
// does. Only the file tools carry such a rule.
func PathRule(name, argsJSON, root string) (sandbox.Op, string, bool) {
	n := strings.ToLower(strings.TrimSpace(name))
	if n != "read_file" && n != "write_file" && n != "edit_file" {
		return sandbox.OpRead, "", false
	}
	op, p, ok := pathCall(n, argsJSON)
	if !ok || strings.TrimSpace(p) == "" {
		return op, "", false
	}
	if !filepath.IsAbs(p) && strings.TrimSpace(root) != "" {
		p = filepath.Join(root, p)
	}
	abs, err := filepath.Abs(p)
	if err != nil {
		return op, "", false
	}
	return op, filepath.ToSlash(abs), true
}

// CanAlwaysAllow reports whether the approval dialog offers to always allow a
// call: a red line or a dangerous call is never offered, a file call can add
// a path rule, and any other call with a remember key can become a standing
// allow.
func CanAlwaysAllow(name, argsJSON, root string) bool {
	if policy.Explain(name, argsJSON) != nil || policy.IsDangerous(name, argsJSON) ||
		policy.ShellWritesOutside(name, argsJSON, root) || policy.InterpreterWrite(name, argsJSON) ||
		piiHits(name, argsJSON) {
		return false
	}
	if _, _, ok := PathRule(name, argsJSON, root); ok {
		return true
	}
	return RememberKey(name, argsJSON) != ""
}

// decide answers for a call, using the workspace carried in ctx when the run
// put one there and falling back to the name-based mode rules otherwise.
func decide(ctx context.Context, m Mode, name, argsJSON string) Decision {
	if ws, ok := sandbox.WorkspaceFrom(ctx); ok {
		return DecideCall(m, name, argsJSON, ws)
	}
	return m.Decide(name, argsJSON)
}

// fetchURLSecrets reports whether a fetch_url call's URL looks like it
// carries a credential or points at a key file (token=, password=, .env,
// id_rsa, ...). Such a fetch asks in every mode but unsafe, even in auto:
// the URL itself would send the secret out and land in logs.
func fetchURLSecrets(name, argsJSON string) bool {
	n := strings.ToLower(strings.TrimSpace(name))
	if n != "fetch_url" && n != "library_add" {
		return false
	}
	return policy.MentionsSecrets(stringArg(argsJSON, "url"))
}

// fetchSecretsReason is the ask reason for a fetch_url whose URL mentions
// credentials.
const fetchSecretsReason = "the URL may carry a credential (token, password, key or .env path); confirm before fetching"

// MemoryGlobalWrite reports whether a memory tool call writes the global
// scope, which every project shares: the scope argument names "global", or
// it is empty and the chat has no project folder (so global is the default).
// Such a write asks in every mode, since it affects every later chat.
func MemoryGlobalWrite(name, argsJSON string, hasProject bool) bool {
	n := strings.ToLower(strings.TrimSpace(name))
	if n != "memory_write" && n != "memory_delete" {
		return false
	}
	switch strings.ToLower(strings.TrimSpace(stringArg(argsJSON, "scope"))) {
	case "global":
		return true
	case "project":
		return false
	}
	return !hasProject
}

// RememberKey is the call-level key "remember this call for this session"
// stores. A remembered key approves later calls with the same key and nothing
// wider: a bash command prefix, one file path, one host, one search query.
// An empty key means the call is never remembered.
func RememberKey(name, argsJSON string) string {
	n := strings.ToLower(strings.TrimSpace(name))
	if !Rememberable(n) {
		return ""
	}
	if piiHits(name, argsJSON) {
		// A call that would send personal data to a network target is never
		// remembered: its command or query holds the data itself, and a
		// remembered key would also store that text in the approval journal.
		return ""
	}
	switch n {
	case "bash", "bash_async":
		if policy.IsDangerous(n, argsJSON) || policy.InterpreterWrite(n, argsJSON) {
			return ""
		}
		cmd := strings.TrimSpace(stringArg(argsJSON, "command"))
		if cmd == "" {
			return ""
		}
		// Every command is remembered by its whole normalized command line,
		// not its first word: remembering "bash python" must not allow every
		// later python command, and remembering curl must not allow every
		// later curl to another host.
		return n + " " + normalizeSpace(cmd)
	case "write_file", "edit_file", "read_file":
		p := strings.TrimSpace(stringArg(argsJSON, "path"))
		if p == "" {
			return ""
		}
		p = filepath.ToSlash(filepath.Clean(p))
		if runtime.GOOS == "windows" {
			p = strings.ToLower(p)
		}
		return n + " " + p
	case "fetch_url", "browser_open":
		raw := strings.TrimSpace(stringArg(argsJSON, "url"))
		if raw == "" || fetchURLSecrets(name, argsJSON) {
			return ""
		}
		if u, err := url.Parse(raw); err == nil && u.Host != "" {
			return n + " " + strings.ToLower(u.Host)
		}
		return n + " " + raw
	case "web_search":
		q := normalizeSpace(stringArg(argsJSON, "query"))
		if q == "" {
			return ""
		}
		return n + " " + strings.ToLower(q)
	case "ssh":
		host := strings.TrimSpace(stringArg(argsJSON, "host"))
		if host == "" {
			return ""
		}
		return n + " " + strings.ToLower(host)
	case "browser_click":
		target := strings.TrimSpace(stringArg(argsJSON, "selector"))
		if target == "" {
			target = fmt.Sprintf("ref:%d", numArg(argsJSON, "ref"))
		}
		return n + " " + target
	case "browser_type":
		target := strings.TrimSpace(stringArg(argsJSON, "selector"))
		if target == "" {
			return ""
		}
		return n + " " + target
	case "browser_snapshot", "browser_screenshot":
		return n
	case "memory_write", "memory_delete":
		// Only an explicit project-scope write can be remembered; a global
		// write (or one with no scope, whose scope depends on the chat) is
		// never remembered or always allowed.
		if strings.ToLower(strings.TrimSpace(stringArg(argsJSON, "scope"))) != "project" {
			return ""
		}
		name := strings.ToLower(strings.TrimSpace(stringArg(argsJSON, "name")))
		if name == "" {
			return ""
		}
		return n + " " + name
	}
	return n
}

func normalizeSpace(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

// stringArg reads one string argument from a JSON object.
func stringArg(argsJSON, key string) string {
	var raw map[string]any
	if json.Unmarshal([]byte(argsJSON), &raw) != nil {
		return ""
	}
	s, _ := raw[key].(string)
	return s
}

// numArg reads one numeric argument from a JSON object.
func numArg(argsJSON, key string) int {
	var raw map[string]any
	if json.Unmarshal([]byte(argsJSON), &raw) != nil {
		return 0
	}
	if f, ok := raw[key].(float64); ok {
		return int(f)
	}
	return 0
}
