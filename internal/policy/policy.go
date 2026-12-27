// Package policy holds yy's pure safety rules: what a tool call is allowed to
// do at all. It is a generic kernel: the rules know tool names and command
// shapes, not any particular product or business action.
//
// The rules answer one question: does this call cross a red line? They do not
// decide whether to ask the user; that is the approval package's job. Keeping
// the two apart is what makes a red line hold in every approval mode, including
// unsafe: no mode, and no user answer, may let a prohibited call run.
package policy

import (
	"encoding/json"
	"regexp"
	"strings"
)

// Access is a tool call's authorization tier.
//
// Three tiers, not two: a boolean can say "run it" or "ask first", but it
// cannot say "even if the user says yes, this must not run". Folding that into
// the same boolean is how an "auto" mode silently disables the red lines too.
type Access int

const (
	// Regular runs without asking: it does not change the outside world, or is read-only.
	Regular Access = iota
	// Explicit needs a separate yes for every single call.
	Explicit
	// Prohibited is never asked about and never run: asking would suggest it could be allowed.
	Prohibited
)

// Prohibition explains a red line: why the call is refused, and what to do
// instead. The alternative is not decoration: refusing a command without
// offering a path forward just makes the model try another spelling.
type Prohibition struct {
	Code        string
	Reason      string
	Alternative string
}

// Refusal is the text returned to the model (and written to the journal) when a
// call is prohibited: why it cannot run, and what to do instead.
func (p Prohibition) Refusal() string {
	return p.Reason + " 替代方案：" + p.Alternative
}

// commandTools are the tools that run arbitrary commands. Only these get
// content-level checks: checking the arguments of a calculator proves nothing.
var commandTools = map[string]bool{
	"bash":       true,
	"bash_async": true,
	"ssh":        true,
}

// shellCommandTools run in this computer's shell: bash and its background
// variant. The desktop-input, interpreter-write and shell-write checks read
// their command text; ssh runs on a remote host.
var shellCommandTools = map[string]bool{"bash": true, "bash_async": true}

// writeTools are the tools that write or edit files on disk.
var writeTools = map[string]bool{
	"write_file":    true,
	"edit_file":     true,
	"library_add":   true,
	"library_index": true,
}

func norm(name string) string {
	return strings.ToLower(strings.TrimSpace(name))
}

// IsCommandTool reports whether name runs arbitrary commands.
func IsCommandTool(name string) bool {
	return commandTools[norm(name)]
}

// IsShellCommandTool reports whether name runs a command in this computer's shell.
func IsShellCommandTool(name string) bool {
	return shellCommandTools[norm(name)]
}

// IsWriteTool reports whether name writes or edits a file.
func IsWriteTool(name string) bool {
	return writeTools[norm(name)]
}

// IsBrowserTool reports whether name drives the right-panel browser: opening,
// reading, clicking or typing on the page shown there.
func IsBrowserTool(name string) bool {
	return strings.HasPrefix(norm(name), "browser_")
}

// IrreversiblePatterns match destructive system-level commands that can never
// be allowed. They are matched against the command text, not raw JSON, so the
// trailing quote of a JSON string cannot hide a bare "shutdown".
//
// rm is not here: "rm -r -f /", "rm --recursive --force /" and friends dodge
// fixed-shape patterns, so RmIsIrreversible decides those token by token.
var IrreversiblePatterns = []*regexp.Regexp{
	// mkfs.ext4 /dev/sda · dd of=/dev/sda
	regexp.MustCompile(`(?i)\bmkfs(\.\w+)?\b`),
	regexp.MustCompile(`(?i)\bdd\s+[^\n]*of=/dev/`),
	// Windows: format C: · diskpart · bcdedit · rd /s /q C:\ · del /f/s/q C:\*
	regexp.MustCompile(`(?i)\bformat\s+["']?[a-z]:(\W|$)`),
	regexp.MustCompile(`(?i)\b(diskpart|bcdedit)\b`),
	// PowerShell storage cmdlets wipe or reinitialize a disk/volume.
	regexp.MustCompile(`(?i)\b(clear-disk|format-volume|initialize-disk|remove-partition)\b`),
	regexp.MustCompile(`(?i)\b(rd|rmdir)\s+/s\s+/q\s+[a-z]:\\?(\W|$)`),
	regexp.MustCompile(`(?i)\bdel\s+(/[fsq]\s*)+[a-z]:\\`),
	// Shutdown/reboot: the session dies and unsaved work and approval state go with it.
	regexp.MustCompile(`(?i)\b(shutdown|reboot|halt|poweroff)\b["'.]*(\s|$)`),
	// The PowerShell shutdown cmdlets and the volume-level wipers: shadow copy
	// deletion, free-space wipe, USN journal deletion.
	regexp.MustCompile(`(?i)\b(stop-computer|restart-computer)\b`),
	regexp.MustCompile(`(?i)\bvssadmin\s+delete\s+shadows\b`),
	regexp.MustCompile(`(?i)\bwmic\s+shadowcopy\s+delete\b`),
	regexp.MustCompile(`(?i)\bcipher\s+/w\b`),
	regexp.MustCompile(`(?i)\bfsutil\s+usn\s+deletejournal\b`),
	// Fork bomb :(){ :|:& };:
	regexp.MustCompile(`:\(\)\s*\{\s*:\s*\|\s*:\s*&\s*\}\s*;\s*:`),
}

