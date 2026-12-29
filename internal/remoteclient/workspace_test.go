package remoteclient

import (
	"context"
	"sync"
	"testing"

	"yy/internal/remote"
)

func TestParseWSTree(t *testing.T) {
	if got := ParseWSTree(""); len(got.Entries) != 0 || got.Truncated || got.Path != "" {
		t.Fatalf("empty = %+v", got)
	}
	if got := ParseWSTree("{bad"); len(got.Entries) != 0 {
		t.Fatalf("malformed = %+v", got)
	}
	got := ParseWSTree(`{"path":"src","depth":2,"truncated":true,"entries":[` +
		`{"path":"src/main.go"},{"path":"src/sub","dir":true},` +
		`{"path":"../outside"},{"path":"/abs"},{"path":"a\\b"},{"path":"C:/x"},{"path":""},{"path":"a//b"},{"path":"a/../b"}]}`)
	if got.Path != "src" || got.Depth != 2 || !got.Truncated || len(got.Entries) != 2 {
		t.Fatalf("parse = %+v, want 2 safe entries", got)
	}
	if got.Entries[0] != (WSTreeEntry{Path: "src/main.go"}) || got.Entries[1] != (WSTreeEntry{Path: "src/sub", Dir: true}) {
		t.Fatalf("entries = %+v", got.Entries)
	}
}

func TestParseWSGit(t *testing.T) {
	if got := ParseWSGit(""); got.IsRepo || got.Branch != "" || got.Dirty != 0 {
		t.Fatalf("empty = %+v, want empty state", got)
	}
	if got := ParseWSGit("nope"); got.IsRepo {
		t.Fatalf("malformed = %+v, want empty state", got)
	}
	got := ParseWSGit(`{"is_repo":true,"branch":"main","dirty":-1,"ahead":2,"behind":-3,"commit":"abc","subject":"msg","at":"2026-12-29","detached":true,"upstream":true}`)
	if !got.IsRepo || got.Branch != "main" || got.Dirty != 0 || got.Ahead != 2 || got.Behind != 0 ||
		got.Commit != "abc" || got.Subject != "msg" || got.At != "2026-12-29" || !got.Detached || !got.Upstream {
		t.Fatalf("parse = %+v", got)
	}
}

func TestWorkspaceCalls(t *testing.T) {
	s, host := startServer(t, nil)
	var mu sync.Mutex
	var gotPath string
	var gotDepth int
	var gitCalls int
	host.mu.Lock()
	host.wsTreeFn = func(_ context.Context, path string, depth int) (remote.WSTreeResult, error) {
		mu.Lock()
		gotPath, gotDepth = path, depth
		mu.Unlock()
		return remote.WSTreeResult{Path: path, Depth: depth, Entries: []remote.WSTreeEntry{{Path: "src", Dir: true}}}, nil
	}
	host.wsGitFn = func(context.Context) (remote.WSGitResult, error) {
		mu.Lock()
		gitCalls++
		mu.Unlock()
		return remote.WSGitResult{IsRepo: true, Branch: "main", Dirty: 1, Commit: "abc", Subject: "msg"}, nil
	}
	host.mu.Unlock()
	ctx := context.Background()
	c, err := New(Options{BaseURL: "http://" + s.Listening()})
	if err != nil {
		t.Fatal(err)
	}
	code, _, _ := s.PairingInfo()
	if _, err := c.Pair(ctx, code, "Pixel", "android"); err != nil {
		t.Fatalf("Pair: %v", err)
	}
	tree, err := c.WSTree(ctx, "", 0)
	if err != nil {
		t.Fatalf("WSTree: %v", err)
	}
	mu.Lock()
	p, d := gotPath, gotDepth
	mu.Unlock()
	if p != "" || d != 1 {
		t.Fatalf("host got path=%q depth=%d, want empty/1", p, d)
	}
	if len(tree.Entries) != 1 || tree.Entries[0].Path != "src" || !tree.Entries[0].Dir {
		t.Fatalf("tree = %+v", tree)
	}
	if _, err := c.WSTree(ctx, "src", 3); err != nil {
		t.Fatalf("WSTree src: %v", err)
	}
	mu.Lock()
	p, d = gotPath, gotDepth
	mu.Unlock()
	if p != "src" || d != 3 {
		t.Fatalf("host got path=%q depth=%d, want src/3", p, d)
	}
	git, err := c.WSGit(ctx)
	if err != nil {
		t.Fatalf("WSGit: %v", err)
	}
	if !git.IsRepo || git.Branch != "main" || git.Dirty != 1 || git.Commit != "abc" || git.Subject != "msg" {
		t.Fatalf("git = %+v", git)
	}
	mu.Lock()
	n := gitCalls
	mu.Unlock()
	if n != 1 {
		t.Fatalf("git calls = %d, want 1", n)
	}
}
