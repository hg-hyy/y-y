package approval

import (
	"context"
	"encoding/json"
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
// workspace is refused in workspace_write, asks in the looser sandbox modes
// even in auto approval, keeps the reason and cannot be always allowed or
// remembered.
func TestBashOutsideWriteAsksInAuto(t *testing.T) {
	f := newCapsFixture(t)
	out := filepath.Join(f.home, "outside.txt")
	args := `{"command":"echo hi > \"` + strings.ReplaceAll(out, `\`, `\\`) + `\""}`
	if d := DecideCall(Auto, "bash", args, f.ws); d.Verdict != Deny {
		t.Fatalf("DecideCall(Auto, bash write outside) = %s, want Deny in workspace_write", d.Verdict)
	} else if !strings.Contains(d.Reason, "outside the workspace") {
		t.Errorf("reason = %q, want it to mention the workspace", d.Reason)
	}
	full := f.ws
	full.Mode = sandbox.DangerFullAccess
	if d := DecideCall(Auto, "bash", args, full); d.Verdict != Ask {
		t.Fatalf("DecideCall(Auto, bash write outside, full access) = %s, want Ask", d.Verdict)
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
	if d := DecideCall(Auto, "bash", `{"command":"rm -rf ../other"}`, f.ws); d.Verdict != Deny {
		t.Errorf("DecideCall(Auto, bash rm ..) = %s, want Deny", d.Verdict)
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

// TestInterpreterWriteCannotBeChecked checks a bash command that writes files
// through inline interpreter code or an in-place edit flag is refused in
// workspace_write, asks in the looser sandbox modes, and cannot be remembered
// or always allowed.
func TestInterpreterWriteCannotBeChecked(t *testing.T) {
	f := newCapsFixture(t)
	cmds := []string{
		`python -c "open('out.txt','w').write('x')"`,
		`node -e "require('fs').writeFileSync('out.txt','x')"`,
		`sed -i 's/a/b/' out.txt`,
		`perl -pi -e 's/a/b/' out.txt`,
	}
	full := f.ws
	full.Mode = sandbox.DangerFullAccess
	for _, cmd := range cmds {
		raw, _ := json.Marshal(map[string]string{"command": cmd})
		args := string(raw)
		if d := DecideCall(Auto, "bash", args, f.ws); d.Verdict != Deny {
			t.Errorf("DecideCall(Auto, %q) = %s, want Deny in workspace_write", cmd, d.Verdict)
		}
		if d := DecideCall(Auto, "bash", args, full); d.Verdict != Ask {
			t.Errorf("DecideCall(Auto, %q, full access) = %s, want Ask", cmd, d.Verdict)
		}
		if d := DecideCall(Unsafe, "bash", args, f.ws); d.Verdict != Allow {
			t.Errorf("DecideCall(Unsafe, %q) = %s, want Allow", cmd, d.Verdict)
		}
		if RememberKey("bash", args) != "" {
			t.Errorf("RememberKey(%q) is not empty", cmd)
		}
		if CanAlwaysAllow("bash", args, f.root) {
			t.Errorf("CanAlwaysAllow(%q) = true, want false", cmd)
		}
	}
	readOnly := `{"command":"python -c \"print(1)\""}`
	if d := DecideCall(Auto, "bash", readOnly, f.ws); d.Verdict != Allow {
		t.Errorf("DecideCall(Auto, python -c print) = %s, want Allow", d.Verdict)
	}
}
