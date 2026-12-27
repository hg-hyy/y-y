package app

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	evalpkg "yy/internal/eval"
	"yy/internal/toolsurface"
)

// writeModelsFile writes a models.json into the isolated profile folder.
func writeModelsFile(t *testing.T, body string) {
	t.Helper()
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(home, ".yy")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "models.json"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

const deprecatedModelsJSON = `{
  "old-model": {"input": 1, "output": 2, "deprecated": true, "replaced_by": "new-model"},
  "bare-old": {"input": 1, "output": 2, "deprecated": true},
  "new-model": {"input": 1, "output": 2, "version": "2026-12"}
}`

// TestModelDeprecationHint checks the hint text for a deprecated model with
// and without a named replacement, and that other models get no hint.
func TestModelDeprecationHint(t *testing.T) {
	isolateProfile(t)
	writeModelsFile(t, deprecatedModelsJSON)

	cases := []struct {
		model string
		want  string
	}{
		{"old-model", "Model old-model is deprecated; use new-model instead."},
		{"bare-old", "Model bare-old is deprecated."},
		{"new-model", ""},
		{"unknown", ""},
		{"", ""},
	}
	for _, c := range cases {
		if got := modelDeprecationHint(c.model); got != c.want {
			t.Errorf("modelDeprecationHint(%q) = %q, want %q", c.model, got, c.want)
		}
	}
}

// TestModelDeprecationShownInCommandsAndTurn checks a deprecated model still
// runs and is flagged where the person sees it: /model, /model <name>,
// /doctor and above the reply of a turn.
func TestModelDeprecationShownInCommandsAndTurn(t *testing.T) {
	isolateProfile(t)
	writeModelsFile(t, deprecatedModelsJSON)
	fm, baseURL := newFakeModel(t, modelTurn{text: "still answers"})
	a := newTestApp(t, config{BaseURL: baseURL, APIKey: "test", Model: "old-model", Theme: "dark", Approval: "auto"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()

	sendPrompt(t, tt, "/model")
	tt.Frame()
	reply := lastReplyText(a)
	if !strings.Contains(reply, "Model: old-model") {
		t.Fatalf("/model reply = %q, want the current model", reply)
	}
	if !strings.Contains(reply, "Model old-model is deprecated; use new-model instead.") {
		t.Fatalf("/model reply = %q, want the deprecation hint", reply)
	}

	// Switching to a deprecated model also says so.
	sendPrompt(t, tt, "/model bare-old")
	tt.Frame()
	if a.cfg.Model != "bare-old" {
		t.Fatalf("model = %q, want bare-old", a.cfg.Model)
	}
	if !tt.HasText("Model bare-old is deprecated.") {
		t.Fatalf("switch notice lacks the deprecation hint: %q", tt.Texts())
	}

	sendPrompt(t, tt, "/doctor")
	tt.Frame()
	if reply := lastReplyText(a); !strings.Contains(reply, "Model bare-old is deprecated.") {
		t.Fatalf("/doctor reply = %q, want the deprecation hint", reply)
	}

	// A turn on a deprecated model runs and shows the hint above the reply.
	before := len(a.turns.Peek())
	sendPrompt(t, tt, "hello")
	waitTurnDone(t, tt, a, before+2)
	waitRequests(t, tt, fm, 1)
	if !strings.Contains(lastReplyText(a), "still answers") {
		t.Fatalf("reply = %q, want the model answer", lastReplyText(a))
	}
	shown := false
	for _, trn := range a.turns.Peek() {
		if trn.note != nil && strings.Contains(trn.note.Peek(), "Model bare-old is deprecated.") {
			shown = true
		}
	}
	if !shown {
		t.Fatalf("the turn note lacks the deprecation hint: %q", tt.Texts())
	}
}

// TestEvalCLIModelVersionInFingerprint checks the eval CLI carries the pinned
// model version into the fingerprint and the report: an explicit
// -model-version wins, otherwise the version models.json pins for the
// scripted model is used, and two versions get different fingerprints.
func TestEvalCLIModelVersionInFingerprint(t *testing.T) {
	isolateProfile(t)
	writeModelsFile(t, deprecatedModelsJSON)

	dir := writeEvalCases(t, evalCLICase("cli-version", "hello world", "hello"))
	cases, err := evalpkg.LoadCases(dir)
	if err != nil {
		t.Fatal(err)
	}
	pv := evalRunFingerprint(cases, "prompt", "2026-12")
	if same := evalRunFingerprint(cases, "prompt", "2026-12"); same != pv {
		t.Fatalf("same inputs gave different fingerprints: %s vs %s", pv, same)
	}
	if other := evalRunFingerprint(cases, "prompt", "2026-11"); other == pv {
		t.Fatalf("a different model version kept fingerprint %s", pv)
	}

	missingBaseline := filepath.Join(t.TempDir(), "baseline.json")
	var out, errb bytes.Buffer
	code := RunEvalCLI([]string{"-cases", dir, "-baseline", missingBaseline, "-model-version", "v2"}, &out, &errb)
	if code != 0 {
		t.Fatalf("-model-version v2 exit code = %d, want 0 (stderr %q)", code, errb.String())
	}
	var rep evalpkg.Report
	if err := json.Unmarshal(out.Bytes(), &rep); err != nil {
		t.Fatalf("stdout is not a JSON report: %v\n%s", err, out.String())
	}
	if rep.ModelVersion != "v2" {
		t.Fatalf("report model version = %q, want v2", rep.ModelVersion)
	}
	if rep.ToolSchema != toolsurface.SchemaVersion {
		t.Fatalf("report tool schema = %d, want %d", rep.ToolSchema, toolsurface.SchemaVersion)
	}
	if !strings.Contains(errb.String(), "model version v2") {
		t.Fatalf("stderr = %q, want the model version in the summary", errb.String())
	}

	// Without the flag the version pinned in models.json for "scripted" is
	// used (here "2026-12", since Lookup matches the prefix "scripted" only
	// by exact name; write it explicitly).
	writeModelsFile(t, `{"scripted": {"input": 1, "output": 2, "version": "2026-12"}}`)
	out.Reset()
	errb.Reset()
	code = RunEvalCLI([]string{"-cases", dir, "-baseline", missingBaseline}, &out, &errb)
	if code != 0 {
		t.Fatalf("default version exit code = %d, want 0 (stderr %q)", code, errb.String())
	}
	rep = evalpkg.Report{}
	if err := json.Unmarshal(out.Bytes(), &rep); err != nil {
		t.Fatalf("stdout is not a JSON report: %v", err)
	}
	if rep.ModelVersion != "2026-12" {
		t.Fatalf("default model version = %q, want the models.json pin 2026-12", rep.ModelVersion)
	}
	if !strings.Contains(errb.String(), "model version 2026-12") {
		t.Fatalf("stderr = %q, want the pinned version in the summary", errb.String())
	}
}
