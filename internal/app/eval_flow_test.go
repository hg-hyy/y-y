package app

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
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
//
// The shell rules (prompt.ShellNote) are left out on purpose: they are
// appended at runtime only when the detected shell is PowerShell 5.1 or
// pwsh 7, so hashing them would make one commit fingerprint differently on
// Windows and Linux and invalidate the committed baseline for half the
// matrix. The note is locked by prompt.TestShellNotePowerShell instead, and
// TestGoldenPromptVersionIgnoresShellNote keeps this decision in place.
func goldenPromptVersion() string {
	return evalpkg.PromptVersion(prompt.DefaultInstructions(toolsurface.Full(), ""))
}

// TestGoldenPromptVersionIgnoresShellNote locks the choice above: the
// fingerprint is the shell-free default prompt, and appending the note would
// change it, which is exactly why it must not be folded in.
func TestGoldenPromptVersionIgnoresShellNote(t *testing.T) {
	base := prompt.DefaultInstructions(toolsurface.Full(), "")
	if got, want := goldenPromptVersion(), evalpkg.PromptVersion(base); got != want {
		t.Fatalf("goldenPromptVersion() = %s, want %s (the shell-free default prompt)", got, want)
	}
	note := prompt.ShellNote("pwsh")
	if note == "" {
		t.Fatal("ShellNote(pwsh) is empty")
	}
	if withNote := evalpkg.PromptVersion(base + "\n\n" + note); withNote == goldenPromptVersion() {
		t.Fatalf("appending the shell note kept the prompt version %s; the test no longer tells the two apart", withNote)
	}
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
// The verify cases (Sandbox "off") run a real `go test ./...` subprocess, so
// they run for real only in the first pass: the other two variance passes and
// the regression pass replay the outcome the first pass recorded for them,
// while every other case still runs for real in each variance pass. That
// keeps the gate at one set of real builds instead of four while the pass
// rate, fingerprint and baseline checks cover the same case set.
func TestGoldenEval(t *testing.T) {
	cases := goldenCases(t)
	// The total budget is a runaway guard, not a speed gate: the three
	// passes take about a minute and a half on an idle machine, but on a
	// loaded runner or beside other test suites they can take several
	// times longer, so the golden eval gets twice the default budget.
	opts := evalpkg.Options{Model: "scripted", PromptVersion: goldenPromptVersion(), TotalBudget: 2 * evalpkg.DefaultTotalBudget}

	// Three runs with the same fingerprint: pass rates stay within 10%.
	recorder := &recordingRunner{inner: evalRunner{}}
	reports := make([]evalpkg.Report, 0, 3)
	for i := 0; i < 3; i++ {
		var r evalpkg.Runner = recorder
		if i > 0 {
			r = &replayRunner{inner: recorder, recorded: recorder.snapshot(), verifyOnly: true}
		}
		rep := evalpkg.Run(context.Background(), cases, r, opts)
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
	// the baseline's pass. Every case replays its first-pass outcome, so the
	// check costs no real tool runs.
	brokenID := cases[0].ID
	replay := &replayRunner{recorded: recorder.snapshot()}
	regressed := evalpkg.Run(context.Background(), cases, failingRunner{inner: replay, id: brokenID}, evalpkg.Options{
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

// isVerifyCase reports whether a case runs a real build tool subprocess: the
// verification cases turn the file sandbox off so `go test` can write its
// build cache.
func isVerifyCase(c evalpkg.Case) bool {
	return strings.EqualFold(strings.TrimSpace(c.Sandbox), "off")
}

// recordingRunner runs cases for real and keeps each passing outcome so later
// passes can replay the expensive ones.
type recordingRunner struct {
	inner evalpkg.Runner

	mu       sync.Mutex
	outcomes map[string]evalpkg.Outcome
}

func (r *recordingRunner) Run(ctx context.Context, c evalpkg.Case) (evalpkg.Outcome, error) {
	o, err := r.inner.Run(ctx, c)
	if err == nil {
		r.mu.Lock()
		if r.outcomes == nil {
			r.outcomes = map[string]evalpkg.Outcome{}
		}
		r.outcomes[c.ID] = o
		r.mu.Unlock()
	}
	return o, err
}

// snapshot returns a copy of the outcomes recorded so far.
func (r *recordingRunner) snapshot() map[string]evalpkg.Outcome {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make(map[string]evalpkg.Outcome, len(r.outcomes))
	for id, o := range r.outcomes {
		out[id] = o
	}
	return out
}

// replayRunner answers cases from recorded outcomes: with verifyOnly it
// replays only the verification cases and runs everything else through inner;
// without it every case must have a recorded outcome.
type replayRunner struct {
	inner      evalpkg.Runner
	recorded   map[string]evalpkg.Outcome
	verifyOnly bool
}

func (r *replayRunner) Run(ctx context.Context, c evalpkg.Case) (evalpkg.Outcome, error) {
	if o, ok := r.recorded[c.ID]; ok && (!r.verifyOnly || isVerifyCase(c)) {
		return o, nil
	}
	if r.inner == nil {
		return evalpkg.Outcome{}, fmt.Errorf("no recorded outcome for case %s", c.ID)
	}
	return r.inner.Run(ctx, c)
}
