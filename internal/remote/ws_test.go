package remote

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"
)

func TestWSTreeToolValidationAndOutput(t *testing.T) {
	var mu sync.Mutex
	var gotPath string
	var gotDepth int
	host := &fakeHost{}
	host.wsTreeFn = func(_ context.Context, path string, depth int) (WSTreeResult, error) {
		mu.Lock()
		gotPath, gotDepth = path, depth
		mu.Unlock()
		if path == "boom" {
			return WSTreeResult{}, errors.New("path not found")
		}
		return WSTreeResult{
			Path:      path,
			Depth:     depth,
			Entries:   []WSTreeEntry{{Path: "README.md"}, {Path: "src", Dir: true}},
			Truncated: true,
		}, nil
	}
	s, _, rt := newTestServer(t, host, nil)
	addr := s.Listening()
	dev, tok, _ := pairDevice(t, s, rt, addr, "phone")
	cs := connect(t, addr, rt, dev.ID, tok)

	out, err := callText(t, cs, "yy_ws_tree", map[string]any{})
	if err != nil {
		t.Fatalf("yy_ws_tree: %v", err)
	}
	mu.Lock()
	p, d := gotPath, gotDepth
	mu.Unlock()
	if p != "" || d != 1 {
		t.Fatalf("host got path=%q depth=%d, want empty/1", p, d)
	}
	var res WSTreeResult
	if err := json.Unmarshal([]byte(out), &res); err != nil {
		t.Fatalf("result %s: %v", out, err)
	}
	if len(res.Entries) != 2 || res.Entries[0] != (WSTreeEntry{Path: "README.md"}) ||
		res.Entries[1] != (WSTreeEntry{Path: "src", Dir: true}) || !res.Truncated || res.Depth != 1 {
		t.Fatalf("result = %+v", res)
	}

	// Path is trimmed; depth is clamped to the maximum and passed through.
	if _, err := callText(t, cs, "yy_ws_tree", map[string]any{"path": "  src  ", "depth": 99}); err != nil {
		t.Fatalf("yy_ws_tree path: %v", err)
	}
	mu.Lock()
	p, d = gotPath, gotDepth
	mu.Unlock()
	if p != "src" || d != WSTreeMaxDepth {
		t.Fatalf("host got path=%q depth=%d, want src/%d", p, d, WSTreeMaxDepth)
	}
	if _, err := callText(t, cs, "yy_ws_tree", map[string]any{"path": "src", "depth": 3}); err != nil {
		t.Fatalf("yy_ws_tree depth 3: %v", err)
	}
	mu.Lock()
	d = gotDepth
	mu.Unlock()
	if d != 3 {
		t.Fatalf("host got depth %d, want 3", d)
	}
	if _, err := callText(t, cs, "yy_ws_tree", map[string]any{"path": "boom"}); err == nil || !strings.Contains(err.Error(), "path not found") {
		t.Fatalf("host error = %v, want path not found", err)
	}
}

func TestWSGitToolOutput(t *testing.T) {
	var mu sync.Mutex
	var isRepo bool
	host := &fakeHost{}
	host.wsGitFn = func(context.Context) (WSGitResult, error) {
		mu.Lock()
		repo := isRepo
		mu.Unlock()
		if !repo {
			return WSGitResult{IsRepo: false}, nil
		}
		return WSGitResult{
			IsRepo:   true,
			Branch:   "main",
			Dirty:    2,
			Ahead:    1,
			Behind:   3,
			Commit:   "abc1234",
			Subject:  "add feature",
			At:       "2026-12-29T10:00:00+08:00",
			Upstream: true,
		}, nil
	}
	s, _, rt := newTestServer(t, host, nil)
	addr := s.Listening()
	dev, tok, _ := pairDevice(t, s, rt, addr, "phone")
	cs := connect(t, addr, rt, dev.ID, tok)

	out, err := callText(t, cs, "yy_ws_git", map[string]any{})
	if err != nil {
		t.Fatalf("yy_ws_git: %v", err)
	}
	var res WSGitResult
	if err := json.Unmarshal([]byte(out), &res); err != nil {
		t.Fatalf("result %s: %v", out, err)
	}
	if res.IsRepo || res.Branch != "" || res.Dirty != 0 {
		t.Fatalf("empty state = %+v, want is_repo false", res)
	}

	mu.Lock()
	isRepo = true
	mu.Unlock()
	out, err = callText(t, cs, "yy_ws_git", map[string]any{})
	if err != nil {
		t.Fatalf("yy_ws_git repo: %v", err)
	}
	if err := json.Unmarshal([]byte(out), &res); err != nil {
		t.Fatalf("result %s: %v", out, err)
	}
	if !res.IsRepo || res.Branch != "main" || res.Dirty != 2 || res.Ahead != 1 || res.Behind != 3 ||
		res.Commit != "abc1234" || res.Subject != "add feature" || res.At == "" || !res.Upstream {
		t.Fatalf("repo result = %+v", res)
	}
}

func TestWorkspaceToolsRequireReadScope(t *testing.T) {
	host := &fakeHost{}
	var mu sync.Mutex
	var audits []string
	s, _, rt := newTestServer(t, host, func(o *Options) {
		o.Audit = func(kind, detail string) {
			mu.Lock()
			audits = append(audits, kind+" "+detail)
			mu.Unlock()
		}
	})
	addr := s.Listening()
	dev, tok, _ := pairDevice(t, s, rt, addr, "phone")
	cs := connect(t, addr, rt, dev.ID, tok)

	for _, name := range []string{"yy_ws_tree", "yy_ws_git"} {
		if _, err := callText(t, cs, name, map[string]any{}); err != nil {
			t.Fatalf("%s with read scope: %v", name, err)
		}
	}
	if ok, err := s.SetScopes(dev.ID, []string{ScopeChat}); err != nil || !ok {
		t.Fatalf("SetScopes: %v %v", ok, err)
	}
	for _, name := range []string{"yy_ws_tree", "yy_ws_git"} {
		if _, err := callText(t, cs, name, map[string]any{}); err == nil || !strings.Contains(err.Error(), "forbidden") {
			t.Fatalf("%s chat-only call = %v, want forbidden", name, err)
		}
	}
	mu.Lock()
	all := append([]string(nil), audits...)
	mu.Unlock()
	for _, name := range []string{"yy_ws_tree", "yy_ws_git"} {
		wantOK := "remote.call device " + dev.ID + " " + name
		wantRefused := wantOK + " refused (scope)"
		foundOK, foundRefused := false, false
		for _, a := range all {
			if a == wantOK {
				foundOK = true
			}
			if a == wantRefused {
				foundRefused = true
			}
		}
		if !foundOK || !foundRefused {
			t.Fatalf("audits = %v, want %q and %q", all, wantOK, wantRefused)
		}
	}
}

func TestToolScopesListsNewReadTools(t *testing.T) {
	scopes := ToolScopes()
	for _, name := range []string{"yy_usage", "yy_ws_tree", "yy_ws_git"} {
		if got := scopes[name]; got != ScopeRead {
			t.Errorf("ToolScopes()[%q] = %q, want %q", name, got, ScopeRead)
		}
	}
	if len(scopes) != 20 {
		t.Errorf("ToolScopes has %d entries, want 20", len(scopes))
	}
}
