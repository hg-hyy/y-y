package app

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	evalpkg "yy/internal/eval"
)

// writeEvalCases writes cases as golden JSON files into a temp folder.
func writeEvalCases(t *testing.T, cases ...evalpkg.Case) string {
	t.Helper()
	dir := t.TempDir()
	for i, c := range cases {
		raw, err := json.MarshalIndent(c, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		name := filepath.Join(dir, c.ID+".json")
		if err := os.WriteFile(name, append(raw, '\n'), 0o644); err != nil {
			t.Fatal(err)
		}
		_ = i
	}
	return dir
}

// evalCLICase is a small scripted case: the model answers text and the case
// checks the final answer mentions want (or hello when want is empty).
func evalCLICase(id, text, want string) evalpkg.Case {
	return evalpkg.Case{
		ID:     id,
		Prompt: "say hello",
		Script: []evalpkg.Turn{{Text: text}},
		Expect: evalpkg.Expect{FinalContains: []string{want}},
	}
}

// TestEvalCLIPassesAndFailsReadOnly checks the read-only subcommand end to
// end: a passing case set exits 0 with a JSON report on stdout and the
// summary on stderr, a failing case exits 1 with the failure detail, and the
// command never writes the baseline (a missing baseline stays missing).
func TestEvalCLIPassesAndFailsReadOnly(t *testing.T) {
	passDir := writeEvalCases(t, evalCLICase("cli-pass", "hello world", "hello"))
	missingBaseline := filepath.Join(t.TempDir(), "baseline.json")
	var out, errb bytes.Buffer
	code := RunEvalCLI([]string{"-cases", passDir, "-baseline", missingBaseline}, &out, &errb)
	if code != 0 {
		t.Fatalf("passing cases exit code = %d, want 0 (stderr %q)", code, errb.String())
	}
	var rep evalpkg.Report
	if err := json.Unmarshal(out.Bytes(), &rep); err != nil {
		t.Fatalf("stdout is not a JSON report: %v\n%s", err, out.String())
	}
	if rep.Passed != 1 || rep.Failed != 0 || rep.Regressed != 0 || len(rep.Cases) != 1 || rep.Cases[0].Verdict != evalpkg.VerdictPass {
		t.Fatalf("report = %+v, want one passed case", rep)
	}
	if !strings.Contains(errb.String(), "1 cases, 1 passed, 0 failed, 0 regressed") {
		t.Fatalf("stderr summary = %q", errb.String())
	}
	if _, err := os.Stat(missingBaseline); err == nil {
		t.Fatal("yy eval wrote the baseline (it must be read-only)")
	}

	failDir := writeEvalCases(t, evalCLICase("cli-fail", "goodbye", "hello"))
	out.Reset()
	errb.Reset()
	code = RunEvalCLI([]string{"-cases", failDir, "-baseline", missingBaseline}, &out, &errb)
	if code != 1 {
		t.Fatalf("failing case exit code = %d, want 1", code)
	}
	rep = evalpkg.Report{}
	if err := json.Unmarshal(out.Bytes(), &rep); err != nil {
		t.Fatalf("stdout is not a JSON report: %v", err)
	}
	if rep.Failed != 1 || rep.Passed != 0 || len(rep.Cases) != 1 || rep.Cases[0].Verdict != evalpkg.VerdictFail {
		t.Fatalf("report = %+v, want one failed case", rep)
	}
	if !strings.Contains(rep.Cases[0].Detail, "does not contain") {
		t.Fatalf("failure detail = %q, want the expected/got text", rep.Cases[0].Detail)
	}
}

// TestEvalCLIBaselineGateAndErrors checks the baseline gate and usage errors:
// a baseline file that does not know the run's fingerprint fails with exit 1
// (and is left byte-for-byte unchanged, since the command is read-only), and
// a missing cases folder fails with exit 2.
func TestEvalCLIBaselineGateAndErrors(t *testing.T) {
	dir := writeEvalCases(t, evalCLICase("cli-pass", "hello world", "hello"))
	basePath := filepath.Join(t.TempDir(), "baseline.json")
	original := []byte(`{"runs":{"0000000000000000":{"fingerprint":"0000000000000000","model":"scripted","prompt_version":"x","cases":{"cli-pass":"pass"}}}}`)
	if err := os.WriteFile(basePath, original, 0o644); err != nil {
		t.Fatal(err)
	}
	var out, errb bytes.Buffer
	code := RunEvalCLI([]string{"-cases", dir, "-baseline", basePath}, &out, &errb)
	if code != 1 {
		t.Fatalf("unknown fingerprint exit code = %d, want 1 (stderr %q)", code, errb.String())
	}
	if !strings.Contains(errb.String(), "has no run for fingerprint") {
		t.Fatalf("stderr = %q, want the missing-fingerprint message", errb.String())
	}
	if out.Len() != 0 {
		t.Fatalf("stdout = %q, want no report when the baseline gate fails", out.String())
	}
	after, err := os.ReadFile(basePath)
	if err != nil || !bytes.Equal(after, original) {
		t.Fatalf("the baseline file changed: %v", err)
	}
	out.Reset()
	errb.Reset()
	if code := RunEvalCLI([]string{"-cases", filepath.Join(t.TempDir(), "missing")}, &out, &errb); code != 2 {
		t.Fatalf("missing cases folder exit code = %d, want 2", code)
	}
	if code := RunEvalCLI([]string{"-unknown"}, &out, &errb); code != 2 {
		t.Fatalf("unknown flag exit code = %d, want 2", code)
	}
}

// TestEvalCLIRepeatVarianceGate checks -repeat runs the set more than once
// and reports the pass-rate variance against the 0.10 gate, and that a
// repeat count below 1 is a usage error.
func TestEvalCLIRepeatVarianceGate(t *testing.T) {
	dir := writeEvalCases(t, evalCLICase("cli-repeat", "hello world", "hello"))
	missingBaseline := filepath.Join(t.TempDir(), "baseline.json")
	var out, errb bytes.Buffer
	code := RunEvalCLI([]string{"-cases", dir, "-baseline", missingBaseline, "-repeat", "3"}, &out, &errb)
	if code != 0 {
		t.Fatalf("-repeat 3 exit code = %d, want 0 (stderr %q)", code, errb.String())
	}
	if !strings.Contains(errb.String(), "3 runs, pass-rate variance 0.000 (gate: under 0.10)") {
		t.Fatalf("stderr = %q, want the variance summary", errb.String())
	}
	out.Reset()
	errb.Reset()
	if code := RunEvalCLI([]string{"-cases", dir, "-repeat", "0"}, &out, &errb); code != 2 {
		t.Fatalf("-repeat 0 exit code = %d, want 2 (stderr %q)", code, errb.String())
	}
}
