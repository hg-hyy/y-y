package tools

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
	"yy/internal/procjob"
)

// GitRoot returns the root of the git repository that holds dir, or "" when
// dir is not inside one (or git is not installed). fsmonitor is turned off so
// a repository's own config cannot run a command just by being looked at.
func GitRoot(dir string) string {
	if strings.TrimSpace(dir) == "" {
		return ""
	}
	// A folder with no .git entry anywhere above it is not in a work tree:
	// say so without starting git, which costs about 0.1s on Windows and
	// runs on the UI thread whenever a chat's folder is resolved.
	if !hasGitEntry(dir) {
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", "-c", "core.fsmonitor=false", "rev-parse", "--show-toplevel")
	cmd.Dir = dir
	procjob.Prepare(cmd)
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	root := strings.TrimSpace(string(out))
	if root == "" {
		return ""
	}
	if abs, err := filepath.Abs(root); err == nil {
		root = abs
	}
	return filepath.Clean(root)
}

// hasGitEntry reports whether dir or any folder above it holds a .git entry,
// a folder for a repository or a file for a worktree or submodule.
func hasGitEntry(dir string) bool {
	p := filepath.Clean(dir)
	if abs, err := filepath.Abs(p); err == nil {
		p = abs
	}
	for {
		if _, err := os.Stat(filepath.Join(p, ".git")); err == nil {
			return true
		}
		parent := filepath.Clean(filepath.Dir(p))
		if parent == p {
			return false
		}
		p = parent
	}
}
