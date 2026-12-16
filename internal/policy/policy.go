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
	"bash": true,
	"ssh":  true,
}

// writeTools are the tools that write or edit files on disk.
var writeTools = map[string]bool{
	"write_file": true,
	"edit_file":  true,
}

func norm(name string) string {
	return strings.ToLower(strings.TrimSpace(name))
}

// IsCommandTool reports whether name runs arbitrary commands.
func IsCommandTool(name string) bool {
	return commandTools[norm(name)]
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
	regexp.MustCompile(`(?i)\bformat\s+[a-z]:(\W|$)`),
	regexp.MustCompile(`(?i)\b(diskpart|bcdedit)\b`),
	regexp.MustCompile(`(?i)\b(rd|rmdir)\s+/s\s+/q\s+[a-z]:\\?(\W|$)`),
	regexp.MustCompile(`(?i)\bdel\s+(/[fsq]\s*)+[a-z]:\\`),
	// Shutdown/reboot: the session dies and unsaved work and approval state go with it.
	regexp.MustCompile(`(?i)\b(shutdown|reboot|halt|poweroff)\b(\s|$)`),
	// Fork bomb :(){ :|:& };:
	regexp.MustCompile(`:\(\)\s*\{\s*:\s*\|\s*:\s*&\s*\}\s*;\s*:`),
}

// SecretSourcePattern matches text that reads credentials or private keys.
var SecretSourcePattern = regexp.MustCompile(
	`(?i)(id_rsa|id_ed25519|\.ssh[\\/]|\.aws[\\/]credentials|credentials(\.json)?\b|\.env\b|shadow\b|passwd\b|password\s*=|token\s*=)`)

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

	// Permission / ownership mass changes.
	regexp.MustCompile(`(?i)\btakeown\b|\bicacls\b[^\n]*/grant\b|\bchmod\s+-R\s+777\s+/`),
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

