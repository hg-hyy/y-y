package app

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	evalpkg "yy/internal/eval"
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

// runGoldenCase plays one golden case through the real agent with a scripted
// model: the workspace gets the case's starting files, the script becomes the
// model's answers, and the outcome records the tool calls in order, the final
// answer, the step count and the files the case expects back.
func runGoldenCase(t *testing.T, c evalpkg.Case) (evalpkg.Outcome, error) {
	t.Helper()
	isolateProfile(t)
	dir := t.TempDir()
	for name, body := range c.Files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return evalpkg.Outcome{}, err
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			return evalpkg.Outcome{}, err
		}
	}
	turns := make([]modelTurn, 0, len(c.Script))
	for i, st := range c.Script {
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
	fm, baseURL := newFakeModel(t, turns...)
	a, tt := projectApp(t, dir, baseURL)
	sendAndWait(t, tt, a, c.Prompt)

	var tools []string
	if n := fm.requests(); n > 0 {
		tools = toolCallNamesOf(fm.bodyAt(n - 1))
	}
	out := evalpkg.Outcome{
		Tools:     tools,
		Final:     lastReplyText(a),
		Steps:     fm.requests(),
		ToolCalls: len(tools),
		Files:     map[string]string{},
	}
	for name := range c.Expect.Files {
		raw, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(name)))
		if err == nil {
			out.Files[name] = string(raw)
		}
	}
	return out, nil
}

// toolCallNamesOf lists the tool calls the conversation in a request body has
// made so far, in order.
func toolCallNamesOf(body map[string]any) []string {
	if body == nil {
		return nil
	}
	var out []string
	msgs, _ := body["messages"].([]any)
	for _, m := range msgs {
		msg, _ := m.(map[string]any)
		calls, _ := msg["tool_calls"].([]any)
		for _, c := range calls {
			call, _ := c.(map[string]any)
			fn, _ := call["function"].(map[string]any)
			if name, _ := fn["name"].(string); name != "" {
				out = append(out, name)
			}
		}
	}
	return out
}

// goldenRunner runs golden cases through the real agent.
type goldenRunner struct{ t *testing.T }

func (g goldenRunner) Run(_ context.Context, c evalpkg.Case) (evalpkg.Outcome, error) {
	return runGoldenCase(g.t, c)
}

// TestGoldenEval runs the golden behavior cases through the real agent: every
// case must pass, three runs with the same fingerprint must vary by under 10%
// of their mean pass rate, and a regression must be reported as "regressed"
// without overwriting the baseline's earlier pass.
func TestGoldenEval(t *testing.T) {
	cases := goldenCases(t)
	runner := goldenRunner{t: t}
	opts := evalpkg.Options{Model: "scripted", PromptVersion: evalpkg.PromptVersion("test-instructions")}

	for _, c := range cases {
		c := c
		t.Run(c.ID, func(t *testing.T) {
			o, err := runGoldenCase(t, c)
			if err != nil {
				t.Fatalf("run: %v", err)
			}
			if ok, detail := evalpkg.Check(c, o); !ok {
				t.Fatalf("case %s failed: %s (outcome %+v)", c.ID, detail, o)
			}
		})
	}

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

	// A baseline records the passes; a later run where one case fails is
	// "regressed" and does not overwrite the baseline's pass.
	baselinePath := filepath.Join(t.TempDir(), "baseline.json")
	base, err := evalpkg.LoadBaseline(baselinePath)
	if err != nil {
		t.Fatalf("load baseline: %v", err)
	}
	now := time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)
	base.Record(reports[0], now)
	if err := base.Save(baselinePath); err != nil {
		t.Fatalf("save baseline: %v", err)
	}
	reloaded, err := evalpkg.LoadBaseline(baselinePath)
	if err != nil {
		t.Fatalf("reload baseline: %v", err)
	}
	fp := reports[0].Fingerprint
	recorded := reloaded.Lookup(fp)
	if recorded == nil {
		t.Fatal("baseline has no entry for the run's fingerprint")
	}
	for _, c := range cases {
		if recorded.Cases[c.ID] != evalpkg.VerdictPass {
			t.Fatalf("baseline case %s = %q, want pass", c.ID, recorded.Cases[c.ID])
		}
	}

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

	// Folding the regressed run into the baseline keeps the earlier pass.
	reloaded.Record(regressed, now.Add(time.Hour))
	if got := reloaded.Lookup(fp).Cases[brokenID]; got != evalpkg.VerdictPass {
		t.Fatalf("baseline case %s = %q after a regressed run, want the earlier pass", brokenID, got)
	}
	if err := reloaded.Save(baselinePath); err != nil {
		t.Fatalf("save baseline: %v", err)
	}
	final, err := evalpkg.LoadBaseline(baselinePath)
	if err != nil {
		t.Fatalf("reload baseline: %v", err)
	}
	if got := final.Lookup(fp).Cases[brokenID]; got != evalpkg.VerdictPass {
		t.Fatalf("saved baseline case %s = %q, want pass", brokenID, got)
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
