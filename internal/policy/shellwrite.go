package policy

import (
	"regexp"
	"strings"
)

// DesktopInputPattern matches commands that synthesize keyboard or mouse
// input through Windows APIs (PowerShell SendKeys/SendWait, user32 SendInput,
// keybd_event, mouse_event, WM_CHAR, or Add-Type compiling a P/Invoke
// wrapper) instead of the desktop_* tools.
var DesktopInputPattern = regexp.MustCompile(
	`(?i)(\bSendKeys\b|\bSendWait\b|\bSendInput\b|\bkeybd_event\b|\bmouse_event\b|\buser32(\.dll)?\b|\bWM_CHAR\b|\bWM_KEYDOWN\b|\bWM_KEYUP\b|\bAdd-Type\b)`)

// DesktopInputCommand reports whether a bash call drives the desktop keyboard
// or mouse through those APIs. Such a call asks in every mode but unsafe and
// is never remembered or always-allowed: keyboard and mouse work belongs to
// the desktop_* tools, where approval and the emergency stop apply.
func DesktopInputCommand(name, argsJSON string) bool {
	if !IsShellCommandTool(name) {
		return false
	}
	text, _ := resolvePSDynamic(commandText(argsJSON))
	return DesktopInputPattern.MatchString(text)
}

// ShellWritesOutside reports whether a bash call writes to a path outside the
// workspace: a redirection (>, >>) or a file-writing command (Set-Content,
// Remove-Item, cp, rm, ...) whose target resolves outside root. A shell has
// no sandbox, so a match makes the call ask even in auto mode. It is a
// heuristic over the command text: a path built at run time is not seen.
func ShellWritesOutside(name, argsJSON, root string) bool {
	if !IsShellCommandTool(name) {
		return false
	}
	root = strings.TrimSpace(root)
	if root == "" {
		return false
	}
	return shellTextWritesOutside(commandText(argsJSON), root)
}

// shellToken is one word or a redirection operator (">" or ">>") of a simple
// command.
type shellToken struct {
	text string
	op   bool
}

// shellSegments splits a command line into simple commands at ; | & and
// newlines outside quotes, keeping > and >> as their own tokens.
func shellSegments(text string) [][]shellToken {
	var segs [][]shellToken
	var cur []shellToken
	var word strings.Builder
	flushWord := func() {
		if word.Len() > 0 {
			cur = append(cur, shellToken{text: word.String()})
			word.Reset()
		}
	}
	flushSeg := func() {
		flushWord()
		if len(cur) > 0 {
			segs = append(segs, cur)
			cur = nil
		}
	}
	quote := byte(0)
	for i := 0; i < len(text); i++ {
		c := text[i]
		if quote != 0 {
			if c == quote {
				quote = 0
				continue
			}
			word.WriteByte(c)
			continue
		}
		switch c {
		case '\'', '"':
			quote = c
		case ' ', '\t':
			flushWord()
		case ';', '\n', '\r':
			flushSeg()
		case '|':
			flushSeg()
		case '&':
			if i+1 < len(text) && text[i+1] == '&' {
				i++
			}
			flushSeg()
		case '>':
			op := ">"
			if i+1 < len(text) && text[i+1] == '>' {
				op = ">>"
				i++
			}
			if word.Len() > 0 && allDigits(word.String()) {
				word.Reset()
			} else {
				flushWord()
			}
			// >&1 / >&2 duplicate a handle: not a file write.
			if i+1 < len(text) && text[i+1] == '&' {
				i++
				for i+1 < len(text) {
					n := text[i+1]
					if n == ' ' || n == '\t' || n == ';' || n == '\n' || n == '|' || n == '&' {
						break
					}
					i++
				}
				continue
			}
			cur = append(cur, shellToken{text: op, op: true})
		case '<':
			// Input redirection: skip the operator; its file is not written.
			flushWord()
		default:
			word.WriteByte(c)
		}
	}
	flushSeg()
	return segs
}

func allDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// InterpreterWrite reports whether a bash call writes files through an
// interpreter's inline code (python -c, node -e, ...) or an in-place edit
// flag (sed -i, perl -i). The target path sits inside the code or behind the
// flag instead of in a token the shell heuristic can resolve, so the approval
// layer treats the call as an unverifiable write rather than judging a path.
func InterpreterWrite(name, argsJSON string) bool {
	if !IsShellCommandTool(name) {
		return false
	}
	return shellTextInterpreterWrites(commandText(argsJSON))
}

// inlineWriteMarker matches the common ways inline interpreter code writes a
// file. It is a heuristic: code that builds the path or the call at run time
// is not seen, which is why a match is refused rather than allowed.
var inlineWriteMarker = regexp.MustCompile(`(?i)(open\s*\([^)]*['"][rbt]*[wax+][a-z+]*['"]` +
	`|\.write_text\s*\(|\.write_bytes\s*\(|writeFileSync|writeFile\b|appendFileSync|appendFile\b` +
	`|createWriteStream|unlinkSync|rmSync|rmdirSync|renameSync|copyFileSync` +
	`|os\.(remove|unlink|rename|replace|rmdir|removedirs|makedirs|mkdir)\b|shutil\.` +
	`|Path\([^)]*\)\.(write|unlink|rename|replace|mkdir|touch)|fs\.(write|append|unlink|rm|rename|copy)` +
	`|File\.(write|delete|rename|open)|truncate)`)

// shellTextInterpreterWrites walks the simple commands of text and reports
// whether one runs inline code or an in-place edit that writes files. It also
// covers an interpreter reading its code from stdin or a heredoc
// (python - <<'EOF' ... EOF): the code sits outside the command line, so the
// path heuristic cannot resolve it either.
func shellTextInterpreterWrites(text string) bool {
	text, unresolved := resolvePSDynamic(text)
	if unresolved {
		return true
	}
	if stdinInterpreterWrite(text) {
		return true
	}
	for _, seg := range shellSegments(text) {
		start := 0
		for start < len(seg) && seg[start].op {
			start++
		}
		if start >= len(seg) {
			continue
		}
		base := shellBase(seg[start].text)
		if isShellWrapper(base) {
			for i := start + 1; i < len(seg); i++ {
				if seg[i].op || !shellCommandFlag(seg[i].text) {
					continue
				}
				var parts []string
				for _, t := range seg[i+1:] {
					if !t.op {
						parts = append(parts, t.text)
					}
				}
				if len(parts) > 0 && shellTextInterpreterWrites(strings.Join(parts, " ")) {
					return true
				}
				break
			}
			continue
		}
		args := seg[start+1:]
		switch base {
		case "sed":
			if hasInPlaceFlag(args) {
				return true
			}
		case "perl":
			if hasInPlaceFlag(args) {
				return true
			}
			if code := inlineCode(args); code != "" && inlineWriteMarker.MatchString(code) {
				return true
			}
		case "python", "python3", "py", "node", "deno", "ruby", "php":
			if code := inlineCode(args); code != "" && inlineWriteMarker.MatchString(code) {
				return true
			}
		}
	}
	return false
}

// stdinInterpreterBases are the interpreters whose code can come from stdin
// or a heredoc instead of an inline flag.
var stdinInterpreterBases = map[string]bool{
	"python": true, "python3": true, "py": true, "node": true,
	"deno": true, "ruby": true, "php": true, "perl": true,
}

// stdinInterpreterWrite reports whether a command line feeds an interpreter
// from stdin or a heredoc and the text carries a file-write marker. The
// heredoc body is separate lines, so the check is over the whole text.
func stdinInterpreterWrite(text string) bool {
	if !inlineWriteMarker.MatchString(text) {
		return false
	}
	for _, line := range strings.Split(text, "\n") {
		for _, part := range splitShellLine(line) {
			fields := strings.Fields(part)
			if len(fields) == 0 {
				continue
			}
			if !stdinInterpreterBases[shellBase(fields[0])] {
				continue
			}
			if strings.Contains(part, "<<") || hasStdinDash(fields[1:]) {
				return true
			}
		}
	}
	return false
}

