package sandbox

import (
	"path"
	"runtime"
	"strings"
	"unicode"
)

// normalizePath makes a path or pattern comparable: forward slashes, no
// \\?\ prefix, clean segments, and lower case on Windows where paths ignore
// case.
func normalizePath(p string) string {
	p = strings.TrimSpace(p)
	for _, pre := range []string{`\\?\`, `\\.\`, `//?/`, `//./`} {
		if strings.HasPrefix(p, pre) {
			p = p[len(pre):]
			break
		}
	}
	p = strings.ReplaceAll(p, `\`, "/")
	p = path.Clean(p)
	if runtime.GOOS == "windows" {
		p = strings.ToLower(p)
		// Folding trailing dots/spaces can turn a segment into "..", so
		// clean again after the fold. The fold can also drop a leading "."
		// segment and expose whitespace at the start, which the opening
		// TrimSpace would have removed on a second pass.
		p = strings.TrimSpace(path.Clean(trimWindowsSegments(p)))
	}
	return p
}

// trimWindowsSegments folds trailing dots and spaces out of each path segment:
// Win32 opens "a\.env." and "a\.env " as "a\.env", so a rule naming the file
// must see the folded spelling. Drive roots ("c:") and dot segments are kept.
func trimWindowsSegments(p string) string {
	parts := strings.Split(p, "/")
	for i, part := range parts {
		if part == "" || part == "." || part == ".." {
			continue
		}
		if len(part) == 2 && part[1] == ':' {
			continue
		}
		// Trim trailing dots and any whitespace (TrimSpace at the top of
		// normalizePath strips whole-string whitespace, so a folded dot
		// must not expose a new trailing whitespace that a second pass
		// would remove).
		if trimmed := strings.TrimRightFunc(part, func(r rune) bool { return r == '.' || unicode.IsSpace(r) }); trimmed != "" {
			parts[i] = trimmed
		} else {
			// A segment of only dots and spaces ("...", ". .", " ")
			// folds to nothing on Win32; keep it relative as "." so the
			// trailing segment never survives and clean() drops it.
			parts[i] = "."
		}
	}
	return strings.Join(parts, "/")
}

// isDevicePath reports whether p names a Windows device namespace rather than
// a file under a folder: \\.\PhysicalDrive0, \\?\GLOBALROOT\..., \\?\Volume{...}
// and extended UNC paths. A normal long path \\?\C:\... is not a device.
func isDevicePath(p string) bool {
	low := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(p), "/", `\`))
	if strings.HasPrefix(low, `\\.\`) {
		return true
	}
	if rest, ok := strings.CutPrefix(low, `\\?\`); ok {
		if len(rest) >= 2 && rest[1] == ':' && rest[0] >= 'a' && rest[0] <= 'z' {
			return false
		}
		return true
	}
	return false
}
