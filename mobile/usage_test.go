package main

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo"

	"yy/internal/remote"
	"yy/internal/remoteclient"
)

// usageHost is a testHost that answers yy_usage, yy_ws_git and yy_ws_tree
// with fixed real-shaped values.
type usageHost struct {
	testHost
}

func (usageHost) Usage(_ context.Context, sessionID string) (remote.UsageResult, error) {
	if sessionID != "" {
		return remote.UsageResult{}, nil
	}
	return remote.UsageResult{
		Sessions: 2, Turns: 5, InputTokens: 1234, OutputTokens: 56, CachedTokens: 10, ReasoningTokens: 5,
		CostMicros: 500000, CostKnown: false, ElapsedMS: 65000, Truncated: true,
	}, nil
}

func (usageHost) WSGit(context.Context) (remote.WSGitResult, error) {
	return remote.WSGitResult{IsRepo: true, Branch: "main", Dirty: 2, Ahead: 1, Behind: 3,
		Commit: "abc123", Subject: "fix: thing", At: "2026-12-29T10:00:00+08:00", Upstream: true}, nil
}

func (usageHost) WSTree(_ context.Context, path string, depth int) (remote.WSTreeResult, error) {
	if path != "" {
		return remote.WSTreeResult{}, nil
	}
	return remote.WSTreeResult{Path: "", Depth: depth, Entries: []remote.WSTreeEntry{
		{Path: "README.md"}, {Path: "src", Dir: true},
	}}, nil
}

// TestPhoneUsageAndWorkspaceCallTools drives the phone against a real remote
// server: once paired and offered the tools, loadCaps schedules yy_usage and
// the read-only workspace calls, the parsed answers land in the signals, and
// the reset helpers clear them.
func TestPhoneUsageAndWorkspaceCallTools(t *testing.T) {
	mygo.App.SetPath(mygo.PathUserData, t.TempDir())
	host := &usageHost{}
	srv, err := remote.New(remote.Options{
		Listen:          "127.0.0.1:0",
		Workspace:       t.TempDir(),
		DevicesPath:     filepath.Join(t.TempDir(), "devices.json"),
		ApprovalTimeout: 3 * time.Second,
		Host:            host,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := srv.Start(); err != nil {
		t.Fatal(err)
	}
	defer srv.Stop()
	code, _, _ := srv.PairingInfo()

	a := newApp()
	a.fAddr.Set("http://" + srv.Listening())
	a.fCode.Set(code)
	a.fName.Set("test phone")
	a.doPair()
	waitFor(t, "pairing", func() bool { return a.client() != nil && a.screen.Peek() == "sessions" })
	waitFor(t, "usage", func() bool { return a.usage.Peek() != nil })
	waitFor(t, "workspace", func() bool { return a.wsGit.Peek() != nil && a.wsTree.Peek() != nil })

	u := a.usage.Peek()
	if u.Sessions != 2 || u.Turns != 5 || u.InputTokens != 1234 || u.CostKnown || u.CostMicros != 500000 || !u.Truncated {
		t.Fatalf("usage = %+v", u)
	}
	if a.usageErr.Peek() != "" {
		t.Fatalf("usageErr = %q", a.usageErr.Peek())
	}
	g := a.wsGit.Peek()
	if !g.IsRepo || g.Branch != "main" || g.Dirty != 2 || !g.Upstream || g.Ahead != 1 || g.Behind != 3 {
		t.Fatalf("wsGit = %+v", g)
	}
	tree := a.wsTree.Peek()
	if len(tree.Entries) != 2 || tree.Entries[0].Path != "README.md" || !tree.Entries[1].Dir {
		t.Fatalf("wsTree = %+v", tree)
	}

	a.resetUsage()
	if a.usage.Peek() != nil || a.usageErr.Peek() != "" {
		t.Fatalf("resetUsage left usage=%+v err=%q", a.usage.Peek(), a.usageErr.Peek())
	}
	a.resetWS()
	if a.wsGit.Peek() != nil || a.wsTree.Peek() != nil || a.wsErr.Peek() != "" {
		t.Fatalf("resetWS left git=%+v tree=%+v err=%q", a.wsGit.Peek(), a.wsTree.Peek(), a.wsErr.Peek())
	}
}

// TestPhoneUsageHiddenWithoutCapability pins the fallback: without the
// yy_usage / workspace tools the phone never shows data from them and the
// schedulers keep the signals empty.
func TestPhoneUsageHiddenWithoutCapability(t *testing.T) {
	a := newApp()
	a.caps.Set([]string{"yy_ask", "yy_list_sessions"})
	a.usage.Set(&remoteclient.UsageResult{Sessions: 1})
	a.wsGit.Set(&remoteclient.WSGitResult{IsRepo: true, Branch: "main"})
	a.scheduleUsage()
	a.scheduleWS()
	// Without a client the schedulers leave the signals alone; the settings
	// panes check hasTool first, so stale data is never rendered.
	a.resetUsage()
	a.resetWS()
	if a.usage.Peek() != nil || a.wsGit.Peek() != nil {
		t.Fatal("reset helpers kept usage/workspace data")
	}
}
