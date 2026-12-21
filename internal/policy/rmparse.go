// Deletion redline parsing: rm segments, PowerShell Remove-Item, find and
// xargs delete forms, and command argument splitting.
package policy

import (
	"regexp"
	"strings"
)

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
		if IsUnboundedTarget(token) || isWholeDirTarget(token) {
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
			// Quotes are grouping syntax, not part of the path: drop them so
			// "C:\Program Files", "$USERPROFILE"/.. and '$HOME' all read as
			// one plain target.
			raw = strings.NewReplacer(`"`, "", `'`, "").Replace(raw)
			token := strings.Trim(raw, ",}")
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

// deletePrograms are the command names that delete files or trees.
var deletePrograms = map[string]bool{
	"rm": true, "ri": true, "del": true, "erase": true, "rd": true, "rmdir": true,
	"remove-item": true, "unlink": true, "shred": true,
}

// firstCommandWord returns the index of the first non-operator token of a
// shell segment, or -1 when the segment is empty.
func firstCommandWord(seg []shellToken) int {
	for i := 0; i < len(seg); i++ {
		if !seg[i].op {
			return i
		}
	}
	return -1
}

func segmentArgs(seg []shellToken, start int) []string {
	var out []string
	for _, t := range seg[start+1:] {
		if !t.op {
			out = append(out, t.text)
		}
	}
	return out
}

// findIsIrreversible reports whether text runs find with -delete or an
// -exec delete against an unbounded target (find / -delete, find /home -type f
// -delete, find / -exec rm -rf {} +). A find over a bounded folder stays
// dangerous (ASK), not prohibited.
func findIsIrreversible(text string) bool {
	for _, seg := range shellSegments(text) {
		start := firstCommandWord(seg)
		if start < 0 || shellBase(seg[start].text) != "find" {
			continue
		}
		args := segmentArgs(seg, start)
		if !findDeletes(args) {
			continue
		}
		paths := findPaths(args)
		if len(paths) == 0 {
			paths = []string{"."}
		}
		for _, p := range paths {
			if IsUnboundedTarget(p) {
				return true
			}
		}
	}
	return false
}

// findDeletes reports whether find arguments ask to delete: -delete, or
// -exec/-execdir/-ok/-okdir followed by a delete program.
func findDeletes(args []string) bool {
	for i := 0; i < len(args); i++ {
		a := strings.ToLower(args[i])
		if a == "-delete" {
			return true
		}
		switch a {
		case "-exec", "-execdir", "-ok", "-okdir":
			if i+1 < len(args) && deletePrograms[shellBase(args[i+1])] {
				return true
			}
		}
	}
	return false
}

// findPaths returns the leading path arguments of find, stopping at the
// first expression token.
func findPaths(args []string) []string {
	var paths []string
	for _, a := range args {
		switch strings.ToLower(a) {
		case "-l", "-h", "-p":
			continue
		}
		if strings.HasPrefix(a, "-") || a == "(" || a == "!" || a == ")" || a == "," {
			break
		}
		paths = append(paths, a)
	}
	return paths
}

// xargsIsIrreversible reports whether text pipes into xargs running a
// recursive delete (xargs rm -rf): the targets come from stdin, so there is
// no literal target token for rmSegments to judge and the scope is unbounded
// by construction.
func xargsIsIrreversible(text string) bool {
	for _, seg := range shellSegments(text) {
		start := firstCommandWord(seg)
		if start < 0 || shellBase(seg[start].text) != "xargs" {
			continue
		}
		args := segmentArgs(seg, start)
		i := 0
		for i < len(args) && strings.HasPrefix(args[i], "-") {
			// Options that take a value (-I, -n, -P, -L, -d, -s, -a, -E)
			// consume the next token.
			opt := strings.TrimLeft(args[i], "-")
			if len(opt) == 1 && strings.ContainsRune("InPLdsaE", rune(opt[0])) && i+1 < len(args) {
				i += 2
				continue
			}
			i++
		}
		if i >= len(args) || !deletePrograms[shellBase(args[i])] {
			continue
		}
		for _, a := range args[i+1:] {
			if a == "/s" || a == "/S" || strings.EqualFold(a, "--recursive") {
				return true
			}
			if len(a) >= 2 && a[0] == '-' && a[1] != '-' && strings.ContainsAny(a[1:], "rR") {
				return true
			}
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
