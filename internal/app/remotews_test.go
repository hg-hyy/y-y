package app

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// makeSymlink creates a directory symlink (falling back to a Windows
// junction) and reports whether the machine allowed it.
func makeSymlink(t *testing.T, target, link string) bool {
	t.Helper()
	if err := os.Symlink(target, link); err == nil {
		return true
	}
	if _, err := exec.Command("cmd", "/c", "mklink", "/J", link, target).CombinedOutput(); err == nil {
		return true
	}
	t.Logf("cannot create a symlink on this machine; symlink checks skipped")
	return false
}

// TestWSTreeFiltersBoundsAndPaths covers yy_ws_tree: sensitive files, .git
// internals and symlinks never appear; depth and entry limits truncate with
// the flag; absolute paths, traversal and symlinks that resolve outside the
// workspace root are refused; and only folders can be listed.
func TestWSTreeFiltersBoundsAndPaths(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "m", Theme: "dark"})
	ws := a.defaultWorkspace()
	if ws == "" {
		t.Fatal("default workspace unavailable")
	}
	write := func(rel, body string) {
		t.Helper()
		p := filepath.Join(ws, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("README.md", "hi")
	write("src/main.go", "package main")
	write("src/sub/deep.txt", "deep")
	write(".env", "SECRET=1")
	write(".env.local", "SECRET=2")
	write("id_rsa", "key")
	write("key.pem", "key")
	write("credentials.json", "{}")
	write(".git/config", "[core]")
	write(".git/HEAD", "ref: refs/heads/main")
	write(".ssh/id_ed25519", "key")
	write(".aws/credentials", "key")
	write("sub/.npmrc", "token=x")
	write("d1/d2/d3/d4/d5/file.txt", "deep")
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "outside.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	hasLinkOut := makeSymlink(t, outside, filepath.Join(ws, "link-out"))
	hasLinkIn := makeSymlink(t, filepath.Join(ws, "src"), filepath.Join(ws, "link-in"))

	host := &appRemoteHost{a: a}
	res, err := host.WSTree(context.Background(), "", 1)
	if err != nil {
		t.Fatalf("WSTree root: %v", err)
	}
	if res.Path != "" || res.Depth != 1 || res.Truncated {
		t.Fatalf("root result = %+v", res)
	}
	var got []string
	for _, e := range res.Entries {
		got = append(got, e.Path)
	}
	want := "README.md,d1,src,sub"
	if strings.Join(got, ",") != want {
		t.Fatalf("root entries = %v, want %v (sensitive, .git and symlinks excluded)", got, want)
	}
	for _, e := range res.Entries {
		if e.Path == "src" && !e.Dir {
			t.Fatalf("src is not marked as a folder")
		}
		if e.Path == "README.md" && e.Dir {
			t.Fatalf("README.md is marked as a folder")
		}
	}

	// Depth 2 lists children of folders but never below the requested depth.
	res, err = host.WSTree(context.Background(), "", 2)
	if err != nil {
		t.Fatalf("WSTree depth 2: %v", err)
	}
	var paths []string
	for _, e := range res.Entries {
		paths = append(paths, e.Path)
	}
	joined := strings.Join(paths, ",")
	for _, wantPath := range []string{"README.md", "src", "src/main.go", "src/sub"} {
		if !strings.Contains(","+joined+",", ","+wantPath+",") {
			t.Fatalf("depth 2 entries %v lack %q", paths, wantPath)
		}
	}
	for _, bad := range []string{".git", ".env", "id_rsa", "key.pem", "credentials", ".ssh", ".aws", ".npmrc", "link-out", "link-in", "outside.txt"} {
		if strings.Contains(joined, bad) {
			t.Fatalf("tree leaks %q: %v", bad, paths)
		}
	}

	// Depth is clamped to the maximum: d5 and its file are beyond it.
	res, err = host.WSTree(context.Background(), "", 99)
	if err != nil {
		t.Fatalf("WSTree deep: %v", err)
	}
	if res.Depth != 4 {
		t.Fatalf("depth = %d, want clamped to 4", res.Depth)
	}
	for _, e := range res.Entries {
		if strings.Contains(e.Path, "d5") {
			t.Fatalf("entry %q goes past the depth limit: %+v", e.Path, res.Entries)
		}
	}

	// Listing a subfolder returns paths relative to the workspace root.
	res, err = host.WSTree(context.Background(), "src", 1)
	if err != nil {
		t.Fatalf("WSTree src: %v", err)
	}
	if res.Path != "src" || len(res.Entries) != 2 || res.Entries[0].Path != "src/main.go" || res.Entries[1].Path != "src/sub" || !res.Entries[1].Dir {
		t.Fatalf("src entries = %+v", res)
	}

	// A file is not a folder.
	if _, err := host.WSTree(context.Background(), "README.md", 1); err == nil || !strings.Contains(err.Error(), "not a folder") {
		t.Fatalf("WSTree file = %v, want not a folder", err)
	}

	// Traversal, absolute paths, drive paths, sensitive names and symlinks
	// resolving outside the root are refused without leaking the path.
	badPaths := []string{"../outside", "src/../../outside", "/etc", "C:/Windows", `\\server\share`, "src/../src", ".git", ".env"}
	if hasLinkOut {
		badPaths = append(badPaths, "link-out")
	}
	for _, p := range badPaths {
		if _, err := host.WSTree(context.Background(), p, 1); err == nil {
			t.Fatalf("path %q was accepted", p)
		} else if strings.Contains(err.Error(), ws) || strings.Contains(err.Error(), outside) {
			t.Fatalf("error for %q leaks a path: %v", p, err)
		}
	}
	if hasLinkIn {
		// A symlink that stays inside the root is not listed either.
		res, err = host.WSTree(context.Background(), "", 1)
		if err != nil {
			t.Fatalf("WSTree with links: %v", err)
		}
		for _, e := range res.Entries {
			if e.Path == "link-in" || e.Path == "link-out" {
				t.Fatalf("tree lists symlink %q: %+v", e.Path, res.Entries)
			}
		}
	}

	// The entry limit truncates with the flag.
	many := filepath.Join(ws, "many")
	if err := os.MkdirAll(many, 0o755); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 410; i++ {
		name := filepath.Join(many, fmt.Sprintf("f%03d.txt", i))
		if err := os.WriteFile(name, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	res, err = host.WSTree(context.Background(), "many", 1)
	if err != nil {
		t.Fatalf("WSTree many: %v", err)
	}
	if len(res.Entries) != 400 || !res.Truncated {
		t.Fatalf("many entries = %d truncated = %v, want 400 and true", len(res.Entries), res.Truncated)
	}

	// Canceled and expired calls answer explicit errors without a path.
	cctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := host.WSTree(cctx, "", 1); err == nil || !strings.Contains(err.Error(), "canceled") {
		t.Fatalf("canceled tree = %v, want workspace canceled", err)
	}
	dctx, dcancel := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	defer dcancel()
	if _, err := host.WSTree(dctx, "", 1); err == nil || !strings.Contains(err.Error(), "timed out") {
		t.Fatalf("expired tree = %v, want workspace timed out", err)
	}
}

func runGitTest(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=Test", "GIT_AUTHOR_EMAIL=test@example.com",
		"GIT_COMMITTER_NAME=Test", "GIT_COMMITTER_EMAIL=test@example.com",
		"GIT_TERMINAL_PROMPT=0",
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// TestWSGitStates covers yy_ws_git: a folder that is not a repository is an
// empty state, a clean and dirty repository report branch, dirty count and
// the newest commit, upstream ahead/behind are counted, a detached HEAD is
// flagged, and the summary writes nothing to the workspace.
func TestWSGitStates(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "m", Theme: "dark"})
	ws := a.defaultWorkspace()
	if ws == "" {
		t.Fatal("default workspace unavailable")
	}
	if err := os.MkdirAll(ws, 0o755); err != nil {
		t.Fatal(err)
	}
	host := &appRemoteHost{a: a}

	// Not a repository: an empty state, not an error.
	res, err := host.WSGit(context.Background())
	if err != nil {
		t.Fatalf("WSGit non-repo: %v", err)
	}
	if res.IsRepo || res.Branch != "" || res.Dirty != 0 || res.Commit != "" {
		t.Fatalf("non-repo = %+v, want is_repo false", res)
	}

	// Clean repository with one commit.
	runGitTest(t, ws, "init", "-q")
	runGitTest(t, ws, "checkout", "-q", "-b", "main")
	if err := os.WriteFile(filepath.Join(ws, "a.txt"), []byte("one"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGitTest(t, ws, "add", "a.txt")
	runGitTest(t, ws, "commit", "-q", "-m", "initial commit")
	res, err = host.WSGit(context.Background())
	if err != nil {
		t.Fatalf("WSGit clean: %v", err)
	}
	if !res.IsRepo || res.Branch != "main" || res.Dirty != 0 || res.Ahead != 0 || res.Behind != 0 ||
		res.Upstream || res.Detached || res.Commit == "" || res.Subject != "initial commit" || res.At == "" {
		t.Fatalf("clean = %+v", res)
	}

	// Dirty: a modified tracked file and an untracked file count two.
	if err := os.WriteFile(filepath.Join(ws, "a.txt"), []byte("two"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ws, "b.txt"), []byte("new"), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err = host.WSGit(context.Background())
	if err != nil {
		t.Fatalf("WSGit dirty: %v", err)
	}
	if res.Dirty != 2 {
		t.Fatalf("dirty = %d, want 2 (%+v)", res.Dirty, res)
	}

	// Upstream: ahead after a local commit, behind after a fetch of a commit
	// made elsewhere.
	remote := filepath.Join(t.TempDir(), "remote.git")
	runGitTest(t, filepath.Dir(remote), "init", "-q", "--bare", remote)
	runGitTest(t, ws, "remote", "add", "origin", remote)
	runGitTest(t, ws, "add", "-A")
	runGitTest(t, ws, "commit", "-q", "-m", "second commit")
	runGitTest(t, ws, "push", "-q", "-u", "origin", "main")
	res, err = host.WSGit(context.Background())
	if err != nil {
		t.Fatalf("WSGit pushed: %v", err)
	}
	if !res.Upstream || res.Ahead != 0 || res.Behind != 0 || res.Subject != "second commit" {
		t.Fatalf("pushed = %+v", res)
	}
	if err := os.WriteFile(filepath.Join(ws, "c.txt"), []byte("local"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGitTest(t, ws, "add", "c.txt")
	runGitTest(t, ws, "commit", "-q", "-m", "local ahead")
	res, err = host.WSGit(context.Background())
	if err != nil {
		t.Fatalf("WSGit ahead: %v", err)
	}
	if res.Ahead != 1 || res.Behind != 0 {
		t.Fatalf("ahead = %d behind = %d, want 1/0", res.Ahead, res.Behind)
	}
	other := filepath.Join(t.TempDir(), "other")
	runGitTest(t, filepath.Dir(other), "clone", "-q", remote, other)
	runGitTest(t, other, "checkout", "-q", "-B", "main", "origin/main")
	if err := os.WriteFile(filepath.Join(other, "d.txt"), []byte("elsewhere"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGitTest(t, other, "add", "d.txt")
	runGitTest(t, other, "commit", "-q", "-m", "remote behind")
	runGitTest(t, other, "push", "-q", "origin", "main")
	runGitTest(t, ws, "fetch", "-q", "origin")
	res, err = host.WSGit(context.Background())
	if err != nil {
		t.Fatalf("WSGit behind: %v", err)
	}
	if res.Ahead != 1 || res.Behind != 1 {
		t.Fatalf("ahead = %d behind = %d, want 1/1", res.Ahead, res.Behind)
	}

	// The summary is read-only: git status does not refresh the index and
	// nothing under the workspace changes.
	before := treeSnapshot(t, ws)
	if _, err := host.WSGit(context.Background()); err != nil {
		t.Fatalf("WSGit read-only: %v", err)
	}
	after := treeSnapshot(t, ws)
	if strings.Join(before, "\n") != strings.Join(after, "\n") {
		t.Fatalf("WSGit changed the workspace:\nbefore %v\nafter  %v", before, after)
	}

	// Detached HEAD is flagged and has no branch name.
	runGitTest(t, ws, "checkout", "-q", "--detach", "HEAD")
	res, err = host.WSGit(context.Background())
	if err != nil {
		t.Fatalf("WSGit detached: %v", err)
	}
	if !res.IsRepo || !res.Detached || res.Branch != "" || res.Commit == "" {
		t.Fatalf("detached = %+v", res)
	}

	// Canceled and expired calls answer explicit errors without a path.
	cctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := host.WSGit(cctx); err == nil || !strings.Contains(err.Error(), "canceled") {
		t.Fatalf("canceled git = %v, want workspace canceled", err)
	}
	dctx, dcancel := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	defer dcancel()
	if _, err := host.WSGit(dctx); err == nil || !strings.Contains(err.Error(), "timed out") {
		t.Fatalf("expired git = %v, want workspace timed out", err)
	}
}
