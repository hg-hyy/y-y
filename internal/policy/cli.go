package policy

import "strings"

// externalCLIPrograms are the external command-line tools whose bash commands
// yy checks. They can write a database, drive a browser or the desktop, so
// their read-only forms run freely and their sensitive forms ask or are
// refused. Ordinary commands are not affected.
var externalCLIPrograms = map[string]bool{
	"dbx":            true,
	"playwright-cli": true,
	"agent-desktop":  true,
}

// cliVerdict is what yy does with one external CLI invocation.
type cliVerdict int

const (
	cliAllow cliVerdict = iota
	cliAsk
	cliRefuse
)

// cliCall is one invocation of an external CLI found in a shell command.
type cliCall struct {
	program string
	args    []string
}

// explainCLI returns the prohibition when a shell command calls an external
// CLI in a way yy never allows, and nil otherwise.
func explainCLI(name, argsJSON string) *Prohibition {
	for _, c := range externalCLICalls(name, argsJSON) {
		if p := c.refusal(); p != nil {
			return p
		}
	}
	return nil
}

// externalCLINeedsApproval reports whether a shell command calls an external
// CLI in a form that must ask the user: writing a database, driving a browser
// or the desktop, installing, deleting. Ordinary commands and read-only CLI
// forms return false.
func externalCLINeedsApproval(name, argsJSON string) bool {
	for _, c := range externalCLICalls(name, argsJSON) {
		if c.verdict() != cliAllow {
			return true
		}
	}
	return false
}

// verdict classifies one invocation.
func (c cliCall) verdict() cliVerdict {
	if hasCLIFlag(c.args, "--help") || hasCLIFlag(c.args, "-h") {
		return cliAllow
	}
	switch c.program {
	case "dbx":
		return dbxVerdict(c.args)
	case "playwright-cli":
		return playwrightVerdict(c.args)
	case "agent-desktop":
		return agentDesktopVerdict(c.args)
	}
	return cliAsk
}

// refusal returns the prohibition for a refused invocation, and nil for any
// other verdict.
func (c cliCall) refusal() *Prohibition {
	if c.verdict() != cliRefuse {
		return nil
	}
	if c.program == "dbx" && hasCLIFlag(c.args, "--allow-dangerous-sql") {
		return &Prohibition{
			Code:        "DBX_DANGEROUS_SQL",
			Reason:      "dbx 的 --allow-dangerous-sql 会关掉它自己的 SQL 安全检查（可执行 DROP/ALTER 等破坏性语句），绕过 yy 的审批，无论谁批准都不能在 yy 里执行。",
			Alternative: "只跑普通查询（去掉 --allow-dangerous-sql）；确需危险 SQL 请用户自己在数据库工具里执行。",
		}
	}
	return &Prohibition{
		Code:        "EXTERNAL_CLI_RED_LINE",
		Reason:      "这条外挂 CLI 命令会绕过 yy 的红线，无论谁批准都不能执行。",
		Alternative: "改用对应的内置工具，或请用户自己在终端里执行。",
	}
}

// dbxVerdict classifies dbx: doctor/capabilities/connections list/schema
// list/describe/context/agent status and plain reads run; queries with
// --allow-writes, agent setup, open and unknown subcommands ask;
// --allow-dangerous-sql is refused.
func dbxVerdict(args []string) cliVerdict {
	if hasCLIFlag(args, "--allow-dangerous-sql") {
		return cliRefuse
	}
	sub, rest := cliSubcommand(args)
	switch sub {
	case "", "version", "help", "doctor", "capabilities", "context":
		return cliAllow
	case "connections", "connection":
		if s, _ := cliSubcommand(rest); s == "" || s == "list" {
			return cliAllow
		}
		return cliAsk
	case "schema":
		if s, _ := cliSubcommand(rest); s == "" || s == "list" || s == "describe" {
			return cliAllow
		}
		return cliAsk
	case "query":
		if hasCLIFlag(args, "--allow-writes") {
			return cliAsk
		}
		return cliAllow
	case "agent":
		if s, _ := cliSubcommand(rest); s == "status" {
			return cliAllow
		}
		return cliAsk
	}
	return cliAsk
}

// playwrightVerdict classifies playwright-cli: snapshot/screenshot/console/
// network/list/status run; open/click/type/eval/upload/install/attach and the
// other page-changing or state-changing subcommands ask.
func playwrightVerdict(args []string) cliVerdict {
	sub, _ := cliSubcommand(args)
	switch sub {
	case "", "help", "version", "status", "snapshot", "screenshot", "console", "network", "list", "tab-list", "tabs":
		return cliAllow
	case "open", "goto", "navigate", "attach", "state-load", "state-save", "eval", "run-code", "route",
		"click", "dblclick", "type", "fill", "press", "keydown", "keyup", "hover", "drag", "drop",
		"select", "check", "uncheck", "upload", "file-upload", "close", "close-all", "install", "install-browser":
		return cliAsk
	}
	return cliAsk
}

// agentDesktopVerdict classifies agent-desktop: its CLI has no read-only
// switch, so only version/status/permissions run and every action asks.
func agentDesktopVerdict(args []string) cliVerdict {
	sub, _ := cliSubcommand(args)
	switch sub {
	case "", "help", "version", "status", "permissions":
		return cliAllow
	}
	return cliAsk
}

// externalCLICalls lists the invocations of known external CLIs in a shell
// call, including those inside a shell wrapper (powershell -Command, cmd /c,
// bash -c). It is a heuristic over the command text, like CommandPrograms.
func externalCLICalls(name, argsJSON string) []cliCall {
	if !IsShellCommandTool(name) {
		return nil
	}
	return externalCLICallsIn(commandText(argsJSON), 0)
}

func externalCLICallsIn(text string, depth int) []cliCall {
	if depth > maxProgramDepth || strings.TrimSpace(text) == "" {
		return nil
	}
	var out []cliCall
	for _, seg := range shellSegments(text) {
		words := segmentWords(seg)
		i := 0
		for i < len(words) && (isEnvAssignment(words[i]) || isPrefixProgram(shellBase(words[i])) ||
			strings.HasPrefix(words[i], "-") || shellCommandFlag(words[i])) {
			i++
		}
		if i >= len(words) {
			continue
		}
		program := shellBase(words[i])
		if isShellWrapper(program) {
			for j := i + 1; j < len(words); j++ {
				if shellCommandFlag(words[j]) {
					out = append(out, externalCLICallsIn(strings.Join(words[j+1:], " "), depth+1)...)
					break
				}
			}
			continue
		}
		if externalCLIPrograms[program] {
			out = append(out, cliCall{program: program, args: words[i+1:]})
		}
	}
	return out
}

// cliSubcommand returns the first non-flag word of an external CLI call and
// the words after it.
func cliSubcommand(args []string) (sub string, rest []string) {
	for i, a := range args {
		if a == "" || strings.HasPrefix(a, "-") {
			continue
		}
		return strings.ToLower(a), args[i+1:]
	}
	return "", nil
}

// hasCLIFlag reports whether flag appears as a standalone option or with an
// =value suffix.
func hasCLIFlag(args []string, flag string) bool {
	for _, a := range args {
		if a == flag || strings.HasPrefix(a, flag+"=") {
			return true
		}
	}
	return false
}