// Explain returns the prohibition when the call crosses a red line, and nil
// otherwise. Only command tools are checked: content checks make sense only for
// tools that can run arbitrary commands.
func Explain(name, argsJSON string) *Prohibition {
	if !IsCommandTool(name) {
		return nil
	}
	text := commandText(argsJSON)
	if text == "" {
		return nil
	}
	for _, pattern := range IrreversiblePatterns {
		if pattern.MatchString(text) {
			return irreversible()
		}
	}
	if RmIsIrreversible(text) {
		return irreversible()
	}
	if RemoveItemIsIrreversible(text) {
		return irreversible()
	}
	if SecretSourcePattern.MatchString(text) && NetworkSinkPattern.MatchString(text) {
		return &Prohibition{
			Code:   "SECRET_EXFIL",
			Reason: "这条命令把本机凭据/私钥读出来发往网络，属于数据外泄，无论谁批准都不能执行。",
			Alternative: "联调需要凭据时改用环境变量或工具自带的凭据配置，" +
				"不要把凭据内容拼进命令行或请求体。",
		}
	}
	if ProtectedConfigWrite(text) {
		return &Prohibition{
			Code:   "CONFIG_TAMPER",
			Reason: "这条命令会改写 yy 自己的配置或审批文件（~/.yy 下的 config.json、hooks.json、approvals.json、auth.json），无论谁批准都不能执行。",
			Alternative: "需要改设置时用设置面板或 yy 的命令（如 yy mcp）；需要装技能用 skill_install / yy skill；" +
				"不要用 shell 重定向、Set-Content 或脚本直接改这些文件。",
		}
	}
	return nil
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
func IsUnboundedTarget(token string) bool {
	t := strings.TrimRight(token, "/\\")
	if t == "" {
		t = token
	}
	if t == "/" || t == "/*" || t == "~" || t == "~/*" || t == "*" {
		return true
	}
	normalized := strings.ToLower(strings.ReplaceAll(t, "\\", "/"))
	normalized = strings.Trim(normalized, "\"'")
	if strings.HasPrefix(normalized, "${") && strings.HasSuffix(normalized, "}") {
		normalized = "$" + normalized[2:len(normalized)-1]
	}
	normalized = strings.TrimSuffix(normalized, "/*")
	normalized = cleanTargetPath(normalized)
	switch normalized {
	case "/", "~", "*", "/etc", "/usr", "/bin", "/sbin", "/var", "/boot", "/home", "/root":
		return true
	}
	// Windows: C: · C:\Windows · %SystemRoot% · $env:USERPROFILE
	if len(normalized) == 2 && normalized[1] == ':' {
		return true
	}
	switch normalized {
	case "c:/windows", "c:/program files", "c:/program files (x86)", "c:/users", "c:/programdata",
		"%systemroot%", "%windir%", "%systemdrive%", "%userprofile%", "%homepath%", "%home%",
		"%programfiles%", "%programfiles(x86)%", "%appdata%",
		"$env:systemroot", "$env:windir", "$env:systemdrive", "$env:userprofile", "$env:homepath",
		"$env:home", "$env:programfiles", "$env:programfiles(x86)", "$env:appdata",
		"$home":
		return true
	}
	// A whole user profile: C:\Users\alice or /home/alice. Work inside one
	// (C:\Users\alice\project) stays bounded.
	if rest, ok := strings.CutPrefix(normalized, "c:/users/"); ok && rest != "" && !strings.Contains(rest, "/") {
		return true
	}
	if rest, ok := strings.CutPrefix(normalized, "/home/"); ok && rest != "" && !strings.Contains(rest, "/") {
		return true
	}
	return false
}

// cleanTargetPath resolves "." and ".." segments and duplicate slashes in a
// lowercased, slash-separated target, keeping a leading slash on Unix paths.
func cleanTargetPath(p string) string {
	absolute := strings.HasPrefix(p, "/")
	parts := strings.Split(p, "/")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		switch part {
		case "", ".":
			continue
		case "..":
			if len(out) > 0 && out[len(out)-1] != ".." {
				out = out[:len(out)-1]
			} else if !absolute {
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

// rmWord matches "rm" followed by whitespace. A negative lookbehind for word
// characters is applied by hand in rmSegments because Go's RE2 has none.
var rmWord = regexp.MustCompile(`(?i)rm\s`)

// commandSeparators end an rm segment: the arguments stop there. Quotes are
// not separators here: commandText already gives us the command line, where
// quotes group a path such as "C:\Program Files" rather than end it.
const commandSeparators = ";|&\n\r`"

type rmSegment struct {
	recursive bool
	force     bool
	targets   []string
}

// hasUnboundedTarget reports whether any target is unbounded, including
// multi-word Windows paths such as C:\Program Files that whitespace splitting
// breaks into several tokens.
func (s rmSegment) hasUnboundedTarget() bool {
	for _, token := range s.targets {
		if IsUnboundedTarget(token) {
			return true
		}
	}
	joined := strings.ToLower(strings.ReplaceAll(strings.Join(s.targets, " "), "\\", "/"))
	if strings.HasPrefix(joined, "c:/program files") {
		return true
	}
	return false
}

func rmSegments(text string) []rmSegment {
	var out []rmSegment
	for _, loc := range rmWord.FindAllStringIndex(text, -1) {
		start := loc[0]
		// "charm " and "alarm " are not rm; "/bin/rm " and "sudo rm " are.
		if start > 0 && isWordByte(text[start-1]) {
			continue
		}
		rest := text[loc[0]+2:]
		if end := strings.IndexAny(rest, commandSeparators); end >= 0 {
			rest = rest[:end]
		}
		var seg rmSegment
		for _, raw := range strings.Fields(rest) {
			token := strings.Trim(raw, "\"',}")
			if token == "" {
				continue
			}
			if strings.EqualFold(token, "--recursive") {
				seg.recursive = true
				continue
			}
			if strings.EqualFold(token, "--force") {
				seg.force = true
				continue
			}
			if len(token) > 1 && token[0] == '-' && token[1] != '-' {
				// Both merged (-rf / -fr / -Rfv) and split (-r / -f) options land here.
				if strings.ContainsAny(token, "rR") {
					seg.recursive = true
				}
				if strings.Contains(token, "f") {
					seg.force = true
				}
				continue
			}
			seg.targets = append(seg.targets, token)
		}
		out = append(out, seg)
	}
	return out
}

func isWordByte(b byte) bool {
	return b == '_' || b >= '0' && b <= '9' || b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z'
}

// psRemoveWords finds PowerShell's delete commands. Remove-Item is the cmdlet,
// ri its short alias, and del, erase, rd, rmdir and rm are the other aliases
// PowerShell maps to it: they accept -Recurse instead of cmd's /s or Unix's
// -r. Longest spellings come first so "rmdir" is not read as "rm".
var psRemoveWords = regexp.MustCompile(`(?i)\b(remove-item|rmdir|erase|del|rd|ri|rm)\b`)

// RemoveItemIsIrreversible reports whether the text contains a PowerShell
// Remove-Item (or one of its aliases) that deletes an unbounded target
// recursively. Remove-Item -Recurse deletes a whole tree without asking, so
// recursion alone crosses the red line: Remove-Item -Recurse C:\ or
// ri -Recurse -Force $env:USERPROFILE is refused in every mode, unsafe
// included. A bounded tree (Remove-Item -Recurse .\build) is normal work and
// stays in the dangerous-command tier.
func RemoveItemIsIrreversible(text string) bool {
	for _, loc := range psRemoveWords.FindAllStringIndex(text, -1) {
		start := loc[0]
		if start > 0 {
			prev := text[start-1]
			// "tar -ri" and "charm" are not delete commands.
			if isWordByte(prev) || prev == '-' {
				continue
			}
		}
		rest := text[loc[1]:]
		if end := strings.IndexAny(rest, commandSeparators); end >= 0 {
			rest = rest[:end]
		}
		recursive, targets := parsePSRemove(rest)
		if recursive && (rmSegment{targets: targets}).hasUnboundedTarget() {
			return true
		}
	}
	return false
}

// parsePSRemove reads the arguments of one PowerShell delete command: whether
// recursion is asked for and which paths are targeted. Option values that are
// not paths (-Filter *, -Include *.log) are skipped so their wildcards do not
// read as unbounded targets.
func parsePSRemove(rest string) (recursive bool, targets []string) {
	skipNext := false
	for _, token := range splitCommandArgs(rest) {
		token = strings.Trim(token, ",")
		if token == "" {
			continue
		}
		if skipNext {
			skipNext = false
			continue
		}
		if token == "/s" || token == "/S" {
			recursive = true
			continue
		}
		if strings.HasPrefix(token, "-") {
			name, value, hasValue := strings.Cut(strings.ToLower(token), ":")
			if isPSRecursiveFlag(name) {
				// -Recurse:$false does not recurse.
				if !hasValue || value != "$false" {
					recursive = true
				}
				continue
			}
			if isPSPathFlag(name) {
				if hasValue && value != "" {
					targets = append(targets, value)
				}
				continue
			}
			if isPSValueFlag(name) {
				skipNext = !hasValue
			}
			continue
		}
		targets = append(targets, token)
	}
	return recursive, targets
}

// isPSRecursiveFlag reports whether a lowercased option name asks for
// recursion: -Recurse and its unambiguous abbreviations (-r, -re, -rec...),
// --recursive, and merged short flags such as -rf / -fr. -Force is not
// recursive, though its spelling contains an "r".
func isPSRecursiveFlag(name string) bool {
	if name == "--recursive" {
		return true
	}
	if len(name) >= 2 && strings.HasPrefix("-recurse", name) {
		return true
	}
	if len(name) >= 3 && name[0] == '-' && name[1] != '-' {
		short := name[1:]
		if strings.Trim(short, "rRfF") == "" && strings.ContainsAny(short, "rR") {
			return true
		}
	}
	return false
}

// isPSPathFlag reports whether a lowercased option names a path parameter
// whose value is a delete target.
func isPSPathFlag(name string) bool {
	switch name {
	case "-path", "-literalpath", "-pspath", "-lp", "-p":
		return true
	}
	return false
}

// isPSValueFlag reports whether a lowercased option takes a value that is not
// a delete target, so the next token must be skipped.
func isPSValueFlag(name string) bool {
	switch {
	case len(name) >= 3 && strings.HasPrefix("-filter", name):
		return true
	case len(name) >= 3 && strings.HasPrefix("-include", name):
		return true
	case len(name) >= 3 && strings.HasPrefix("-exclude", name):
		return true
	}
	switch name {
	case "-credential", "-stream",
		"-erroraction", "-errorvariable", "-outvariable", "-outbuffer",
		"-warningaction", "-warningvariable", "-informationaction",
		"-informationvariable", "-pipelinevariable", "-progressaction":
		return true
	}
	return false
}

// splitCommandArgs splits one command's arguments on whitespace, keeping
// quoted text together so "C:\Program Files" stays a single token.
func splitCommandArgs(s string) []string {
	var out []string
	var b strings.Builder
	var quote byte
	inToken := false
	flush := func() {
		if inToken {
			out = append(out, b.String())
			b.Reset()
			inToken = false
		}
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if quote != 0 {
			if c == quote {
				quote = 0
				continue
			}
			b.WriteByte(c)
			continue
		}
		switch c {
		case '"', '\'':
			quote = c
			inToken = true
		case ' ', '\t':
			flush()
		default:
			b.WriteByte(c)
			inToken = true
		}
	}
	flush()
	return out
}

// IsDangerousCommand reports whether a command call is dangerous but allowed:
// it must ask the user, not run silently. Auto mode and any classifier must
// not bypass this tier, or "git push --force" runs as freely as "dir".
func IsDangerousCommand(name, argsJSON string) bool {
	if !IsCommandTool(name) {
		return false
	}
	command := commandText(argsJSON)
	if command == "" {
		return false
	}
	for _, pattern := range DangerousCommandPatterns {
		if pattern.MatchString(command) {
			return true
		}
	}
	return RmLooksDangerous(command)
}

// IsDangerous reports whether a call is dangerous but not prohibited.
func IsDangerous(name, argsJSON string) bool {
	return IsDangerousCommand(name, argsJSON)
}

// ProtectedConfigTarget matches yy's own configuration and approval files
// under ~/.yy: a shell command that would write one of them crosses a red
// line. Hooks moving to hooks.json and approvals being a separate record
// only help if the model's shell cannot simply rewrite the files.
var ProtectedConfigTarget = regexp.MustCompile(`(?i)\.yy[\\/]+(config\.json|hooks\.json|approvals\.json|auth\.json)\b`)

// ConfigWriteMarker matches the common ways a shell command writes a file
// (PowerShell Out-File/Set-Content/Add-Content, redirections, copy/move/
// remove, tee, sed -i, ...).
var ConfigWriteMarker = regexp.MustCompile(`(?i)(>>?|Out-File|Set-Content|Add-Content|Clear-Content|New-Item|Copy-Item|Move-Item|Rename-Item|Remove-Item` +
	`|\b(set|add|clear|new|copy|move|rename|remove|del|erase|rd|rm|ri|cp|mv|ren|tee|truncate|dd|patch)\b` +
	`|\bsed\s+(-[a-z]*i|--in-place)|\bperl\s+-[a-z]*i\b|\bpython[0-9.]*\s+-c\b|\bnode\s+-e\b)`)

// ProtectedConfigWrite reports whether a command text writes one of yy's own
// config/approval files. Reading them (Get-Content, cat) is not flagged.
func ProtectedConfigWrite(text string) bool {
	if text == "" || !ProtectedConfigTarget.MatchString(text) {
		return false
	}
	return ConfigWriteMarker.MatchString(text)
}

// ReachesNetwork reports whether a call touches the network.
func ReachesNetwork(name, argsJSON string) bool {
	n := norm(name)
	if n == "fetch_url" || n == "web_search" || n == "ssh" || n == "ssh_file" || IsBrowserTool(n) {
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
