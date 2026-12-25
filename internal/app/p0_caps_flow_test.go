package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"yy/internal/approval"
	"yy/internal/audit"
)

// TestNetworkModeWriteAsks checks the capability change: in the default
// network mode a write inside the workspace opens the approval dialog, and
// the file is only written after Allow.
func TestNetworkModeWriteAsks(t *testing.T) {
	for _, tc := range []struct {
		name     string
		button   string
		wantFile bool
	}{
		{"allow", "Allow and remember", true},
		{"deny", "Deny", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			isolateProfile(t)
			dir := t.TempDir()
			args, _ := json.Marshal(map[string]string{"path": "a.txt", "content": "hi"})
			fm, baseURL := newFakeModel(t,
				modelTurn{call: &modelCall{id: "call-1", name: "write_file", args: string(args)}},
				modelTurn{text: "all done"},
			)
			a, tt := appInProject(t, dir, baseURL, boolPtr(true), func(c *config) { c.Approval = "ask" })
			sendPrompt(t, tt, "write a.txt")
			waitDialog(t, tt, a)
			if !tt.HasText("Create file: a.txt") || !tt.HasText("write_file") {
				t.Fatalf("the dialog does not name the call: %q", tt.Texts())
			}
			if err := tt.Click(tc.button); err != nil {
				t.Fatalf("click %s: %v", tc.button, err)
			}
			waitTurnDone(t, tt, a, 2)
			_, err := os.Stat(filepath.Join(dir, "a.txt"))
			if tc.wantFile && err != nil {
				t.Fatalf("the allowed write did not create a.txt: %v", err)
			}
			if !tc.wantFile && err == nil {
				t.Fatal("the denied write created a.txt")
			}
			if !tc.wantFile {
				if joined := strings.Join(fm.lastToolResults(), "\n"); !strings.Contains(joined, approval.ReasonDenied) {
					t.Fatalf("tool result %q, want the denial reason", joined)
				}
			}
		})
	}
}

// TestPathRuleAskShowsReason checks a path rule's ask reaches the dialog with
// the rule that decided it, even in auto mode: reading .env asks and says why.
func TestPathRuleAskShowsReason(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ".env"), []byte("SECRET=1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	fm, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call-1", name: "read_file", args: `{"path":".env"}`}},
		modelTurn{text: "all done"},
	)
	a, tt := appInProject(t, dir, baseURL, boolPtr(true), nil)
	sendPrompt(t, tt, "read .env")
	waitDialog(t, tt, a)
	if !tt.HasText("Read file: .env") || !tt.HasText("read_file") {
		t.Fatalf("the dialog does not name the call: %q", tt.Texts())
	}
	for _, want := range []string{"floor-dotenv", "project secrets file"} {
		if !tt.HasText(want) {
			t.Errorf("the dialog does not show %q: %q", want, tt.Texts())
		}
	}
	if err := tt.Click("Deny"); err != nil {
		t.Fatal(err)
	}
	waitTurnDone(t, tt, a, 2)
	if joined := strings.Join(fm.lastToolResults(), "\n"); strings.Contains(joined, "SECRET=1") {
		t.Fatalf("the denied read still returned the file: %q", joined)
	}
}

// TestPathRuleDenyIsAudited checks a floor rule refusal needs no dialog, is
// reported to the model with the rule id, and reaches the audit trail.
func TestPathRuleDenyIsAudited(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(home, ".yy", "config.json")
	args, _ := json.Marshal(map[string]string{"path": target, "content": "{}"})
	fm, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call-1", name: "write_file", args: string(args)}},
		modelTurn{text: "all done"},
	)
	a, tt := appInProject(t, dir, baseURL, boolPtr(true), nil)
	sendPrompt(t, tt, "write config")
	waitTurnDone(t, tt, a, 2)
	if a.askOpen.Peek() {
		t.Fatal("a floor rule denial opened the approval dialog")
	}
	joined := strings.Join(fm.lastToolResults(), "\n")
	if !strings.Contains(joined, "floor-yy-data") {
		t.Fatalf("tool result %q does not name the rule", joined)
	}
	if _, err := os.Stat(target); err == nil {
		t.Fatal("the refused write created ~/.yy/config.json")
	}
	found := false
	for _, e := range audit.Recent(100) {
		if e.Type == audit.TypeFile && e.Tool == "write_file" && e.Action == "refused" && strings.Contains(e.Detail, "floor-yy-data") {
			found = true
		}
	}
	if !found {
		t.Fatalf("no rule refusal in the audit trail: %+v", audit.Recent(100))
	}
}

// TestRememberedCallIsCallLevel checks the remember box stops asking for the
// same call key (the whole bash command line) but still asks for a different
// one, and the dialog shows the key it will remember.
func TestRememberedCallIsCallLevel(t *testing.T) {
	isolateProfile(t)
	first, _ := json.Marshal(map[string]string{"command": "echo one"})
	second, _ := json.Marshal(map[string]string{"command": "echo two"})
	third, _ := json.Marshal(map[string]string{"command": "pwd"})
	fm, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call-1", name: "bash", args: string(first)}},
		modelTurn{call: &modelCall{id: "call-2", name: "bash", args: string(second)}},
		modelTurn{call: &modelCall{id: "call-3", name: "bash", args: string(third)}},
		modelTurn{text: "all done"},
	)
	a := newTestApp(t, config{BaseURL: baseURL, APIKey: "test", Model: "m", Theme: "dark", Approval: "ask"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()

	sendPrompt(t, tt, "run commands")
	waitDialog(t, tt, a)
	const remember = "Don't ask again (this session)"
	if !tt.HasText(remember) {
		t.Fatalf("the dialog has no remember box: %q", tt.Texts())
	}
	if !tt.HasText("Remembers: bash echo one") {
		t.Fatalf("the dialog does not show the key it remembers: %q", tt.Texts())
	}
	if _, ok := tt.Find("More approval options"); !ok {
		t.Fatalf("the dialog has no options menu for the always-allow choice: %q", tt.Texts())
	}
	// bash is a medium-risk call: the dialog starts with "Don't ask again"
	// checked for the session.
	if !tt.Checked(remember) {
		t.Fatal("the medium-risk call did not start with its remember choice checked")
	}
	if err := tt.Click("Allow and remember"); err != nil {
		t.Fatal(err)
	}
	// A different command line is a different key and asks again.
	waitDialog(t, tt, a)
	if !tt.HasText("echo two") || !tt.HasText("bash") {
		t.Fatalf("the second dialog does not ask about echo two: %q", tt.Texts())
	}
	// Allow echo two once only, so it is not remembered.
	if err := tt.Click("Only this once"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("Allow"); err != nil {
		t.Fatal(err)
	}
	// So does the third command.
	waitDialog(t, tt, a)
	if !tt.HasText("pwd") || !tt.HasText("Run command") {
		t.Fatalf("the third dialog does not ask about pwd: %q", tt.Texts())
	}
	if err := tt.Click("Only this once"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("Allow"); err != nil {
		t.Fatal(err)
	}
	waitTurnDone(t, tt, a, 2)
	joined := strings.Join(fm.lastToolResults(), "\n")
	for _, want := range []string{"one", "two"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("tool results %q missing %q", joined, want)
		}
	}
	if !a.toolRemembered("bash", string(first)) {
		t.Fatal("the bash echo one command was not remembered")
	}
	if a.toolRemembered("bash", string(second)) || a.toolRemembered("bash", string(third)) {
		t.Fatal("remembering echo one also remembered another command")
	}
}
