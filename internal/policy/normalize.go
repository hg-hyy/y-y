// Red-line normalization: the same destructive action written with an
// executable suffix, a PowerShell alias, a pipeline or a .NET static call must
// reach the same verdict as its canonical spelling. The rules stay pure text
// heuristics, but a spelling change alone is no longer a way past them.
package policy

import (
	"regexp"
	"strings"
)

// execSuffixRe strips a Windows executable suffix from a command name in
// command position: "shutdown.exe /s" reads as "shutdown /s" and
// "format.com C:" as "format C:". Only the word right after the start of the
// line or a separator is touched, so a URL such as https://evil.com keeps its
// dots.
var execSuffixRe = regexp.MustCompile("(?i)(^|[\\s;|&('\"`])((?:[a-z]:[\\\\/]?)?(?:[\\w.-]+[\\\\/])*[\\w-]+)\\.(exe|com|cmd|bat)\\b")

// normalizeCommandText folds executable suffixes so the red-line patterns see
// the command name itself, not its wrapper file name.
func normalizeCommandText(text string) string {
	return execSuffixRe.ReplaceAllString(text, "$1$2")
}

// protectedPrefixes name user or system data roots. A destructive raw API
// aimed at anything inside them is a red line, while the same call on a
// bounded build folder stays in the dangerous tier.
var protectedPrefixes = []string{
	"c:/users/", "/home/", "/root/", "/etc/", "/usr/", "/var/", "/boot/",
	"c:/windows/", "c:/program files", "c:/programdata/",
	"$userprofile/", "$home/", "$homepath/", "$appdata/", "$systemroot/",
	"$windir/", "$programfiles/", "$programfiles(x86)/", "$systemdrive/",
}

// protectedDataTarget reports whether a path names user or system data rather
// than a bounded work folder: an unbounded target, or anything inside a user
// profile, a system directory or the Windows/Program Files tree.
func protectedDataTarget(token string) bool {
	if IsUnboundedTarget(token) {
		return true
	}
	t := strings.TrimSpace(token)
	t = strings.Trim(t, "\"'")
	t = strings.ToLower(strings.ReplaceAll(t, "\\", "/"))
	if t == "" {
		return false
	}
	t = canonicalLeadingVar(t)
	t = strings.TrimSuffix(strings.TrimRight(t, "/"), "/*")
	t = cleanTargetPath(t)
	// Git Bash spells a Windows drive as /c/...; judge it as C:/...
	if len(t) >= 4 && t[0] == '/' && t[2] == '/' && t[1] >= 'a' && t[1] <= 'z' {
		t = string(t[1]) + ":" + t[2:]
	}
	for _, prefix := range protectedPrefixes {
		if t == strings.TrimSuffix(prefix, "/") || strings.HasPrefix(t, prefix) {
			return true
		}
	}
	return false
}

// clearContentWord finds PowerShell's in-place truncation cmdlet, the shell
// spelling of truncate -s 0.
var clearContentWord = regexp.MustCompile(`(?i)\bclear-content\b`)

// clearContentIsIrreversible reports whether Clear-Content targets user or
// system data. A bounded file still asks (DangerousCommandPatterns).
func clearContentIsIrreversible(text string) bool {
	for _, loc := range clearContentWord.FindAllStringIndex(text, -1) {
		rest := text[loc[1]:]
		if end := strings.IndexAny(rest, commandSeparators); end >= 0 {
			rest = rest[:end]
		}
		_, targets := parsePSRemove(rest)
		for _, target := range targets {
			if protectedDataTarget(target) {
				return true
			}
		}
	}
	return false
}

// dotNetDeleteRe finds the .NET static delete APIs, which bypass every shell
// heuristic: [System.IO.File]::Delete(path) and
// [System.IO.Directory]::Delete(path, recursive).
var dotNetDeleteRe = regexp.MustCompile(`(?i)\[(?:system\.)?io\.(?:file|directory)\]::delete\s*\(([^)]*)\)`)

// dotNetDeleteIsIrreversible reports whether a .NET delete call removes user
// or system data, or recurses with a target that cannot be read from the
// text. A bounded directory delete stays dangerous.
func dotNetDeleteIsIrreversible(text string) bool {
	for _, m := range dotNetDeleteRe.FindAllStringSubmatch(text, -1) {
		args := m[1]
		path := firstQuotedArg(args)
		if path == "" {
			// The target is built at run time: a recursive directory delete
			// cannot be bounded from the text, so it is refused.
			if strings.Contains(strings.ToLower(args), "$true") {
				return true
			}
			continue
		}
		if protectedDataTarget(path) {
			return true
		}
	}
	return false
}

// firstQuotedArg returns the first single- or double-quoted string in args.
func firstQuotedArg(args string) string {
	for i := 0; i < len(args); i++ {
		q := args[i]
		if q != '\'' && q != '"' {
			continue
		}
		if end := strings.IndexByte(args[i+1:], q); end >= 0 {
			return args[i+1 : i+1+end]
		}
		return ""
	}
	return ""
}

// listRecurseWords are the PowerShell/cmd listing commands whose -Recurse
// walks a whole tree. Piped into a delete command the recursion comes from
// the upstream stage, so the delete's own arguments look bounded.
var listRecurseWords = map[string]bool{
	"get-childitem": true, "gci": true, "dir": true, "ls": true,
	"get-item": true, "gi": true,
}

// pipelineDeleteIsIrreversible reports whether a pipeline lists an unbounded
// tree recursively and feeds it into a delete or truncate command:
// Get-ChildItem C:\Users\Alice -Recurse | Remove-Item -Force and
// gci ... | ri -Force delete the whole profile without any delete command
// naming -Recurse.
func pipelineDeleteIsIrreversible(text string) bool {
	for _, stages := range pipeStages(text) {
		listed := false
		for _, stage := range stages {
			words := strings.Fields(stage)
			if len(words) == 0 {
				continue
			}
			base := shellBase(words[0])
			if listed && (deletePrograms[base] || base == "clear-content") {
				return true
			}
			if listRecurseWords[base] {
				rec, targets := parsePSRemove(strings.Join(words[1:], " "))
				if rec && (rmSegment{targets: targets}).hasUnboundedTarget() {
					listed = true
				}
			}
		}
	}
	return false
}

// pipeStages splits text into pipelines, each a list of simple-command stage
// strings. Stages end at | (or ||); a pipeline ends at ; & && or a newline.
// Quotes keep their text together so a path with spaces stays one word.
func pipeStages(text string) [][]string {
	var pipelines [][]string
	var stages []string
	var b strings.Builder
	quote := byte(0)
	endStage := func() {
		if s := strings.TrimSpace(b.String()); s != "" {
			stages = append(stages, s)
		}
		b.Reset()
	}
	endPipe := func() {
		endStage()
		if len(stages) > 0 {
			pipelines = append(pipelines, stages)
			stages = nil
		}
	}
	for i := 0; i < len(text); i++ {
		c := text[i]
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
		case '|':
			if i+1 < len(text) && text[i+1] == '|' {
				i++
				endPipe()
				continue
			}
			endStage()
		case ';', '\n', '\r':
			endPipe()
		case '&':
			if i+1 < len(text) && text[i+1] == '&' {
				i++
			}
			endPipe()
		default:
			b.WriteByte(c)
		}
	}
	endPipe()
	return pipelines
}
