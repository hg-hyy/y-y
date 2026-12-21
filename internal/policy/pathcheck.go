// Path resolution for the shell write check: whether a path token names a
// location outside the workspace, home-variable expansion and path helpers.
package policy

import (
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
)

var (
	drivePath  = regexp.MustCompile(`^[A-Za-z]:[\\/]`)
	gitBashAbs = regexp.MustCompile(`^/([A-Za-z])/(.*)$`)
)

// pathOutsideWorkspace reports whether a path token names a location outside
// root. Relative paths are resolved against root; ~ and well-known home
// variables are expanded; device names and URLs are ignored. An unresolved
// variable that carries a path (a slash or "..") is treated as outside:
// guessing "inside" would let $USERPROFILE\.. pass.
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
	// dd names its output as of=PATH; strip the key so the path is judged.
	if strings.HasPrefix(low, "of=") {
		p = p[len("of="):]
		if p == "" {
			return false
		}
	}
	if expanded, ok := expandHomePath(p); ok {
		p = expanded
	} else if strings.HasPrefix(p, "$") || strings.HasPrefix(p, "%") {
		return unresolvedVarOutside(p)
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

// unresolvedVarOutside reports whether an unexpanded variable token names a
// path that cannot be proven inside the workspace. A bare $VAR (no path
// syntax) stays unjudged; one with ".." or a path separator is outside.
func unresolvedVarOutside(p string) bool {
	_, rest, ok := splitLeadingVar(p)
	if !ok {
		return false
	}
	rest = strings.ReplaceAll(rest, "\\", "/")
	return strings.HasPrefix(rest, "/") || strings.Contains(rest, "..")
}

// splitLeadingVar splits a leading variable token from the rest of p,
// preserving the original spelling: "$env:USERPROFILE\\x" returns
// ("$env:USERPROFILE", "\\x", true). It accepts $NAME, $env:NAME, ${...} and
// %NAME%.
func splitLeadingVar(p string) (prefix, rest string, ok bool) {
	if strings.HasPrefix(p, "${") {
		if end := strings.Index(p, "}"); end > 2 {
			return p[:end+1], p[end+1:], true
		}
		return "", p, false
	}
	if strings.HasPrefix(p, "%") {
		if end := strings.Index(p[1:], "%"); end >= 1 {
			return p[:end+2], p[end+2:], true
		}
		return "", p, false
	}
	if strings.HasPrefix(p, "$") {
		i := 1
		if len(p) >= 5 && strings.EqualFold(p[1:5], "env:") {
			i = 5
		}
		start := i
		for i < len(p) && (isWordByte(p[i]) || p[i] == '(' || p[i] == ')') {
			i++
		}
		if i == start {
			return "", p, false
		}
		return p[:i], p[i:], true
	}
	return "", p, false
}

// expandHomePath expands a leading ~ or a home variable to the home folder.
// Every common spelling counts: ~, $HOME, ${HOME}, $env:HOME, %HOME%,
// $USERPROFILE, ${USERPROFILE}, $env:USERPROFILE, ${env:USERPROFILE},
// %USERPROFILE% and the HOMEPATH forms. It reports false when nothing matched.
func expandHomePath(p string) (string, bool) {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return p, false
	}
	if p == "~" {
		return home, true
	}
	if strings.HasPrefix(p, "~/") || strings.HasPrefix(p, `~\`) {
		return filepath.Join(home, p[2:]), true
	}
	prefix, rest, ok := splitLeadingVar(p)
	if !ok {
		return p, false
	}
	switch canonicalRootVar(prefix) {
	case "$userprofile", "$home", "$homepath":
		rest = strings.TrimLeft(rest, `/\`)
		if rest == "" {
			return home, true
		}
		return filepath.Join(home, rest), true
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