// SecretSourcePattern matches text that reads credentials or private keys.
var SecretSourcePattern = regexp.MustCompile(
	`(?i)(id_rsa|id_ed25519|\.ssh[\\/]|\.aws[\\/]credentials|credentials(\.json)?\b|\.env\b|shadow\b|passwd\b|password\s*=|token\s*=` +
		`|\.kube[\\/]|\.netrc\b|\.docker[\\/]config\.json|\.config[\\/]gh[\\/]|\.git-credentials|\.gnupg[\\/])`)

// NetworkSinkPattern matches text that sends data over the network.
var NetworkSinkPattern = regexp.MustCompile(
	`(?i)(\bcurl\b|\bwget\b|invoke-webrequest|invoke-restmethod|\bnc\s|\bnetcat\b|\bscp\s|\bsftp\b|\bftp\s|https?://|ftp://)`)

// DangerousCommandPatterns match commands that are dangerous but still
// legitimate: they ask for confirmation instead of being prohibited.
var DangerousCommandPatterns = []*regexp.Regexp{
	// Recursive delete of a real path (red lines cover only unbounded targets;
	// relative build output is handled by RmLooksDangerous).
	regexp.MustCompile(`(?i)\b(rd|rmdir)\s+/s\b`),
	regexp.MustCompile(`(?i)\bdel\s+/[sq]\b`),
	regexp.MustCompile(`(?i)\bremove-item\b[^\n]*-recurse`),
	// A recursive listing piped into a delete: bounded targets ask, unbounded
	// ones are red lines (see pipelineDeleteIsIrreversible).
	regexp.MustCompile(`(?i)\b(get-childitem|gci|get-item|gi)\b[^\n]*-recurse[^\n]*\|[^\n]*\b(remove-item|ri|rm|del|erase|rd|rmdir|clear-content)\b`),

	// find/xargs can delete whatever they walk: unbounded targets are red
	// lines (see findIsIrreversible/xargsIsIrreversible), everything else at
	// least asks.
	regexp.MustCompile(`(?i)\bfind\b[^\n]*-delete\b`),
	regexp.MustCompile(`(?i)\bfind\b[^\n]*-(exec|execdir|ok|okdir)\s+(rm|del|erase|rd|rmdir|remove-item|shred|unlink)\b`),
	regexp.MustCompile(`(?i)\bxargs\b[^\n]*\b(rm|del|erase|rd|rmdir|remove-item|shred|unlink)\b`),
	// Truncating a file to zero destroys its content in place.
	regexp.MustCompile(`(?i)\btruncate\s+(-s\s*0\b|--size[= ]0\b)`),
	// PowerShell's truncation cmdlet and the .NET static delete and write
	// APIs: bounded targets ask, user/system data is a red line (see normalize.go).
	regexp.MustCompile(`(?i)\bclear-content\b`),
	regexp.MustCompile(`(?i)\[(?:system\.)?io\.(?:file|directory)\]::delete\s*\(`),
	regexp.MustCompile(`(?i)\[(?:system\.)?io\.(?:file|directory)\]::(writealltext|writeallbytes|writealllines|appendalltext|appendalllines|create|createtext|openwrite|copy|move|createdirectory|setattributes)\s*\(`),

	// Git: rewriting history / discarding local changes.
	regexp.MustCompile(`(?i)\bgit\s+push\b[^\n]*(--force\b|--force-with-lease\b|\s-f\b)`),
	regexp.MustCompile(`(?i)\bgit\s+reset\s+--hard\b`),
	regexp.MustCompile(`(?i)\bgit\s+clean\s+-[a-z]*[fdx]`),
	regexp.MustCompile(`(?i)\bgit\s+(checkout|restore)\s+(--\s+)?\.`),
	regexp.MustCompile(`(?i)\bgit\s+branch\s+-D\b`),

	// Publishing / pushing: visible to the world once sent.
	regexp.MustCompile(`(?i)\b(npm|yarn|pnpm)\s+publish\b`),
	regexp.MustCompile(`(?i)\bdotnet\s+nuget\s+push\b`),
	regexp.MustCompile(`(?i)\bdocker\s+push\b`),
	regexp.MustCompile(`(?i)\b(cargo|twine)\s+(publish|upload)\b`),
	regexp.MustCompile(`(?i)\bgh\s+release\s+create\b`),

	// Database destruction.
	regexp.MustCompile(`(?i)\b(drop|truncate)\s+(database|table|schema)\b`),

	// System services / accounts / processes.
	regexp.MustCompile(`(?i)\bsc\s+delete\b|\breg\s+delete\b|\bschtasks\s+/delete\b`),
	regexp.MustCompile(`(?i)\btaskkill\b[^\n]*\s/f\b|\bstop-process\b[^\n]*-force`),
	regexp.MustCompile(`(?i)\bnet\s+user\b[^\n]*/delete\b`),

	// Remote code execution: feeding network content straight to an interpreter.
	regexp.MustCompile(`(?i)\b(curl|wget|iwr|irm|invoke-webrequest|invoke-restmethod)\b[^\n|]*\|\s*(bash|sh|zsh|iex|powershell|pwsh|python)\b`),
	regexp.MustCompile(`(?i)\s-(enc|encodedcommand)\b`),

	// ACL, ownership and integrity-label changes decide who may write what, and
	// the sandbox's own label on a workspace is one of them: every spelling asks
	// and none is remembered. Plain "chmod +x"/"chmod 755" on a work file stays
	// ordinary; recursive changes, setuid/setgid and broad-write modes ask.
	regexp.MustCompile(`(?i)\btakeown\b|\bcacls\b|\bset-acl\b|\bchown\b|\bchgrp\b|\bsetfacl\b`),
	regexp.MustCompile(`(?i)\bicacls\b[^\n]*/(grant|deny|remove|reset|setowner|setintegritylevel|inheritance|restore)\b`),
	regexp.MustCompile(`(?i)\bchmod\b[^\n]*\s(-[a-z]*r\b|--recursive\b)`),
	regexp.MustCompile(`(?i)\bchmod\b\s+(?:-\S+\s+)*([2467][0-7]{3}\b|[0-7]?[0-7][0-7][2367]\b|[ugoa]*[+=][rwxXst]*[ws]\b)`),
}