// splitShellLine splits one command line at ; | & outside quotes.
func splitShellLine(line string) []string {
	var parts []string
	var b strings.Builder
	quote := byte(0)
	for i := 0; i < len(line); i++ {
		c := line[i]
		if quote != 0 {
			if c == quote {
				quote = 0
				continue
			}
			b.WriteByte(c)
			continue
		}
		switch c {
		case '\'', '"':
			quote = c
		case ';', '|', '&':
			if c == '&' && i+1 < len(line) && line[i+1] == '&' {
				i++
			}
			parts = append(parts, b.String())
			b.Reset()
		default:
			b.WriteByte(c)
		}
	}
	parts = append(parts, b.String())
	return parts
}

// hasStdinDash reports whether an interpreter argument list asks it to read
// the program from stdin ("-" on its own).
func hasStdinDash(args []string) bool {
	for _, a := range args {
		if a == "-" {
			return true
		}
	}
	return false
}

// hasInPlaceFlag reports a sed/perl -i switch (-i, -i.bak, -pi, -Ei,
// --in-place). The match is case-sensitive: perl -I adds an include folder.
func hasInPlaceFlag(args []shellToken) bool {
	for _, t := range args {
		if t.op {
			continue
		}
		if strings.HasPrefix(t.text, "--in-place") {
			return true
		}
		if strings.HasPrefix(t.text, "-") && !strings.HasPrefix(t.text, "--") &&
			!strings.Contains(t.text[1:], "I") && strings.Contains(t.text[1:], "i") {
			return true
		}
	}
	return false
}

// inlineCode returns the code argument that follows an inline switch (-c,
// -e, --eval, -r, eval), or "" when the command has none.
func inlineCode(args []shellToken) string {
	for i := 0; i < len(args); i++ {
		t := args[i]
		if t.op {
			continue
		}
		switch strings.ToLower(t.text) {
		case "-c", "-e", "--eval", "-r", "eval":
			if i+1 < len(args) && !args[i+1].op {
				return args[i+1].text
			}
		}
	}
	return ""
}

// shellWriteVerbs are the commands that write, move or delete a path. The
// PowerShell built-in aliases (sc, ac, clc, ni, cpi, mi, rni, ri, tee) are
// listed alongside their full names (including Tee-Object): on Windows the
// shell tool runs PowerShell by default and the alias writes the same file
// as the cmdlet.
var shellWriteVerbs = map[string]bool{
	"out-file": true, "set-content": true, "add-content": true, "clear-content": true,
	"new-item": true, "copy-item": true, "move-item": true, "rename-item": true,
	"remove-item": true, "mkdir": true, "md": true, "rmdir": true, "rd": true,
	"del": true, "erase": true, "copy": true, "xcopy": true, "robocopy": true,
	"move": true, "ren": true, "mklink": true, "tee": true, "tee-object": true, "touch": true,
	"rm": true, "mv": true, "cp": true, "dd": true, "truncate": true,
	// PowerShell aliases: sc=Set-Content, ac=Add-Content, clc=Clear-Content,
	// ni=New-Item, cpi=Copy-Item, mi=Move-Item, rni=Rename-Item, ri=Remove-Item.
	"sc": true, "ac": true, "clc": true, "ni": true,
	"cpi": true, "mi": true, "rni": true, "ri": true,
}

// shellTextWritesOutside walks the simple commands of text and reports
// whether a redirection or a file-writing command names a path outside root.
// Start-Process calls are expanded and .NET static writes are judged by their
// target path, since neither names a shell verb or a redirection.
func shellTextWritesOutside(text, root string) bool {
	return shellTextWritesOutsideDepth(text, root, 0)
}

