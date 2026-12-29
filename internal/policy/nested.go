// Nested command expansion: a command started through Start-Process carries
// its real command line in -ArgumentList, where the red-line patterns and the
// shell write check never saw it. Rebuild the inner command line so the same
// checks judge what would actually run.
package policy

import "strings"

// startProcessFlags are the Start-Process parameters. A token naming one ends
// an open -ArgumentList value list.
var startProcessFlags = map[string]bool{
	"-filepath": true, "-path": true, "-argumentlist": true, "-args": true,
	"-workingdirectory": true, "-windowstyle": true, "-verb": true,
	"-redirectstandardoutput": true, "-redirectstandarderror": true,
	"-redirectstandardinput": true, "-credential": true, "-environment": true,
	"-wait": true, "-nonewwindow": true, "-passthru": true,
	"-loaduserprofile": true, "-usenewenvironment": true,
}

// startProcessSwitches are the Start-Process parameters that take no value.
var startProcessSwitches = map[string]bool{
	"-wait": true, "-nonewwindow": true, "-passthru": true,
	"-loaduserprofile": true, "-usenewenvironment": true,
}

// startProcessCommands returns the command lines the Start-Process (or its
// alias saps) invocations in text would run: the program plus its argument
// list, with PowerShell's comma and @(...) array spelling folded to spaces.
func startProcessCommands(text string) []string {
	var out []string
	for _, seg := range shellSegments(text) {
		start := firstCommandWord(seg)
		if start < 0 {
			continue
		}
		base := shellBase(seg[start].text)
		if base != "start-process" && base != "saps" {
			continue
		}
		if inner := buildStartProcess(seg[start+1:]); inner != "" {
			out = append(out, inner)
		}
	}
	return out
}

// buildStartProcess rebuilds the inner command line of one Start-Process call
// from its tokens. It returns "" when no program could be read.
func buildStartProcess(args []shellToken) string {
	var prog string
	var list []string
	inList := false
	for i := 0; i < len(args); i++ {
		t := args[i]
		if t.op {
			continue
		}
		low := strings.ToLower(t.text)
		name, val, hasVal := splitPSFlag(t.text)
		if hasVal && startProcessFlags[name] {
			inList = false
			if name == "-filepath" || name == "-path" {
				if prog == "" {
					prog = val
				}
			} else if name == "-argumentlist" || name == "-args" {
				list = append(list, val)
			}
			continue
		}
		if startProcessFlags[low] {
			inList = false
			switch {
			case low == "-filepath" || low == "-path":
				if i+1 < len(args) && !args[i+1].op {
					prog = args[i+1].text
					i++
				}
			case low == "-argumentlist" || low == "-args":
				inList = true
			case !startProcessSwitches[low] && i+1 < len(args) && !args[i+1].op:
				i++
			}
			continue
		}
		if inList {
			list = append(list, t.text)
			continue
		}
		if strings.HasPrefix(low, "-") {
			continue
		}
		if prog == "" {
			prog = t.text
			continue
		}
		list = append(list, t.text)
		inList = true
	}
	if prog == "" {
		return ""
	}
	argText := normalizeStartProcessArgs(strings.Join(list, " "))
	if argText == "" {
		return prog
	}
	return prog + " " + argText
}

// dangerousText matches the dangerous-command patterns against text and the
// commands any Start-Process call in it would run.
func dangerousText(text string, depth int) bool {
	text, unresolved := resolvePSDynamic(text)
	if unresolved {
		// A command name built at run time cannot be judged by any rule;
		// asking the user is the only safe tier left.
		return true
	}
	for _, pattern := range DangerousCommandPatterns {
		if pattern.MatchString(text) {
			return true
		}
	}
	if depth >= 3 {
		return false
	}
	for _, decoded := range decodedPayloads(text) {
		if dangerousText(normalizeCommandText(decoded), depth+1) {
			return true
		}
	}
	for _, inner := range startProcessCommands(text) {
		if dangerousText(normalizeCommandText(inner), depth+1) {
			return true
		}
	}
	return false
}

// splitPSFlag splits a PowerShell parameter spelled -Name:value or
// -Name=value into its lowercased name, its value and whether one was given.
func splitPSFlag(token string) (name, value string, ok bool) {
	if len(token) < 2 || token[0] != '-' {
		return "", "", false
	}
	body := token[1:]
	sep := strings.IndexAny(body, ":=")
	if sep <= 0 {
		return "", "", false
	}
	return strings.ToLower("-" + body[:sep]), body[sep+1:], true
}

// normalizeStartProcessArgs folds PowerShell's argument array spelling
// ("/c","copy",... or @('/c','copy',...)) into one plain argument string.
func normalizeStartProcessArgs(s string) string {
	s = strings.TrimSpace(s)
	s = strings.Trim(s, `"'`)
	if strings.HasPrefix(s, "@(") && strings.HasSuffix(s, ")") {
		s = s[2 : len(s)-1]
	}
	s = strings.ReplaceAll(s, ",", " ")
	return strings.Join(strings.Fields(s), " ")
}