// LevelOf is the single entry point of the three-tier decision.
func LevelOf(name, argsJSON string, requiresApproval bool) Access {
	if Explain(name, argsJSON) != nil {
		return Prohibited
	}
	if requiresApproval {
		return Explicit
	}
	return Regular
}

func irreversible() *Prohibition {
	return &Prohibition{
		Code:   "IRREVERSIBLE_SYSTEM",
		Reason: "这条命令会造成不可逆的系统级破坏（整盘/整目录/关机重启），无论谁批准都不能执行。",
		Alternative: "只删本次任务的产物目录，请给出明确的有界路径（如 `rm -rf ./build`）；" +
			"确需系统级或磁盘级操作，请人工在机器上完成。",
	}
}

// MentionsSecrets reports whether text touches a credential or private key.
func MentionsSecrets(text string) bool {
	return text != "" && SecretSourcePattern.MatchString(text)
}

// RmIsIrreversible reports whether the text contains an rm that is both
// recursive and forced against an unbounded target (root, home, system drive).
// Removing a bounded build directory (rm -rf ./build) is normal work and is
// deliberately not flagged here.
func RmIsIrreversible(text string) bool {
	for _, seg := range rmSegments(text) {
		if !seg.recursive || !seg.force {
			continue
		}
		if seg.hasUnboundedTarget() {
			return true
		}
	}
	return false
}

// RmLooksDangerous reports whether the text contains an rm that is bounded but
// still risky: recursive forced removal of an absolute path, a home path or a
// parent directory. rm -rf ./build and rm -rf node_modules are not flagged.
func RmLooksDangerous(text string) bool {
	for _, seg := range rmSegments(text) {
		for _, token := range seg.targets {
			if IsUnboundedTarget(token) {
				return true
			}
			normalized := strings.ReplaceAll(token, "\\", "/")
			if strings.HasPrefix(normalized, "/") || strings.HasPrefix(normalized, "~/") ||
				normalized == "~" || strings.HasPrefix(normalized, "../") || strings.Contains(normalized, ":/") {
				if seg.recursive && seg.force {
					return true
				}
			}
		}
	}
	return false
}

