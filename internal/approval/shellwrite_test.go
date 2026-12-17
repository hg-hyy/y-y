package approval

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/microsoft/agent-framework-go/agent/harness/toolapproval"
	"github.com/microsoft/agent-framework-go/message"

	"yy/internal/sandbox"
)

// TestBashDesktopInputAsksInEveryModeButUnsafe checks a bash command that
// drives the keyboard or mouse through Windows APIs asks in auto too, and
// cannot be remembered or always allowed.
func TestBashDesktopInputAsksInEveryModeButUnsafe(t *testing.T) {
	f := newCapsFixture(t)
	args := `{"command":"powershell -Command \"[System.Windows.Forms.SendKeys]::SendWait('hello')\""}`
	for _, mode := range []Mode{Auto, Network, Always} {
		d := DecideCall(mode, "bash", args, f.ws)
		if d.Verdict != Ask {
			t.Errorf("DecideCall(%s, bash SendKeys) = %s, want Ask", mode, d.Verdict)
		}
		if !strings.Contains(d.Reason, "desktop") {
			t.Errorf("DecideCall(%s, bash SendKeys) reason = %q, want it to mention the desktop tools", mode, d.Reason)
		}
	}
	if d := DecideCall(Unsafe, "bash", args, f.ws); d.Verdict != Allow {
		t.Errorf("DecideCall(Unsafe, bash SendKeys) = %s, want Allow", d.Verdict)
	}
	if key := RememberKey("bash", args); key != "" {
		t.Errorf("RememberKey(bash SendKeys) = %q, want empty", key)
	}
	if CanAlwaysAllow("bash", args, f.root) {
		t.Error("CanAlwaysAllow(bash SendKeys) = true, want false")
	}
}

// TestBashOutsideWriteAsksInAuto checks a bash command writing outside the
// workspace asks even in auto mode, keeps the reason and cannot be always
// allowed or remembered.
func TestBashOutsideWriteAsksInAuto(t *testing.T) {
	f := newCapsFixture(t)
	out := filepath.Join(f.home, "outside.txt")
	args := `{"command":"echo hi > \"` + strings.ReplaceAll(out, `\`, `\\`) + `\""}`
	if d := DecideCall(Auto, "bash", args, f.ws); d.Verdict != Ask {
		t.Fatalf("DecideCall(Auto, bash write outside) = %s, want Ask", d.Verdict)
	} else if !strings.Contains(d.Reason, "outside the workspace") {
		t.Errorf("reason = %q, want it to mention the workspace", d.Reason)
	}
	if d := DecideCall(Unsafe, "bash", args, f.ws); d.Verdict != Allow {
		t.Errorf("DecideCall(Unsafe, bash write outside) = %s, want Allow", d.Verdict)
	}
	if CanAlwaysAllow("bash", args, f.root) {
		t.Error("CanAlwaysAllow(bash write outside) = true, want false")
	}
	inside := `{"command":"echo hi > out.txt"}`
	if d := DecideCall(Auto, "bash", inside, f.ws); d.Verdict != Allow {
		t.Errorf("DecideCall(Auto, bash write inside) = %s, want Allow", d.Verdict)
	}
	if d := DecideCall(Auto, "bash", `{"command":"rm -rf ../other"}`, f.ws); d.Verdict != Ask {
		t.Errorf("DecideCall(Auto, bash rm ..) = %s, want Ask", d.Verdict)
	}

	// A standing key for that exact command must not approve it again.
	ctx := sandbox.WithWorkspace(context.Background(), f.root, sandbox.WorkspaceWrite)
	rule := ToolAllowedRule(func(name, args string) bool { return true })
	c := &toolapproval.ToolAutoApprovalRuleContext{
		FunctionCall: &message.FunctionCallContent{CallID: "c1", Name: "bash", Arguments: args},
	}
	ok, err := rule(ctx, c)
	if err != nil {
		t.Fatalf("rule: %v", err)
	}
	if ok {
		t.Error("ToolAllowedRule approved a bash write outside the workspace")
	}
}
