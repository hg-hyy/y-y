package tools

import (
	"os"
	"path/filepath"
	"testing"
)

// TestHasGitEntry checks the fast path GitRoot takes before starting git: a
// folder with a .git entry (a folder for a repository, a file for a worktree
// or submodule) anywhere above it is inside a work tree; a folder with none
// is not.
func TestHasGitEntry(t *testing.T) {
	root := t.TempDir()
	if hasGitEntry(root) {
		t.Skip("the temp folder is inside a git work tree")
	}
	if hasGitEntry(filepath.Join(root, "plain")) {
		t.Fatal("hasGitEntry reported a folder with no .git anywhere above it")
	}
	repo := filepath.Join(root, "repo")
	sub := filepath.Join(repo, "a", "b")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(repo, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	if !hasGitEntry(repo) || !hasGitEntry(sub) {
		t.Fatal("hasGitEntry missed a .git folder")
	}
	wt := filepath.Join(root, "wt", "src")
	if err := os.MkdirAll(wt, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "wt", ".git"), []byte("gitdir: x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if !hasGitEntry(wt) {
		t.Fatal("hasGitEntry missed the .git file of a worktree")
	}
}
