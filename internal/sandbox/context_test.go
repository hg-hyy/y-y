package sandbox

import (
	"context"
	"strings"
	"testing"
)

func TestWorkspaceContextRoundTripAndProject(t *testing.T) {
	base := context.Background()
	if _, ok := WorkspaceFrom(base); ok {
		t.Fatal("bare context unexpectedly carries workspace")
	}
	if got := WithProject(base, "proj-a"); got != base {
		t.Fatal("WithProject on bare context should return original context")
	}
	if _, ok := WorkspaceFrom(nil); ok { //nolint:staticcheck // nil context guard check
		t.Fatal("nil context returned ok")
	}
	ctx := WithWorkspace(base, `C:\work\proj`, WorkspaceWrite)
	ws, ok := WorkspaceFrom(ctx)
	if !ok || ws.Root != `C:\work\proj` {
		t.Fatalf("WorkspaceFrom mismatch: %+v ok=%v", ws, ok)
	}
	ctx2 := WithProject(ctx, "project-1")
	ws2, ok := WorkspaceFrom(ctx2)
	if !ok || ws2.Project != "project-1" || ws2.Root != `C:\work\proj` {
		t.Fatalf("WithProject failed: %+v", ws2)
	}
}

func TestSandboxErrorStrings(t *testing.T) {
	e1 := &RuleDenied{Decision: Decision{RuleID: "R1", Reason: "outside", Path: "x.txt"}}
	if got := e1.Error(); !strings.Contains(got, "R1") || !strings.Contains(got, "outside") {
		t.Fatalf("RuleDenied.Error mismatch: %q", got)
	}
	e2 := &RuleDenied{}
	if !strings.Contains(e2.Error(), "blocked by the sandbox rules") {
		t.Fatalf("default reason missing: %q", e2.Error())
	}
	p := &Protected{Path: `C:\Users\me\.yy\config.json`}
	if !strings.Contains(p.Error(), p.Path) || !strings.Contains(p.Error(), "yy's own data folder") {
		t.Fatalf("Protected.Error mismatch: %q", p.Error())
	}
}
