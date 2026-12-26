// Batch-delete protection: the paths a shell command deletes and how many
// existing files they hold, so a large delete asks for confirmation in every
// mode but unsafe and the approval dialog can show what would go.
package policy

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// BulkDeleteThreshold is how many existing files one shell command may delete
// before yy asks for confirmation even in auto mode.
const BulkDeleteThreshold = 50

// DeleteTargets returns the paths a shell command names for deletion, as
// written (relative targets are not resolved here): rm targets, PowerShell
// Remove-Item and its aliases, and find -delete paths. A command with no
// delete segment has none, and a tool that is not a command tool has none.
func DeleteTargets(name, argsJSON string) []string {
	if !IsCommandTool(name) {
		return nil
	}
	command := commandText(argsJSON)
	if command == "" {
		return nil
	}
	var out []string
	seen := map[string]bool{}
	add := func(t string) {
		t = strings.TrimSpace(strings.Trim(t, `"'`))
		if t == "" || isCmdSwitch(t) || isShellVarOrGroup(t) || seen[t] {
			return
		}
		seen[t] = true
		out = append(out, t)
	}
	for _, seg := range rmSegments(command) {
		for _, t := range seg.targets {
			add(t)
		}
	}
	for _, loc := range psRemoveWords.FindAllStringIndex(command, -1) {
		start := loc[0]
		if start > 0 {
			prev := command[start-1]
			// "tar -ri" and "charm" are not delete commands.
			if isWordByte(prev) || prev == '-' {
				continue
			}
		}
		rest := command[loc[1]:]
		if end := strings.IndexAny(rest, commandSeparators); end >= 0 {
			rest = rest[:end]
		}
		_, targets := parsePSRemove(rest)
		for _, t := range targets {
			add(t)
		}
	}
	for _, seg := range shellSegments(command) {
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
			add(p)
		}
	}
	return out
}

// isCmdSwitch reports whether t is a cmd.exe switch such as /q or /s, which
// the delete aliases del, erase, rd and rmdir take alongside their paths.
func isCmdSwitch(t string) bool {
	if len(t) != 2 || t[0] != '/' {
		return false
	}
	return strings.ContainsRune("afpqrdsy?h", rune(strings.ToLower(t)[1]))
}

// isShellVarOrGroup reports whether t is a bare shell variable such as $dest
// or a grouping token such as the } that closes a PowerShell if block: the
// shell expands the one and the other ends the statement, so neither names a
// path the command deletes. A variable used inside a path ($HOME\build) still
// reads as a target.
func isShellVarOrGroup(t string) bool {
	if strings.HasPrefix(t, "$") && !strings.ContainsAny(t, `/\`) {
		return true
	}
	return strings.Trim(t, "{}()[]") == ""
}

// DeleteTargetFiles counts the existing files one delete target holds under
// root: a file counts 1, a folder counts the files under it, and a wildcard
// counts every match. A target that is a flag, names a shell variable or does
// not exist counts 0. The count stops at limit.
func DeleteTargetFiles(target, root string, limit int) int {
	if limit <= 0 {
		limit = BulkDeleteThreshold
	}
	t := strings.TrimSpace(strings.Trim(target, `"'`))
	if t == "" || t == "-" || strings.HasPrefix(t, "-") || (strings.HasPrefix(t, "/") && len(t) == 2) {
		return 0
	}
	// Variables and command substitution are expanded by the shell, not here.
	if strings.ContainsAny(t, "$%`~") || strings.Contains(t, "&&") || strings.Contains(t, "||") {
		return 0
	}
	if strings.ContainsAny(t, "*?[") {
		pattern := t
		if !filepath.IsAbs(pattern) {
			if root == "" {
				return 0
			}
			pattern = filepath.Join(root, pattern)
		}
		matches, err := filepath.Glob(pattern)
		if err != nil {
			return 0
		}
		n := 0
		for _, m := range matches {
			n += countPathFiles(m, limit-n)
			if n >= limit {
				return limit
			}
		}
		return n
	}
	p := t
	if !filepath.IsAbs(p) {
		if root == "" {
			return 0
		}
		p = filepath.Join(root, p)
	}
	return countPathFiles(p, limit)
}

// countPathFiles counts the files at p (1 for a file, the files under a
// folder), stopping at limit.
func countPathFiles(p string, limit int) int {
	if limit <= 0 {
		return 0
	}
	info, err := os.Lstat(p)
	if err != nil {
		return 0
	}
	if !info.IsDir() {
		return 1
	}
	n := 0
	_ = filepath.WalkDir(p, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		n++
		if n >= limit {
			return filepath.SkipAll
		}
		return nil
	})
	return n
}

// BulkDeleteFiles counts the existing files a shell command would delete
// under root, stopping at BulkDeleteThreshold.
func BulkDeleteFiles(name, argsJSON, root string) int {
	total := 0
	for _, t := range DeleteTargets(name, argsJSON) {
		total += DeleteTargetFiles(t, root, BulkDeleteThreshold-total)
		if total >= BulkDeleteThreshold {
			return BulkDeleteThreshold
		}
	}
	return total
}
