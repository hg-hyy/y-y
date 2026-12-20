package app

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	evalpkg "yy/internal/eval"
	"yy/internal/prompt"
	"yy/internal/toolsurface"
)

// goldenCases loads the shared golden behavior cases.
func goldenCases(t *testing.T) []evalpkg.Case {
	t.Helper()
	cases, err := evalpkg.LoadCases(filepath.Join("..", "eval", "testdata", "golden"))
	if err != nil {
		t.Fatalf("load golden cases: %v", err)
	}
	if len(cases) == 0 {
		t.Fatal("no golden cases found")
	}
	return cases
}

// goldenPromptVersion hashes the runtime instructions with every optional
// tool group on, so a change to yy.md or the tool list changes the golden
// fingerprint without depending on the platform or a chat's transcript path.
func goldenPromptVersion() string {
	return evalpkg.PromptVersion(prompt.DefaultInstructions(toolsurface.Full(), ""))
}

// goldenTurns turns a case's script into the fake model's answers.
func goldenTurns(script []evalpkg.Turn) []modelTurn {
	turns := make([]modelTurn, 0, len(script))
	for i, st := range script {
		if st.Tool != "" {
			turns = append(turns, modelTurn{call: &modelCall{
				id:   fmt.Sprintf("call-%d", i+1),
				name: st.Tool,
				args: st.Args,
			}})
			continue
		}
		turns = append(turns, modelTurn{text: st.Text, finish: st.Finish})
	}
	return turns
}

// goldenBaselinePath is the committed baseline beside the golden cases.
func goldenBaselinePath() string {
	return filepath.Join("..", "eval", "testdata", "baseline.json")
}

// TestGoldenEval runs the golden behavior cases through the real agent core:
// every case must pass, three runs with the same fingerprint must vary by
// under 10% of their mean pass rate, the committed baseline must know the
// fingerprint and have every case passing, and a regression must be reported
// as "regressed" without overwriting the baseline's earlier pass. The
// baseline is refreshed only when YY_EVAL_UPDATE=1 is set, so a changed case
// set or prompt fails loudly until someone records the new baseline.
//
// The three variance runs below are the only full passes: a case's failure
// shows up in their Cases list with its detail (the earlier separate
// per-case subtest pass was removed to keep the package under go test's
// default 10-minute timeout after the real go test verification cases were
// added).
func TestGoldenEval(t *testing.T) {
	cases := goldenCases(t)
	runner := evalRunner{}
	opts := evalpkg.Options{Model: "scripted", PromptVersion: goldenPromptVersion()}

	// Three runs with the same fingerprint: pass rates stay within 10%.
	var reports []evalpkg.Report
	for i := 0; i < 3; i++ {
		rep := evalpkg.Run(context.Background(), cases, runner, opts)
		if rep.Failed != 0 || rep.Regressed != 0 || rep.Passed != len(cases) {
			t.Fatalf("run %d: passed %d failed %d regressed %d, cases %+v", i+1, rep.Passed, rep.Failed, rep.Regressed, rep.Cases)
		}
		if rep.PassRate != 1 {
			t.Fatalf("run %d: pass rate = %v, want 1", i+1, rep.PassRate)
		}
		reports = append(reports, rep)
	}
	if v := evalpkg.Variance(reports); v >= 0.10 {
		t.Fatalf("pass rate variance across 3 runs = %v, want under 0.10", v)
	}
	for i := 1; i < len(reports); i++ {
		if reports[i].Fingerprint != reports[0].Fingerprint {
			t.Fatalf("run %d fingerprint = %s, want %s", i+1, reports[i].Fingerprint, reports[0].Fingerprint)
		}
	}

	// The committed baseline: the same fingerprint must be recorded with
	// every case passing. A new fingerprint (changed cases, prompt or model)
	// fails until the baseline is refreshed on purpose.
	baselinePath := goldenBaselinePath()
	base, err := evalpkg.LoadBaseline(baselinePath)
	if err != nil {
		t.Fatalf("load baseline: %v", err)
	}
	fp := reports[0].Fingerprint
	update := os.Getenv("YY_EVAL_UPDATE") == "1"
	recorded := base.Lookup(fp)
	if recorded == nil && !update {
		t.Fatalf("baseline %s has no run for fingerprint %s; record it with YY_EVAL_UPDATE=1 go test ./internal/app -run TestGoldenEval -count=1", baselinePath, fp)
	}
	if recorded != nil {
		for _, c := range cases {
			if recorded.Cases[c.ID] != evalpkg.VerdictPass {
				t.Errorf("baseline case %s = %q, want pass", c.ID, recorded.Cases[c.ID])
			}
		}
	}
	if update {
		now := time.Now().UTC()
		base.Record(reports[0], now)
		if err := base.Save(baselinePath); err != nil {
			t.Fatalf("save baseline: %v", err)
		}
		reloaded, err := evalpkg.LoadBaseline(baselinePath)
		if err != nil {
			t.Fatalf("reload baseline: %v", err)
		}
		recorded = reloaded.Lookup(fp)
		if recorded == nil {
			t.Fatal("saved baseline has no entry for the run's fingerprint")
		}
	}

	// A later run where one case fails is "regressed" and does not overwrite
	// the baseline's pass.
	brokenID := cases[0].ID
	regressed := evalpkg.Run(context.Background(), cases, failingRunner{inner: runner, id: brokenID}, evalpkg.Options{
		Model:         opts.Model,
		PromptVersion: opts.PromptVersion,
		Baseline:      recorded,
	})
	if regressed.Passed != len(cases)-1 || regressed.Regressed != 1 || regressed.Failed != 0 {
		t.Fatalf("regressed run: passed %d failed %d regressed %d, cases %+v", regressed.Passed, regressed.Failed, regressed.Regressed, regressed.Cases)
	}
	var verdict string
	for _, r := range regressed.Cases {
		if r.ID == brokenID {
			verdict = r.Verdict
		}
	}
	if verdict != evalpkg.VerdictRegressed {
		t.Fatalf("case %s verdict = %q, want regressed", brokenID, verdict)
	}

	// Folding the regressed run into a copy of the baseline keeps the
	// earlier pass.
	check, err := evalpkg.LoadBaseline(baselinePath)
	if err != nil {
		t.Fatalf("load baseline for regression check: %v", err)
	}
	before := check.Lookup(fp).Cases[brokenID]
	check.Record(regressed, time.Now().UTC().Add(time.Hour))
	if got := check.Lookup(fp).Cases[brokenID]; got != before || got != evalpkg.VerdictPass {
		t.Fatalf("baseline case %s = %q after a regressed run, want the earlier pass", brokenID, got)
	}
	// The check is in memory only: the committed file keeps its recorded
	// timestamp and is not rewritten by a normal test run.
	after, err := evalpkg.LoadBaseline(baselinePath)
	if err != nil {
		t.Fatalf("reload baseline: %v", err)
	}
	if !after.Lookup(fp).UpdatedAt.Equal(recorded.UpdatedAt) {
		t.Fatalf("the test run rewrote the committed baseline: updated_at %v, want %v", after.Lookup(fp).UpdatedAt, recorded.UpdatedAt)
	}
}

// failingRunner makes one case fail, to script a regression against a
// baseline that had it passing.
type failingRunner struct {
	inner evalpkg.Runner
	id    string
}

func (f failingRunner) Run(ctx context.Context, c evalpkg.Case) (evalpkg.Outcome, error) {
	o, err := f.inner.Run(ctx, c)
	if err != nil || c.ID != f.id {
		return o, err
	}
	o.Final = "broken answer"
	o.Tools = nil
	o.Files = nil
	return o, nil
}
