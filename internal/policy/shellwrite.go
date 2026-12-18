package policy

import (
	"os"
	"path/filepath"
	"regexp"
	"runtime"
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
	return DesktopInputPattern.MatchString(commandText(argsJSON))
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
// whether one runs inline code or an in-place edit that writes files.
func shellTextInterpreterWrites(text string) bool {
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

// shellWriteVerbs are the commands that write, move or delete a path.
var shellWriteVerbs = map[string]bool{
	"out-file": true, "set-content": true, "add-content": true, "clear-content": true,
	"new-item": true, "copy-item": true, "move-item": true, "rename-item": true,
	"remove-item": true, "mkdir": true, "md": true, "rmdir": true, "rd": true,
	"del": true, "erase": true, "copy": true, "xcopy": true, "robocopy": true,
	"move": true, "ren": true, "mklink": true, "tee": true, "touch": true,
	"rm": true, "mv": true, "cp": true, "dd": true, "truncate": true,
}

// shellTextWritesOutside walks the simple commands of text and reports
// whether a redirection or a file-writing command names a path outside root.
func shellTextWritesOutside(text, root string) bool {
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
				if len(parts) > 0 && shellTextWritesOutside(strings.Join(parts, " "), root) {
					return true
				}
				break
			}
		}
		if !shellWriteVerbs[base] {
			continue
		}
		for _, t := range seg[start+1:] {
			if t.op || strings.HasPrefix(t.text, "-") || isCmdFlag(t.text) {
				continue
			}
			if pathOutsideWorkspace(root, t.text) {
				return true
			}
		}
	}
	return false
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

var (
	drivePath  = regexp.MustCompile(`^[A-Za-z]:[\\/]`)
	gitBashAbs = regexp.MustCompile(`^/([A-Za-z])/(.*)$`)
)

// pathOutsideWorkspace reports whether a path token names a location outside
// root. Relative paths are resolved against root; ~ and well-known home
// variables are expanded; device names and URLs are ignored.
func pathOutsideWorkspace(root, raw string) bool {
	p := strings.TrimSpace(raw)
	p = strings.Trim(p, `"'`)
	p = strings.TrimRight(p, `,;:)`)
	if p == "" || p == "-" || strings.Contains(p, "://") {
		return false
	}
	low := strings.ToLower(p)
	switch low {
	case "/dev/null", "/dev/stdout", "/dev/stderr", "nul", "$null", "con", "prn", "aux":
		return false
	}
	if expanded, ok := expandHomePath(p); ok {
		p = expanded
	}
	if strings.HasPrefix(p, "$") || strings.HasPrefix(p, "%") {
		// A variable we cannot resolve: not judged here.
		return false
	}
	if runtime.GOOS != "windows" && drivePath.MatchString(p) {
		return true
	}
	if m := gitBashAbs.FindStringSubmatch(p); m != nil {
		p = strings.ToUpper(m[1]) + `:\` + strings.ReplaceAll(m[2], "/", `\`)
	}
	abs := p
	if !isAbsPath(p) {
		abs = filepath.Join(root, p)
	}
	return !withinRoot(root, abs)
}

// expandHomePath expands a leading ~, $HOME, ${HOME}, %USERPROFILE% or
// $env:USERPROFILE to the home folder. It reports false when nothing matched.
func expandHomePath(p string) (string, bool) {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return p, false
	}
	low := strings.ToLower(p)
	for _, prefix := range []string{"$env:userprofile", "$env:home", "${home}", "$home", "%userprofile%"} {
		if strings.HasPrefix(low, prefix) {
			rest := strings.TrimLeft(p[len(prefix):], `/\`)
			return filepath.Join(home, rest), true
		}
	}
	if p == "~" {
		return home, true
	}
	if strings.HasPrefix(p, "~/") || strings.HasPrefix(p, `~\`) {
		return filepath.Join(home, p[2:]), true
	}
	return p, false
}

func isAbsPath(p string) bool {
	if filepath.IsAbs(p) || drivePath.MatchString(p) || strings.HasPrefix(p, `\\`) {
		return true
	}
	return runtime.GOOS == "windows" && strings.HasPrefix(p, "/")
}

func withinRoot(root, p string) bool {
	r := filepath.Clean(root)
	q := filepath.Clean(p)
	if runtime.GOOS == "windows" {
		r = strings.ToLower(r)
		q = strings.ToLower(q)
	}
	rel, err := filepath.Rel(r, q)
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}