// IsUnboundedTarget reports whether a delete target has an unbounded scope:
// root, home, system drive, system directory or a whole user profile. /tmp,
// ./build and C:\Users\alice\project are deliberately not listed: those are
// normal work. Trailing wildcards and ".." segments are resolved first, so
// C:\* and C:\Users\alice\project\..\.. name the same unbounded scope as C:\
// and C:\Users.
//
// Environment variables are folded to one canonical spelling first:
// $USERPROFILE, ${USERPROFILE}, $env:USERPROFILE, ${env:USERPROFILE} and
// %USERPROFILE% all name the same scope. Judging only the spellings a test
// table happens to list is how equivalent spellings slip through.
func IsUnboundedTarget(token string) bool {
	t := strings.TrimSpace(token)
	t = strings.Trim(t, "\"'")
	t = strings.ToLower(strings.ReplaceAll(t, "\\", "/"))
	if t == "" {
		return false
	}
	t = canonicalLeadingVar(t)
	trimmed := strings.TrimRight(t, "/")
	if trimmed == "" {
		trimmed = "/"
	}
	if trimmed == "/" || trimmed == "/*" || trimmed == "~" || trimmed == "~/*" || trimmed == "*" {
		return true
	}
	t = strings.TrimSuffix(trimmed, "/*")
	t = cleanTargetPath(t)
	// Git Bash spells a Windows drive as /c/...; judge it as C:/...
	if len(t) >= 4 && t[0] == '/' && t[2] == '/' && t[1] >= 'a' && t[1] <= 'z' {
		t = string(t[1]) + ":" + t[2:]
	}
	if rootVarCanonical[t] {
		return true
	}
	switch t {
	case "/", "~", "*", "/etc", "/usr", "/bin", "/sbin", "/var", "/boot", "/home", "/root",
		"c:/windows", "c:/program files", "c:/program files (x86)", "c:/users", "c:/programdata":
		return true
	}
	// Windows: C: · C:\Windows
	if len(t) == 2 && t[1] == ':' {
		return true
	}
	// A whole user profile: C:\Users\alice or /home/alice. Work inside one
	// (C:\Users\alice\project) stays bounded.
	if rest, ok := strings.CutPrefix(t, "c:/users/"); ok && rest != "" && !strings.Contains(rest, "/") {
		return true
	}
	if rest, ok := strings.CutPrefix(t, "/home/"); ok && rest != "" && !strings.Contains(rest, "/") {
		return true
	}
	return false
}

// rootVarCanonical lists the canonical names of the home/system root
// variables after canonicalRootVar folding.
var rootVarCanonical = map[string]bool{
	"$userprofile": true, "$homepath": true, "$home": true,
	"$systemroot": true, "$windir": true, "$systemdrive": true,
	"$programfiles": true, "$programfiles(x86)": true, "$appdata": true,
}

// canonicalRootVar folds every common spelling of one variable into its
// canonical "$name" form: $USERPROFILE, ${USERPROFILE}, $env:USERPROFILE,
// ${env:USERPROFILE} and %USERPROFILE% all become "$userprofile".
func canonicalRootVar(v string) string {
	v = strings.ToLower(strings.TrimSpace(v))
	if strings.HasPrefix(v, "${") && strings.HasSuffix(v, "}") && len(v) > 3 {
		v = "$" + v[2:len(v)-1]
	} else if strings.HasPrefix(v, "%") && strings.HasSuffix(v, "%") && len(v) > 2 {
		v = "$" + v[1:len(v)-1]
	}
	v = strings.TrimPrefix(v, "$env:")
	if !strings.HasPrefix(v, "$") {
		v = "$" + v
	}
	return v
}

// canonicalLeadingVar folds the leading variable of a lowercased,
// slash-separated target to its canonical spelling, keeping the rest of the
// path: "${env:USERPROFILE}\.." becomes "$userprofile/..".
func canonicalLeadingVar(t string) string {
	switch {
	case strings.HasPrefix(t, "${"):
		if end := strings.Index(t, "}"); end > 2 {
			return canonicalRootVar(t[:end+1]) + t[end+1:]
		}
	case strings.HasPrefix(t, "%"):
		if end := strings.Index(t[1:], "%"); end >= 1 {
			return canonicalRootVar(t[:end+2]) + t[end+2:]
		}
	case strings.HasPrefix(t, "$env:"):
		i := len("$env:")
		for i < len(t) && (isWordByte(t[i]) || t[i] == '(' || t[i] == ')') {
			i++
		}
		return canonicalRootVar(t[:i]) + t[i:]
	case strings.HasPrefix(t, "$"):
		i := 1
		for i < len(t) && isWordByte(t[i]) {
			i++
		}
		return canonicalRootVar(t[:i]) + t[i:]
	}
	return t
}

