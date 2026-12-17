package tools

import (
	"context"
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
