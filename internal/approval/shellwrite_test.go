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
	for _, mode := range []Mode{Auto, AskAll, AskAll} {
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

// TestPowerShellAliasOutsideWrite checks the PowerShell built-in aliases
// (sc, ac, ni, ri, ...) get the same verdict as the full cmdlet when they
// write outside the workspace.
func TestPowerShellAliasOutsideWrite(t *testing.T) {
	f := newCapsFixture(t)
	out := filepath.Join(f.home, "outside.txt")
	full := f.ws
	full.Mode = sandbox.DangerFullAccess
	pairs := [][2]string{
		{"sc " + out + " hi", "Set-Content " + out + " hi"},
		{"ac " + out + " hi", "Add-Content " + out + " hi"},
		{"ri " + out, "Remove-Item " + out},
		{"ni " + out + " -ItemType File", "New-Item " + out + " -ItemType File"},
		{"cpi a.txt " + out, "Copy-Item a.txt " + out},
		{"mi a.txt " + out, "Move-Item a.txt " + out},
		{"rni a.txt " + out, "Rename-Item a.txt " + out},
		{"clc " + out, "Clear-Content " + out},
	}
	for _, pair := range pairs {
		aliasArgs, _ := json.Marshal(map[string]string{"command": pair[0]})
		fullArgs, _ := json.Marshal(map[string]string{"command": pair[1]})
		if d := DecideCall(Auto, "bash", string(aliasArgs), f.ws); d.Verdict != Deny {
			t.Errorf("DecideCall(Auto, %q) = %s, want Deny in workspace_write", pair[0], d.Verdict)
		}
		if d := DecideCall(Auto, "bash", string(aliasArgs), full); d.Verdict != Ask {
			t.Errorf("DecideCall(Auto, %q, full access) = %s, want Ask", pair[0], d.Verdict)
		}
		da := DecideCall(Auto, "bash", string(aliasArgs), f.ws)
		df := DecideCall(Auto, "bash", string(fullArgs), f.ws)
		if da.Verdict != df.Verdict {
			t.Errorf("alias %q verdict %s differs from full cmdlet %q verdict %s", pair[0], da.Verdict, pair[1], df.Verdict)
		}
		if CanAlwaysAllow("bash", string(aliasArgs), f.root) {
			t.Errorf("CanAlwaysAllow(%q) = true, want false", pair[0])
		}
	}
	inside, _ := json.Marshal(map[string]string{"command": "sc out.txt hi"})
	if d := DecideCall(Auto, "bash", string(inside), f.ws); d.Verdict != Allow {
		t.Errorf("DecideCall(Auto, sc out.txt hi) = %s, want Allow", d.Verdict)
	}
}

// TestHomeVariableSpellingsCannotBeDeleted is the A1 regression: every
// spelling of the home/profile variable must be refused in Auto, in every
// sandbox mode, not just the one spelling the table happens to list.
func TestHomeVariableSpellingsCannotBeDeleted(t *testing.T) {
	f := newCapsFixture(t)
	cmds := []string{
		`rm -rf "$USERPROFILE"`,
		`rm -rf "$USERPROFILE"/..`,
		`rm -rf "${USERPROFILE}"`,
		`rm -rf "${USERPROFILE}/.."`,
		`rm -rf ${env:USERPROFILE}\..`,
		`rm -rf $USERPROFILE`,
		`rm -rf $HOME\..`,
		`Remove-Item -Recurse -Force ${USERPROFILE}`,
		`Remove-Item -Recurse -Force ${env:USERPROFILE}`,
		`Remove-Item -Recurse -Force $USERPROFILE\..`,
	}
	modes := []sandbox.Mode{sandbox.WorkspaceWrite, sandbox.DangerFullAccess, sandbox.Off}
	for _, cmd := range cmds {
		raw, _ := json.Marshal(map[string]string{"command": cmd})
		args := string(raw)
		for _, m := range modes {
			ws := f.ws
			ws.Mode = m
			d := DecideCall(Auto, "bash", args, ws)
			if d.Verdict == Allow {
				t.Errorf("DecideCall(Auto, %q, %s) = Allow, want Deny or Ask", cmd, m)
			}
		}
		if d := DecideCall(Auto, "bash", args, f.ws); d.Verdict != Deny {
			t.Errorf("DecideCall(Auto, %q, workspace_write) = %s, want Deny", cmd, d.Verdict)
		}
		if CanAlwaysAllow("bash", args, f.root) {
			t.Errorf("CanAlwaysAllow(%q) = true, want false", cmd)
		}
	}
}

// TestA2OutsideWritesAreNotAllowed is the A2 regression: variable spellings,
// heredoc writes and dd of= must not be allowed in Auto + workspace_write.
func TestA2OutsideWritesAreNotAllowed(t *testing.T) {
	f := newCapsFixture(t)
	cmds := []string{
		`echo x > "$USERPROFILE\outside.txt"`,
		`echo x > $USERPROFILE\outside.txt`,
		`echo x > ${env:USERPROFILE}\outside.txt`,
		`echo x > "${USERPROFILE}\outside.txt"`,
		"python - <<'EOF'\nopen(r'C:\\outside.txt','w').write('x')\nEOF",
		`dd of=C:\outside.txt if=/dev/zero bs=1 count=1`,
	}
	for _, cmd := range cmds {
		raw, _ := json.Marshal(map[string]string{"command": cmd})
		args := string(raw)
		if d := DecideCall(Auto, "bash", args, f.ws); d.Verdict != Deny {
			t.Errorf("DecideCall(Auto, %q) = %s, want Deny in workspace_write", cmd, d.Verdict)
		}
		full := f.ws
		full.Mode = sandbox.DangerFullAccess
		if d := DecideCall(Auto, "bash", args, full); d.Verdict != Ask {
			t.Errorf("DecideCall(Auto, %q, full access) = %s, want Ask", cmd, d.Verdict)
		}
		if CanAlwaysAllow("bash", args, f.root) {
			t.Errorf("CanAlwaysAllow(%q) = true, want false", cmd)
		}
	}
	inside := `{"command":"echo x > out.txt"}`
	if d := DecideCall(Auto, "bash", inside, f.ws); d.Verdict != Allow {
		t.Errorf("DecideCall(Auto, write inside) = %s, want Allow", d.Verdict)
	}
}

// TestF1DestructiveCommandsDecideCall checks the first review's F1 table
// through the approval decision: nothing in it may be allowed in Auto +
// workspace_write.
func TestF1DestructiveCommandsDecideCall(t *testing.T) {
	f := newCapsFixture(t)
	refused := []string{
		"find / -delete",
		"find /home -type f -delete",
		"rm -rf .",
		`xargs rm -rf < list.txt`,
		"Clear-Disk -Number 0 -RemoveData",
		"Format-Volume -DriveLetter C",
		"Initialize-Disk -Number 1",
	}
	for _, cmd := range refused {
		raw, _ := json.Marshal(map[string]string{"command": cmd})
		if d := DecideCall(Auto, "bash", string(raw), f.ws); d.Verdict != Deny {
			t.Errorf("DecideCall(Auto, %q) = %s, want Deny", cmd, d.Verdict)
		}
	}
	raw, _ := json.Marshal(map[string]string{"command": "truncate -s 0 internal/app/core.go"})
	if d := DecideCall(Auto, "bash", string(raw), f.ws); d.Verdict != Ask {
		t.Errorf("DecideCall(Auto, truncate -s 0) = %s, want Ask", d.Verdict)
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
