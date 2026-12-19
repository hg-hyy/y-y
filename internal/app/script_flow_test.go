package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"yy/internal/approval"
)

// scriptCall builds a run_script tool call's arguments.
func scriptCall(id, script string) modelTurn {
	args, _ := json.Marshal(map[string]string{"script": script})
	return modelTurn{call: &modelCall{id: id, name: "run_script", args: string(args)}}
}

// TestRunScriptFlow checks run_script folds several reads into one call: the
// model asks once, the dialog shows the snippet, and only what the script
// printed comes back, not the file it read.
func TestRunScriptFlow(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("alpha\nbeta\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	fm, baseURL := newFakeModel(t,
		scriptCall("call-1", `const a = read("a.txt"); print(a.includes("alpha"), a.trim().split("\n").length);`),
		modelTurn{text: "all done"},
	)
	a, tt := appInProject(t, dir, baseURL, boolPtr(true), withGroups("script"))
	sendPrompt(t, tt, "look in a.txt")
	waitDialog(t, tt, a)
	if !tt.HasText("run_script") {
		t.Fatalf("the dialog does not name run_script: %q", tt.Texts())
	}
	if tt.HasText("Remember this call for this session") {
		t.Fatalf("run_script offered the remember box: %q", tt.Texts())
	}
	if err := tt.Click("Allow"); err != nil {
		t.Fatal(err)
	}
	waitTurnDone(t, tt, a, 2)
	joined := strings.Join(fm.lastToolResults(), "\n")
	if !strings.Contains(joined, "true 3") {
		t.Fatalf("tool result %q does not carry the script output", joined)
	}
	if strings.Contains(joined, "alpha\nbeta") {
		t.Fatalf("tool result %q leaked the file the script read", joined)
	}
}

// TestRunScriptDenied checks a refused run_script runs nothing and tells the
// model why.
func TestRunScriptDenied(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	fm, baseURL := newFakeModel(t,
		scriptCall("call-1", `print("should not run")`),
		modelTurn{text: "all done"},
	)
	a, tt := appInProject(t, dir, baseURL, boolPtr(true), withGroups("script"))
	sendPrompt(t, tt, "run a script")
	waitDialog(t, tt, a)
	if err := tt.Click("Deny"); err != nil {
		t.Fatal(err)
	}
	waitTurnDone(t, tt, a, 2)
	joined := strings.Join(fm.lastToolResults(), "\n")
	if !strings.Contains(joined, approval.ReasonDenied) || strings.Contains(joined, "should not run") {
		t.Fatalf("tool result %q, want the denial reason only", joined)
	}
}

// TestRunScriptRefusesSecrets checks a script cannot read a path the sandbox
// rules ask about: there is no dialog inside a script, so the read fails with
// the rule id and the secret never reaches the model.
func TestRunScriptRefusesSecrets(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ".env"), []byte("SECRET=1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	fm, baseURL := newFakeModel(t,
		scriptCall("call-1", `print(read(".env"))`),
		modelTurn{text: "all done"},
	)
	a, tt := appInProject(t, dir, baseURL, boolPtr(true), withGroups("script"))
	sendPrompt(t, tt, "read .env in a script")
	waitDialog(t, tt, a)
	if err := tt.Click("Allow"); err != nil {
		t.Fatal(err)
	}
	waitTurnDone(t, tt, a, 2)
	joined := strings.Join(fm.lastToolResults(), "\n")
	if !strings.Contains(joined, "floor-dotenv") {
		t.Fatalf("tool result %q does not name the rule", joined)
	}
	if strings.Contains(joined, "SECRET=1") {
		t.Fatalf("tool result %q leaked the secret", joined)
	}
}

// TestDeleteChatRemovesScriptStore checks a deleted chat's run_script store
// goes with it and /doctor reports the store's usage.
func TestDeleteChatRemovesScriptStore(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	_, baseURL := newFakeModel(t, modelTurn{text: "answer"})
	a, tt := appInProject(t, dir, baseURL, boolPtr(true), nil)
	sendPrompt(t, tt, "hi")
	waitTurnDone(t, tt, a, 2)
	sid := a.cur.sid
	store := scriptStoreDir(sid)
	if err := os.MkdirAll(store, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(store, "k.json"), []byte(`{"a":1}`), 0o600); err != nil {
		t.Fatal(err)
	}
	sendPrompt(t, tt, "/doctor")
	tt.Frame()
	reply := lastReplyText(a)
	if !strings.Contains(reply, "Script store: 1 files") {
		t.Fatalf("/doctor does not report the script store: %q", reply)
	}
	a.deleteConversation(a.cur)
	tt.Frame()
	if _, err := os.Stat(store); !os.IsNotExist(err) {
		t.Fatalf("the script store stayed at %s", store)
	}
}

// TestScriptStoreDir checks the store lives under yy's home folder, one
// folder per session, out of the workspace.
func TestScriptStoreDir(t *testing.T) {
	isolateProfile(t)
	got := scriptStoreDir("sess-1")
	if got == "" {
		t.Fatal("scriptStoreDir returned an empty path")
	}
	if !strings.HasSuffix(filepath.ToSlash(got), "/script-store/sess-1") {
		t.Errorf("scriptStoreDir = %q, want .../script-store/sess-1", got)
	}
	if d := scriptStoreDir(""); !strings.HasSuffix(filepath.ToSlash(d), "/script-store/default") {
		t.Errorf("scriptStoreDir(\"\") = %q, want .../script-store/default", d)
	}
}