// shellTextWritesOutsideDepth is shellTextWritesOutside with a recursion
// limit for nested Start-Process calls.
func shellTextWritesOutsideDepth(text, root string, depth int) bool {
	text = normalizeCommandText(text)
	text, unresolved := resolvePSDynamic(text)
	if unresolved {
		// The write target of an unresolved dynamic command cannot be bounded.
		return true
	}
	for _, target := range dotNetWriteTargets(text) {
		if pathOutsideWorkspace(root, target) {
			return true
		}
	}
	if depth < 3 {
		for _, inner := range startProcessCommands(text) {
			if shellTextWritesOutsideDepth(inner, root, depth+1) {
				return true
			}
		}
	}
	for _, seg := range shellSegments(text) {
		if len(seg) == 0 {
			continue
		}
		for i := 0; i < len(seg); i++ {
			if !seg[i].op {
				continue
			}
			if i+1 < len(seg) && !seg[i+1].op && pathOutsideWorkspace(root, seg[i+1].text) {
				return true
			}
		}
		start := 0
		for start < len(seg) && seg[start].op {
			start++
		}
		if start >= len(seg) {
			continue
		}
		base := shellBase(seg[start].text)
		if isShellWrapper(base) {
			for i := start + 1; i < len(seg); i++ {
				if seg[i].op || !shellCommandFlag(seg[i].text) {
					continue
				}
				var parts []string
				for _, t := range seg[i+1:] {
					if !t.op {
						parts = append(parts, t.text)
					}
				}
				if len(parts) > 0 && shellTextWritesOutsideDepth(strings.Join(parts, " "), root, depth+1) {
					return true
				}
				break
			}
		}
		if !shellWriteVerbs[base] {
			continue
		}
		for _, t := range seg[start+1:] {
			if t.op {
				continue
			}
			// -Path:C:\out.txt and -Path=C:\out.txt carry the target inside
			// the flag token, where the plain flag skip below never saw it.
			if p, ok := psFlagPathValue(t.text); ok {
				if p != "" && pathOutsideWorkspace(root, p) {
					return true
				}
				continue
			}
			if strings.HasPrefix(t.text, "-") || isCmdFlag(t.text) {
				continue
			}
			if pathOutsideWorkspace(root, t.text) {
				return true
			}
		}
	}
	return false
}

// psFlagPathValue reads a PowerShell path parameter glued to its value with
// a colon or an equals sign: -Path:C:\out.txt and -Path=C:\out.txt. It
// reports the value and whether token was such a parameter.
func psFlagPathValue(token string) (string, bool) {
	name, val, ok := splitPSFlag(token)
	if !ok {
		return "", false
	}
	switch name {
	case "-path", "-literalpath", "-pspath", "-lp", "-filepath", "-destination", "-dest":
		return val, true
	}
	return "", false
}

// shellBase is the lower-case command name without folder or .exe.
func shellBase(w string) string {
	w = strings.ReplaceAll(w, `\`, "/")
	if i := strings.LastIndex(w, "/"); i >= 0 {
		w = w[i+1:]
	}
	return strings.TrimSuffix(strings.ToLower(w), ".exe")
}

func isShellWrapper(b string) bool {
	switch b {
	case "powershell", "pwsh", "cmd", "bash", "sh", "zsh", "wsl":
		return true
	}
	return false
}

// shellCommandFlag reports whether a wrapper's flag starts a nested command
// string: -Command, -c, /c, or a short flag like -lc.
func shellCommandFlag(w string) bool {
	low := strings.ToLower(w)
	if low == "-command" || low == "-c" || low == "/c" {
		return true
	}
	return strings.HasPrefix(low, "-") && !strings.HasPrefix(low, "--") && len(low) <= 3 && strings.HasSuffix(low, "c")
}

// isCmdFlag reports a Windows-style switch such as /s or /q (not a POSIX path
// like /tmp/x).
func isCmdFlag(w string) bool {
	if len(w) != 2 || w[0] != '/' {
		return false
	}
	c := w[1]
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || c == '?'
}
