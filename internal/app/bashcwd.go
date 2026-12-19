// The bash tool's cwd tracking: when bash.cwd_tracking is on, a plain `cd`
// in one command carries over to the next command of the same turn. The
// command is parsed, not run twice: it is split into its shell segments and
// the last `cd` is applied, as long as the target stays inside the workspace.
// Anything that could leave the workspace (.., an absolute path outside,
// ~, an environment variable) refuses the command and leaves the working
// directory as it was.

package app

import (
	"path/filepath"
	"strings"
)

// bashCwdAfter reads what a bash command does to the working directory for
// the next command. current is the directory the command runs in and root
// is the workspace root. It returns the directory the next command should
// run in, whether the command changed it, and a refusal text when a cd would
// leave the workspace.
func bashCwdAfter(current, root, command string) (next string, changed bool, refused string) {
	cwd := current
	for _, tokens := range shellSegments(command) {
		dir, isCD, bad := parseCD(tokens)
		if !isCD {
			continue
		}
		if bad != "" {
			return "", false, bad
		}
		if dir == "" || dir == "~" || strings.HasPrefix(dir, "~") ||
			strings.ContainsAny(dir, "$`") || strings.Contains(dir, "*") || strings.Contains(dir, "?") {
			return "", false, "cd " + dir + " is outside the workspace"
		}
		target := dir
		if !filepath.IsAbs(target) {
			target = filepath.Join(cwd, target)
		}
		target = filepath.Clean(target)
		if !pathWithinRoot(root, target) {
			return "", false, "cd " + dir + " is outside the workspace"
		}
		cwd = target
		changed = true
	}
	return cwd, changed, ""
}

// parseCD reports whether one shell segment is a cd command, returning its
// directory. Flags like -L and -P are skipped; more than one directory or no
// directory is refused, since the target cannot be checked.
func parseCD(tokens []string) (dir string, isCD bool, refused string) {
	if len(tokens) == 0 || tokens[0] != "cd" {
		return "", false, ""
	}
	var rest []string
	for _, a := range tokens[1:] {
		if a == "--" {
			continue
		}
		if strings.HasPrefix(a, "-") && a != "-" && !strings.HasPrefix(a, "--") {
			continue
		}
		rest = append(rest, a)
	}
	if len(rest) == 0 {
		return "", true, "cd with no directory is outside the workspace"
	}
	if len(rest) > 1 {
		return "", true, "cd " + strings.Join(rest, " ") + " is not a single directory"
	}
	return rest[0], true, ""
}

// shellSegments splits a command into its simple commands on &&, ||, ;, | and
// newlines outside quotes, keeping each segment's tokens with quoted runs
// joined into one token.
func shellSegments(command string) [][]string {
	var segs [][]string
	var cur []string
	var b strings.Builder
	inToken := false
	var quote rune
	flushToken := func() {
		if inToken {
			cur = append(cur, b.String())
			b.Reset()
			inToken = false
		}
	}
	flushSeg := func() {
		flushToken()
		if len(cur) > 0 {
			segs = append(segs, cur)
			cur = nil
		}
	}
	runes := []rune(command)
	for i := 0; i < len(runes); i++ {
		r := runes[i]
		if quote != 0 {
			if r == quote {
				quote = 0
				continue
			}
			b.WriteRune(r)
			inToken = true
			continue
		}
		switch {
		case r == '\'' || r == '"':
			quote = r
			inToken = true
		case r == ' ' || r == '\t' || r == '\r':
			flushToken()
		case r == ';' || r == '\n':
			flushSeg()
		case r == '&' && i+1 < len(runes) && runes[i+1] == '&':
			i++
			flushSeg()
		case r == '|' && i+1 < len(runes) && runes[i+1] == '|':
			i++
			flushSeg()
		case r == '|':
			flushSeg()
		default:
			b.WriteRune(r)
			inToken = true
		}
	}
	flushSeg()
	return segs
}

// pathWithinRoot reports whether p is root itself or inside it.
func pathWithinRoot(root, p string) bool {
	root = filepath.Clean(root)
	p = filepath.Clean(p)
	rel, err := filepath.Rel(root, p)
	if err != nil || filepath.IsAbs(rel) {
		return false
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)))
}
