package app

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

// TestBashDesktopInputAsksInAuto checks a bash command that drives the
// keyboard through PowerShell SendKeys asks in auto mode, says why, and
// offers neither remember nor always allow.
func TestBashDesktopInputAsksInAuto(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	args, _ := json.Marshal(map[string]string{
		"command": `powershell -Command "[System.Windows.Forms.SendKeys]::SendWait('hello')"`,
	})
	_, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call-1", name: "bash", args: string(args)}},
		modelTurn{text: "all done"},
	)
	a, tt := appInProject(t, dir, baseURL, boolPtr(true), func(c *config) { c.Approval = "auto" })
	sendPrompt(t, tt, "type hello")
	waitDialog(t, tt, a)
	if !tt.HasText("desktop_* tools") {
		t.Fatalf("the dialog does not explain the desktop tools: %q", tt.Texts())
	}
	if tt.HasText("Remember for this session") {
		t.Fatal("a desktop input command offered the remember box")
	}
	if tt.HasText("Always allow") || tt.HasText("More approval options") {
		t.Fatal("a desktop input command offered Always allow")
	}
	if tt.HasText("Authorization") {
		t.Fatal("a desktop input command offered authorization choices")
	}
	if err := tt.Click("Deny"); err != nil {
		t.Fatal(err)
	}
	waitTurnDone(t, tt, a, 2)
}

// TestBashWriteOutsideRefusedInWorkspaceWrite checks a bash command writing
// to a path outside the workspace is refused in the default workspace_write
// sandbox without a dialog, while danger_full_access still asks.
func TestBashWriteOutsideRefusedInWorkspaceWrite(t *testing.T) {
	t.Run("workspace_write refuses without a dialog", func(t *testing.T) {
		isolateProfile(t)
		dir := t.TempDir()
		outside := filepath.Join(t.TempDir(), "out.txt")
		args, _ := json.Marshal(map[string]string{"command": `echo hi > "` + outside + `"`})
		fm, baseURL := newFakeModel(t,
			modelTurn{call: &modelCall{id: "call-1", name: "bash", args: string(args)}},
			modelTurn{text: "all done"},
		)
		a, tt := appInProject(t, dir, baseURL, boolPtr(true), func(c *config) { c.Approval = "auto" })
		sendPrompt(t, tt, "write outside")
		waitTurnDone(t, tt, a, 2)
		joined := strings.Join(fm.lastToolResults(), "\n")
		if !strings.Contains(joined, "outside the workspace") {
			t.Fatalf("tool result = %q, want a refusal naming the workspace", joined)
		}
		if tt.HasText("Allow") {
			t.Fatal("a refused bash write outside opened the approval dialog")
		}
	})

	t.Run("danger_full_access asks without remember", func(t *testing.T) {
		isolateProfile(t)
		dir := t.TempDir()
		outside := filepath.Join(t.TempDir(), "out.txt")
		args, _ := json.Marshal(map[string]string{"command": `echo hi > "` + outside + `"`})
		_, baseURL := newFakeModel(t,
			modelTurn{call: &modelCall{id: "call-1", name: "bash", args: string(args)}},
			modelTurn{text: "all done"},
		)
		a, tt := appInProject(t, dir, baseURL, boolPtr(true), func(c *config) {
			c.Approval = "auto"
			c.Sandbox = "danger_full_access"
		})
		sendPrompt(t, tt, "write outside")
		waitDialog(t, tt, a)
		if !tt.HasText("outside the workspace") {
			t.Fatalf("the dialog does not say the write is outside the workspace: %q", tt.Texts())
		}
		if tt.HasText("Remember for this session") {
			t.Fatal("a bash write outside the workspace offered the remember box")
		}
		if tt.HasText("Always allow") || tt.HasText("More approval options") {
			t.Fatal("a bash write outside the workspace offered Always allow")
		}
		if err := tt.Click("Deny"); err != nil {
			t.Fatal(err)
		}
		waitTurnDone(t, tt, a, 2)
	})
}
