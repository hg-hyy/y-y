package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"yy/internal/tools"
)

// TestUndoRestoresShellChanges checks /undo puts the workspace back the way
// it was before a turn whose bash command changed files: the turn snapshot
// takes back what the file history alone never saw.
func TestUndoRestoresShellChanges(t *testing.T) {
	sh, err := tools.FindShell("")
	if err != nil {
		t.Skipf("no shell to run the command: %v", err)
	}
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, "note.txt"), "before\n")
	cmd := "printf 'after\\n' > note.txt; printf 'new\\n' > added.txt"
	if strings.HasPrefix(sh.Name, "pwsh") || strings.HasPrefix(sh.Name, "powershell") {
		cmd = "Set-Content -Path note.txt -Value after; Set-Content -Path added.txt -Value new"
	}
	args, _ := json.Marshal(map[string]string{"command": cmd})
	_, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call-1", name: "bash", args: string(args)}},
		modelTurn{text: "ran it"},
	)
	a, tt := projectApp(t, dir, baseURL)
	sendPrompt(t, tt, "change note.txt with the shell")
	waitTurnDone(t, tt, a, 2)
	if got, _ := os.ReadFile(filepath.Join(dir, "note.txt")); strings.TrimSpace(string(got)) != "after" {
		t.Fatalf("after the shell command note.txt = %q, want after", got)
	}
	if _, err := os.Stat(filepath.Join(dir, "added.txt")); err != nil {
		t.Fatalf("the shell command did not create added.txt: %v", err)
	}

	sendPrompt(t, tt, "/undo")
	waitDiffReady(t, tt, a)
	tt.Frame()
	if got, _ := os.ReadFile(filepath.Join(dir, "note.txt")); string(got) != "before\n" {
		t.Fatalf("after /undo note.txt = %q, want before", got)
	}
	if _, err := os.Stat(filepath.Join(dir, "added.txt")); !os.IsNotExist(err) {
		t.Fatalf("added.txt still exists after /undo: %v", err)
	}
	reply := lastReplyText(a)
	if !strings.Contains(reply, "Restored 2 file(s) to how they were before turn 1") ||
		!strings.Contains(reply, "Moved 1 file(s) the snapshot did not know to the undo trash") {
		t.Fatalf("/undo reply = %q", reply)
	}
	sendPrompt(t, tt, "/diff")
	waitDiffReady(t, tt, a)
	tt.Frame()
	reply = lastReplyText(a)
	if !strings.Contains(reply, "Workspace snapshots:") || !strings.Contains(reply, "turn 1 (1 file(s), undone)") {
		t.Fatalf("/diff after shell undo = %q", reply)
	}
}
