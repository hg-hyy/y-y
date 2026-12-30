// Worktree branch naming and rollback: auto-named branches for new
// worktrees (yy/<base>-<8 hex>) and what a failed git worktree add leaves
// behind (a branch it made, a worktree registration, a folder).
package app

import (
	"crypto/rand"
	"encoding/hex"
	"os"
	"strings"
	"time"
)

// rollbackWorktreeAdd undoes what a failed git worktree add left behind:
// the branch this call created (never one that existed before), the
// worktree registration for dir, and dir itself. It returns the failures
// joined, empty when everything was cleaned up.
func rollbackWorktreeAdd(sid, root, dir, branch string, branchExisted bool) string {
	var errs []string
	if !branchExisted && worktreeBranchExists(root, branch) {
		if _, err := runGit(root, "branch", "-D", branch); err != nil {
			errs = append(errs, err.Error())
		}
	}
	if worktreeListed(root, dir) {
		if _, err := runGit(root, "worktree", "remove", "--force", dir); err != nil {
			_, _ = runGit(root, "worktree", "prune")
			errs = append(errs, err.Error())
		}
	}
	if validWorktreeDir(sid, dir) {
		if _, err := os.Stat(dir); err == nil {
			if err := os.RemoveAll(dir); err != nil {
				errs = append(errs, err.Error())
			}
		}
	}
	return strings.Join(errs, "; ")
}

// worktreeListed reports whether git lists dir as a worktree of root.
func worktreeListed(root, dir string) bool {
	out, err := runGit(root, "worktree", "list", "--porcelain")
	if err != nil {
		return false
	}
	for _, line := range strings.Split(out, "\n") {
		if p, ok := strings.CutPrefix(strings.TrimSpace(line), "worktree "); ok && sameCleanPath(p, dir) {
			return true
		}
	}
	return false
}

// autoWorktreeBranch names a new worktree branch from its base:
// yy/<base>-<8 hex>. The base is lowercased, '/' becomes '-', anything
// outside [a-z0-9._-] is dropped and the slug is kept to 24 characters
// (empty or all dropped: "task"); the random suffix keeps two worktrees
// from the same base apart. A name already taken in root is replaced (up
// to 5 tries); with no root to ask, the random suffix alone is trusted.
func autoWorktreeBranch(root, base string) string {
	return autoWorktreeBranchNamed(base, func(name string) bool {
		return root != "" && worktreeBranchExists(root, name)
	})
}

// autoWorktreeBranchKnown is autoWorktreeBranch with the repository's
// branches already at hand (the cached git facts): picking a base at the
// composer must not start git on the window's thread to check that the
// random name is free.
func autoWorktreeBranchKnown(root, base string, bases []string) string {
	return autoWorktreeBranchNamed(base, func(name string) bool {
		if root == "" {
			return false
		}
		for _, b := range bases {
			if b == name {
				return true
			}
		}
		return false
	})
}

// autoWorktreeBranchNamed builds yy/<slug>-<8 hex>, replacing a name taken
// reports as taken (up to five tries).
func autoWorktreeBranchNamed(base string, taken func(name string) bool) string {
	slug := worktreeBranchSlug(base)
	for i := 0; i < 5; i++ {
		name := "yy/" + slug + "-" + randomHex(4)
		if !validWorktreeBranch(name) {
			continue
		}
		if !taken(name) {
			return name
		}
	}
	return "yy/" + slug + "-" + randomHex(4)
}

// worktreeBranchSlug turns a base name into the branch-name part of an
// auto-named worktree branch: plain lowercase letters, digits, '.', '_'
// and '-' with no leading, trailing or doubled separators.
func worktreeBranchSlug(base string) string {
	var b strings.Builder
	var prev byte
	for _, r := range strings.ToLower(strings.TrimSpace(base)) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '_':
			b.WriteRune(r)
			prev = byte(r)
		case r == '-', r == '/':
			if b.Len() > 0 && prev != '-' && prev != '.' {
				b.WriteByte('-')
				prev = '-'
			}
		case r == '.':
			if b.Len() > 0 && prev != '.' && prev != '-' {
				b.WriteByte('.')
				prev = '.'
			}
		}
	}
	s := strings.Trim(b.String(), "-.")
	if len(s) > 24 {
		s = strings.Trim(s[:24], "-.")
	}
	if s == "" {
		return "task"
	}
	return s
}

// randomHex returns n random bytes as hex from crypto/rand; when the read
// fails (practically never) the clock fills in, so a name is still made.
func randomHex(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		now := time.Now().UnixNano()
		for i := range b {
			b[i] = byte(now >> (8 * i))
		}
	}
	return hex.EncodeToString(b)
}