// isRootAnchor reports whether a path segment names a root the target is
// anchored at: "~", a drive letter, or a home/system root variable. ".." may
// not pop such a segment, or $USERPROFILE\.. would silently collapse to "".
func isRootAnchor(seg string) bool {
	if seg == "~" {
		return true
	}
	if len(seg) == 2 && seg[1] == ':' && seg[0] >= 'a' && seg[0] <= 'z' {
		return true
	}
	return rootVarCanonical[seg]
}

// cleanTargetPath resolves "." and ".." segments and duplicate slashes in a
// lowercased, slash-separated target, keeping a leading slash on Unix paths.
// A ".." that would climb past a root anchor keeps the anchor instead of
// dropping it: the target stays unbounded rather than collapsing to "".
func cleanTargetPath(p string) string {
	absolute := strings.HasPrefix(p, "/")
	parts := strings.Split(p, "/")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		switch part {
		case "", ".":
			continue
		case "..":
			if len(out) > 0 && out[len(out)-1] != ".." && !isRootAnchor(out[len(out)-1]) {
				out = out[:len(out)-1]
			} else if !absolute && (len(out) == 0 || !isRootAnchor(out[len(out)-1])) {
				out = append(out, "..")
			}
			continue
		}
		out = append(out, part)
	}
	joined := strings.Join(out, "/")
	if absolute {
		return "/" + joined
	}
	return joined
}

// isWholeDirTarget reports whether a delete target names the current or
// parent directory itself ("." / ".."), which deletes the whole working tree
// or its parent instead of a bounded subfolder.
func isWholeDirTarget(token string) bool {
	t := strings.TrimSpace(token)
	t = strings.Trim(t, "\"'")
	t = strings.ToLower(strings.ReplaceAll(t, "\\", "/"))
	t = strings.TrimRight(t, "/")
	return t == "." || t == ".."
}

// IsDangerousCommand reports whether a command call is dangerous but allowed:
// it must ask the user, not run silently. Auto mode and any classifier must
// not bypass this tier, or "git push --force" runs as freely as "dir".
func IsDangerousCommand(name, argsJSON string) bool {
	if !IsCommandTool(name) {
		return false
	}
	command := normalizeCommandText(commandText(argsJSON))
	if command == "" {
		return false
	}
	if dangerousText(command, 0) {
		return true
	}
	if RmLooksDangerous(command) || DesktopInputCommand(name, argsJSON) {
		return true
	}
	return externalCLINeedsApproval(name, argsJSON)
}

// IsDangerous reports whether a call is dangerous but not prohibited.
func IsDangerous(name, argsJSON string) bool {
	return IsDangerousCommand(name, argsJSON)
}

// ReachesNetwork reports whether a call touches the network.
func ReachesNetwork(name, argsJSON string) bool {
	n := norm(name)
	if n == "fetch_url" || n == "web_search" || n == "research" || n == "fanout" || n == "ssh" || n == "ssh_file" || IsBrowserTool(n) {
		return true
	}
	if IsCommandTool(n) {
		return NetworkSinkPattern.MatchString(commandText(argsJSON))
	}
	return false
}

// commandText extracts the command text from a command tool's arguments. When
// the arguments are not a JSON object (raw text in tests or direct calls), the
// whole argument is the command. A JSON object without a command field has no
// command text and matches nothing.
func commandText(argsJSON string) string {
	trimmed := strings.TrimSpace(argsJSON)
	if trimmed == "" {
		return ""
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal([]byte(trimmed), &obj); err != nil {
		return trimmed
	}
	for _, key := range []string{"command", "script", "code"} {
		raw, ok := obj[key]
		if !ok {
			continue
		}
		var s string
		if json.Unmarshal(raw, &s) == nil && strings.TrimSpace(s) != "" {
			return s
		}
	}
	return ""
}

// ReadJSONString returns a string field from a JSON object, or "" when the
// arguments are not JSON, are not an object, or lack the field. Policy code
// must never panic on malformed arguments.
func ReadJSONString(argsJSON, field string) string {
	var obj map[string]json.RawMessage
	if err := json.Unmarshal([]byte(argsJSON), &obj); err != nil {
		return ""
	}
	raw, ok := obj[field]
	if !ok {
		return ""
	}
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return ""
	}
	return s
}
