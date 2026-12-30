// Parsing helpers for the self-protection red line: command words, switches,
// process-list pipelines, WMI/CIM and .NET process calls, and pkill/killall
// patterns.
package policy

import (
	"path"
	"strconv"
	"strings"
)

// submatch returns group n of a submatch index pair when that group took
// part in the match.
func submatch(s string, loc []int, n int) (string, bool) {
	i := 2 * n
	if i+1 >= len(loc) || loc[i] < 0 || loc[i+1] < 0 {
		return "", false
	}
	return s[loc[i]:loc[i+1]], true
}

// killArgs is the argument text right after a kill verb up to the end of its
// statement: a pipe, semicolon, ampersand, backtick or newline ends it.
func killArgs(rest string) string {
	if i := strings.IndexAny(rest, ";|&\n\r`"); i >= 0 {
		rest = rest[:i]
	}
	if len(rest) > 600 {
		rest = rest[:600]
	}
	return strings.TrimSpace(rest)
}

// killArgsNoPipe is killArgs for pkill/killall, whose pattern may itself
// contain | inside quotes: only a statement end stops it.
func killArgsNoPipe(rest string) string {
	if i := strings.IndexAny(rest, ";\n\r`"); i >= 0 {
		rest = rest[:i]
	}
	if len(rest) > 600 {
		rest = rest[:600]
	}
	return strings.TrimSpace(rest)
}

// flagValue is the text after a -Id/-Name switch up to the next switch.
func flagValue(rest string) string {
	if loc := flagCutRe.FindStringIndex(rest); loc != nil {
		rest = rest[:loc[0]]
	}
	return rest
}

// shellWords splits command arguments on whitespace, honoring quotes; commas
// and parentheses stay inside the word so -Name yy,python and @(1,2) keep
// their shape.
func shellWords(s string) []string {
	var out []string
	var cur strings.Builder
	var quote byte
	in := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if quote != 0 {
			if c == quote {
				quote = 0
			} else {
				cur.WriteByte(c)
			}
			in = true
			continue
		}
		switch c {
		case '\'', '"':
			quote = c
			in = true
		case ' ', '\t', '\n', '\r':
			if in {
				out = append(out, cur.String())
				cur.Reset()
				in = false
			}
		default:
			cur.WriteByte(c)
			in = true
		}
	}
	if in {
		out = append(out, cur.String())
	}
	return out
}

// stopArgsTargetSelf reports whether a Stop-Process/kill alias invocation
// targets yy by ID or by name.
func stopArgsTargetSelf(args string, self selfProcess) bool {
	for _, loc := range stopIDFlagRe.FindAllStringIndex(args, -1) {
		for _, d := range digitsRe.FindAllString(flagValue(args[loc[1]:]), -1) {
			if n, err := strconv.Atoi(d); err == nil && n == self.pid {
				return true
			}
		}
	}
	for _, loc := range stopNameFlagRe.FindAllStringIndex(args, -1) {
		for _, tok := range shellWords(flagValue(args[loc[1]:])) {
			if strings.HasPrefix(tok, "-") || strings.HasPrefix(tok, "/") {
				break
			}
			for _, part := range strings.Split(tok, ",") {
				if selfNamePattern(part, self) {
					return true
				}
			}
		}
	}
	// Positional PIDs: kill 4242, kill -9 4242, Stop-Process 4242, and the
	// number lists after -Id split on commas.
	for _, tok := range shellWords(args) {
		if tok == "" || strings.HasPrefix(tok, "-") || strings.HasPrefix(tok, "/") {
			continue
		}
		tok = strings.Trim(tok, "@(){}[]")
		for _, part := range strings.Split(tok, ",") {
			part = strings.Trim(part, "@(){}[]")
			if n, err := strconv.Atoi(part); err == nil && n == self.pid {
				return true
			}
		}
	}
	return false
}

// taskkillArgsTargetSelf reports whether taskkill targets yy by /PID, /IM or
// a /FI filter.
func taskkillArgsTargetSelf(args string, self selfProcess) bool {
	for _, m := range taskPidRe.FindAllStringSubmatch(args, -1) {
		if n, err := strconv.Atoi(m[1]); err == nil && n == self.pid {
			return true
		}
	}
	for _, m := range taskImageRe.FindAllStringSubmatch(args, -1) {
		if selfNamePattern(m[1], self) {
			return true
		}
	}
	for _, m := range taskFilterPID.FindAllStringSubmatch(args, -1) {
		if n, err := strconv.Atoi(m[1]); err == nil && n == self.pid {
			return true
		}
	}
	for _, m := range taskFilterName.FindAllStringSubmatch(args, -1) {
		if selfNamePattern(m[1], self) {
			return true
		}
	}
	return false
}

// getProcessKillsSelf reports whether a Get-Process statement targets yy
// (by ID, name or no filter at all) and kills what it finds, through a pipe
// to a stop verb or a .Kill() call. The argument side of the statement is
// read up to the first pipe; kill verbs may follow anywhere in the rest of
// the command, so "$p = Get-Process -Id N; $p.Kill()" is caught too.
func getProcessKillsSelf(rest string, self selfProcess) bool {
	lowRest := rest
	// Keep the full rest for kill detection; only the first statement holds
	// the Get-Process arguments.
	seg := lowRest
	if i := strings.IndexAny(seg, ";&\n\r`"); i >= 0 {
		seg = seg[:i]
	}
	if !killActionRe.MatchString(lowRest) {
		return false
	}
	args := seg
	if i := strings.Index(args, "|"); i >= 0 {
		args = args[:i]
	}
	if getProcessArgsTargetSelf(args, self) {
		return true
	}
	if strings.TrimSpace(args) == "" {
		// No filter: Stop-Process straight after a pipe kills every process,
		// yy included; a Where-Object filter counts only when it names yy.
		if directStopRe.MatchString(seg) {
			return true
		}
		return whereFilterTargetsSelf(seg, self)
	}
	if strings.Contains(seg, "|") && whereFilterTargetsSelf(seg, self) {
		return true
	}
	return false
}

// getProcessArgsTargetSelf reports whether Get-Process arguments name yy: an
// explicit ID, a name or wildcard pattern matching yy's image name.
func getProcessArgsTargetSelf(args string, self selfProcess) bool {
	for _, loc := range stopIDFlagRe.FindAllStringIndex(args, -1) {
		for _, d := range digitsRe.FindAllString(flagValue(args[loc[1]:]), -1) {
			if n, err := strconv.Atoi(d); err == nil && n == self.pid {
				return true
			}
		}
	}
	for _, loc := range stopNameFlagRe.FindAllStringIndex(args, -1) {
		for _, tok := range shellWords(flagValue(args[loc[1]:])) {
			if strings.HasPrefix(tok, "-") || strings.HasPrefix(tok, "/") {
				break
			}
			for _, part := range strings.Split(tok, ",") {
				if selfNamePattern(part, self) {
					return true
				}
			}
		}
	}
	for _, tok := range shellWords(args) {
		if tok == "" || strings.HasPrefix(tok, "-") || strings.HasPrefix(tok, "/") {
			continue
		}
		clean := strings.Trim(tok, "()[]{}@,.")
		if n, err := strconv.Atoi(clean); err == nil && n == self.pid {
			return true
		}
		if selfNamePattern(tok, self) {
			return true
		}
	}
	return false
}

// whereFilterTargetsSelf reports whether a Where-Object filter narrows a
// process list to yy (a PID or name comparison matching it).
func whereFilterTargetsSelf(seg string, self selfProcess) bool {
	if !whereRe.MatchString(seg) {
		return false
	}
	for _, m := range whereCmpRe.FindAllStringSubmatch(seg, -1) {
		if selfNamePattern(m[1], self) {
			return true
		}
	}
	for _, m := range wherePIDRe.FindAllStringSubmatch(seg, -1) {
		if n, err := strconv.Atoi(m[1]); err == nil && n == self.pid {
			return true
		}
	}
	return false
}

// pkillArgsTargetSelf reports whether pkill or killall names yy: the pattern
// matches the image name, or with -f matches yy's executable path.
func pkillArgsTargetSelf(args string, self selfProcess) bool {
	words := shellWords(args)
	full := false
	pattern := ""
	valueFlags := map[string]bool{"-u": true, "-g": true, "-G": true, "-P": true, "-s": true, "-t": true, "-U": true, "-o": true, "-n": true}
	for i := 0; i < len(words); i++ {
		w := words[i]
		if pattern != "" {
			break
		}
		if w == "--" {
			if i+1 < len(words) {
				pattern = words[i+1]
			}
			break
		}
		if strings.HasPrefix(w, "--") {
			switch w {
			case "--full":
				full = true
			case "--signal", "--uid", "--euid", "--group", "--pgroup", "--session", "--terminal", "--user", "--older", "--newer":
				i++
			}
			continue
		}
		if strings.HasPrefix(w, "-") {
			if strings.Contains(w, "f") {
				full = true
			}
			if valueFlags[w] {
				i++
			}
			continue
		}
		pattern = w
	}
	if pattern == "" {
		return false
	}
	if selfNamePattern(pattern, self) {
		return true
	}
	if !full {
		return false
	}
	p := strings.ToLower(pattern)
	p = strings.TrimSuffix(strings.TrimPrefix(p, "^"), "$")
	p = strings.ReplaceAll(p, ".*", "")
	if p == "" {
		return false
	}
	for _, sp := range self.paths {
		if strings.Contains(sp, p) {
			return true
		}
	}
	return false
}

// wmiKillsSelf reports whether a WMI/CIM command terminates yy: a process
// filter naming yy's PID or image and a Terminate/Delete action.
func wmiKillsSelf(low string, self selfProcess) bool {
	if !strings.Contains(low, "win32_process") && !wmicProcRe.MatchString(low) {
		return false
	}
	terminate := strings.Contains(low, "terminate") || (strings.Contains(low, "wmic") && wmicDeleteRe.MatchString(low))
	if !terminate {
		return false
	}
	for _, m := range wmiPIDRe.FindAllStringSubmatch(low, -1) {
		if n, err := strconv.Atoi(m[1]); err == nil && n == self.pid {
			return true
		}
	}
	for _, m := range wmiNameQuoted.FindAllStringSubmatch(low, -1) {
		for _, g := range m[1:] {
			if g != "" && selfNamePattern(g, self) {
				return true
			}
		}
	}
	for _, m := range wmiNameBare.FindAllStringSubmatch(low, -1) {
		if selfNamePattern(m[1], self) {
			return true
		}
	}
	return false
}

// dotNetKillsSelf reports whether a .NET Process.Kill call names yy by PID
// or image name.
func dotNetKillsSelf(low string, self selfProcess) bool {
	if !strings.Contains(low, ".kill") {
		return false
	}
	for _, m := range getProcByIDRe.FindAllStringSubmatch(low, -1) {
		if n, err := strconv.Atoi(m[1]); err == nil && n == self.pid {
			return true
		}
	}
	for _, m := range getProcByNameRe.FindAllStringSubmatch(low, -1) {
		if selfNamePattern(m[1], self) {
			return true
		}
	}
	return false
}

// selfNamePattern reports whether raw is an image name or wildcard pattern
// that matches one of yy's own names.
func selfNamePattern(raw string, self selfProcess) bool {
	p := strings.ToLower(strings.TrimSpace(raw))
	p = strings.Trim(p, "\"'")
	if p == "" {
		return false
	}
	for _, n := range self.names {
		if p == n {
			return true
		}
		if strings.ContainsAny(p, "*?[") {
			if ok, err := path.Match(p, n); err == nil && ok {
				return true
			}
		}
	}
	return false
}
