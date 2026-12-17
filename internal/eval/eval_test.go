package eval

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestCheck(t *testing.T) {
	base := Case{
		ID: "c1",
		Expect: Expect{
			Tools:         []string{"read_file", "write_file"},
			FinalContains: []string{"done", "a.txt"},
			MaxSteps:      3,
			MaxToolCalls:  2,
			Files:         map[string]string{"a.txt": "hello"},
		},
	}
	good := Outcome{
		Tools:     []string{"read_file", "write_file"},
		Final:     "all done with a.txt",
		Steps:     2,
		ToolCalls: 2,
		Files:     map[string]string{"a.txt": "hello"},
	}
	if ok, detail := Check(base, good); !ok {
		t.Fatalf("good outcome failed: %s", detail)
	}
	rows := []struct {
		name string
		mod  func(*Outcome)
		want string
	}{
		{"too few tools", func(o *Outcome) { o.Tools = []string{"read_file"} }, "tools = [read_file], want [read_file write_file]"},
		{"wrong tool order", func(o *Outcome) { o.Tools = []string{"write_file", "read_file"} }, "tools = [write_file read_file], want [read_file write_file]"},
		{"extra tool", func(o *Outcome) { o.Tools = append(o.Tools, "bash") }, "want [read_file write_file]"},
		{"missing final text", func(o *Outcome) { o.Final = "all done" }, `does not contain "a.txt"`},
		{"over step limit", func(o *Outcome) { o.Steps = 4 }, "steps = 4, over the limit 3"},
		{"over tool call limit", func(o *Outcome) { o.ToolCalls = 3 }, "tool calls = 3, over the limit 2"},
		{"wrong file content", func(o *Outcome) { o.Files["a.txt"] = "bye" }, `file a.txt = "bye", want "hello"`},
		{"missing file", func(o *Outcome) { delete(o.Files, "a.txt") }, `file a.txt = "", want "hello"`},
	}
	for _, tc := range rows {
		t.Run(tc.name, func(t *testing.T) {
			o := good
			o.Tools = append([]string(nil), good.Tools...)
			o.Files = map[string]string{}
			for k, v := range good.Files {
				o.Files[k] = v
			}
			tc.mod(&o)
			ok, detail := Check(base, o)
			if ok {
				t.Fatal("Check passed, want failure")
			}
			if !strings.Contains(detail, tc.want) {
				t.Fatalf("detail = %q, want it to contain %q", detail, tc.want)
			}
		})
	}
}

func TestPromptVersion(t *testing.T) {
	a := PromptVersion("you are yy")
	if len(a) != 12 {
		t.Fatalf("PromptVersion length = %d, want 12", len(a))
	}
	if a != PromptVersion("you are yy") {
		t.Fatal("same prompt has two versions")
	}
	if a == PromptVersion("you are yy.") {
		t.Fatal("a changed prompt kept its version")
	}
}

func TestFingerprint(t *testing.T) {
	cases := []Case{
		{ID: "b", Prompt: "second"},
		{ID: "a", Prompt: "first", Expect: Expect{Tools: []string{"read_file"}}},
	}
	fp := Fingerprint(cases, "gpt-4.1-mini", "v1")
	if len(fp) != 16 {
		t.Fatalf("fingerprint length = %d, want 16", len(fp))
	}
	reordered := []Case{cases[1], cases[0]}
	if Fingerprint(reordered, "gpt-4.1-mini", "v1") != fp {
		t.Fatal("case order changed the fingerprint")
	}
	if Fingerprint(cases, "gpt-4.1", "v1") == fp {
		t.Fatal("a different model kept the fingerprint")
	}
	if Fingerprint(cases, "gpt-4.1-mini", "v2") == fp {
		t.Fatal("a different prompt version kept the fingerprint")
	}
	changed := []Case{cases[0], {ID: "a", Prompt: "first", Expect: Expect{Tools: []string{"bash"}}}}
	if Fingerprint(changed, "gpt-4.1-mini", "v1") == fp {
		t.Fatal("a changed expectation kept the fingerprint")
	}
	more := append(append([]Case(nil), cases...), Case{ID: "c", Prompt: "third"})
	if Fingerprint(more, "gpt-4.1-mini", "v1") == fp {
		t.Fatal("an added case kept the fingerprint")
	}
}

// outcomeRunner answers each case from a table, so a test can script what the
// harness observed without a real agent.
type outcomeRunner map[string]Outcome

func (r outcomeRunner) Run(_ context.Context, c Case) (Outcome, error) {
	if o, ok := r[c.ID]; ok {
		return o, nil
	}
	return Outcome{}, errors.New("no scripted outcome for " + c.ID)
}

func evalCases() []Case {
	return []Case{
		{ID: "a", Expect: Expect{FinalContains: []string{"ok"}}},
		{ID: "b", Expect: Expect{FinalContains: []string{"ok"}}},
		{ID: "c", Expect: Expect{FinalContains: []string{"ok"}}},
	}
}

func TestRunVerdicts(t *testing.T) {
	cases := evalCases()
	runner := outcomeRunner{
		"a": {Final: "ok"},
		"b": {Final: "nothing useful"},
		"c": {Final: "ok"},
	}
	// Without a baseline a failing case is "fail".
	rep := Run(context.Background(), cases, runner, Options{Model: "m", PromptVersion: "p"})
	if rep.Passed != 2 || rep.Failed != 1 || rep.Regressed != 0 {
		t.Fatalf("report counts = passed %d failed %d regressed %d, want 2/1/0", rep.Passed, rep.Failed, rep.Regressed)
	}
	if rep.PassRate < 0.66 || rep.PassRate > 0.67 {
		t.Fatalf("pass rate = %v, want 2/3", rep.PassRate)
	}
	if rep.Cases[1].Verdict != VerdictFail || rep.Cases[1].Detail == "" {
		t.Fatalf("case b = %+v, want fail with detail", rep.Cases[1])
	}

	// A baseline with the same fingerprint had b passing: now it regressed.
	same := &BaselineRun{
		Fingerprint: rep.Fingerprint,
		Cases:       map[string]string{"a": VerdictPass, "b": VerdictPass, "c": VerdictPass},
	}
	rep = Run(context.Background(), cases, runner, Options{Model: "m", PromptVersion: "p", Baseline: same})
	if rep.Passed != 2 || rep.Failed != 0 || rep.Regressed != 1 {
		t.Fatalf("report counts = passed %d failed %d regressed %d, want 2/0/1", rep.Passed, rep.Failed, rep.Regressed)
	}
	if rep.Cases[1].Verdict != VerdictRegressed {
		t.Fatalf("case b verdict = %q, want regressed", rep.Cases[1].Verdict)
	}

	// A baseline that failed b too keeps it "fail", not a regression.
	failedBefore := &BaselineRun{
		Fingerprint: rep.Fingerprint,
		Cases:       map[string]string{"a": VerdictPass, "b": VerdictFail, "c": VerdictPass},
	}
	rep = Run(context.Background(), cases, runner, Options{Model: "m", PromptVersion: "p", Baseline: failedBefore})
	if rep.Regressed != 0 || rep.Failed != 1 {
		t.Fatalf("report counts = failed %d regressed %d, want 1/0", rep.Failed, rep.Regressed)
	}

	// A baseline of another fingerprint is ignored: the run is not comparable.
	other := &BaselineRun{
		Fingerprint: "0000000000000000",
		Cases:       map[string]string{"a": VerdictPass, "b": VerdictPass, "c": VerdictPass},
	}
	rep = Run(context.Background(), cases, runner, Options{Model: "m", PromptVersion: "p", Baseline: other})
	if rep.Regressed != 0 || rep.Failed != 1 {
		t.Fatalf("mismatched baseline: failed %d regressed %d, want 1/0", rep.Failed, rep.Regressed)
	}

	// A runner error fails the case and says so.
	rep = Run(context.Background(), []Case{{ID: "z"}}, outcomeRunner{}, Options{Model: "m"})
	if rep.Failed != 1 || !strings.Contains(rep.Cases[0].Detail, "runner error: no scripted outcome for z") {
		t.Fatalf("runner error case = %+v", rep.Cases[0])
	}

	// An empty set has no pass rate and no panic.
	if rep := Run(context.Background(), nil, runner, Options{}); rep.PassRate != 0 || len(rep.Cases) != 0 {
		t.Fatalf("empty run = %+v", rep)
	}
}

func TestRunJudge(t *testing.T) {
	cases := []Case{{ID: "a", Rubric: "says hello", Expect: Expect{FinalContains: []string{"ok"}}}}
	runner := outcomeRunner{"a": {Final: "ok"}}
	calls := 0
	judge := JudgeFunc(func(_ context.Context, c Case, o Outcome) (bool, string) {
		calls++
		if c.Rubric == "" || o.Final != "ok" {
			t.Errorf("judge got case %+v outcome %+v", c, o)
		}
		return false, "it never greets"
	})
	rep := Run(context.Background(), cases, runner, Options{Judge: judge})
	if calls != 1 {
		t.Fatalf("judge called %d times, want 1", calls)
	}
	if rep.Failed != 1 || rep.Cases[0].Verdict != VerdictFail || !strings.Contains(rep.Cases[0].Detail, "judge: it never greets") {
		t.Fatalf("judged case = %+v", rep.Cases[0])
	}
	// Without a rubric the judge is not consulted, even when one is set.
	calls = 0
	noRubric := []Case{{ID: "a", Expect: Expect{FinalContains: []string{"ok"}}}}
	if rep := Run(context.Background(), noRubric, runner, Options{Judge: judge}); rep.Passed != 1 || calls != 0 {
		t.Fatalf("no-rubric run = passed %d, judge calls %d", rep.Passed, calls)
	}
	// A judge that passes keeps the case passing.
	okJudge := JudgeFunc(func(context.Context, Case, Outcome) (bool, string) { return true, "" })
	if rep := Run(context.Background(), cases, runner, Options{Judge: okJudge}); rep.Passed != 1 || rep.Failed != 0 {
		t.Fatalf("passing judge run = %+v", rep)
	}
}

func TestVariance(t *testing.T) {
	if v := Variance(nil); v != 0 {
		t.Fatalf("empty variance = %v", v)
	}
	if v := Variance([]Report{{PassRate: 1}}); v != 0 {
		t.Fatalf("single run variance = %v", v)
	}
	same := []Report{{PassRate: 0.9}, {PassRate: 0.9}, {PassRate: 0.9}}
	if v := Variance(same); v != 0 {
		t.Fatalf("identical runs variance = %v", v)
	}
	spread := []Report{{PassRate: 0.9}, {PassRate: 1.0}, {PassRate: 0.95}}
	v := Variance(spread)
	want := 0.1 / 0.95
	if v < want-1e-9 || v > want+1e-9 {
		t.Fatalf("spread variance = %v, want %v", v, want)
	}
	if Variance([]Report{{PassRate: 0}, {PassRate: 0}}) != 0 {
		t.Fatal("all-zero runs should have zero variance")
	}
}

func TestBaselineRecordSaveAndReload(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "baseline.json")
	// A missing file loads as an empty baseline.
	b, err := LoadBaseline(path)
	if err != nil {
		t.Fatalf("LoadBaseline missing: %v", err)
	}
	if len(b.Runs) != 0 || b.Lookup("x") != nil {
		t.Fatalf("empty baseline = %+v", b)
	}

	t0 := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	first := Report{
		Fingerprint: "fp-one", Model: "m", PromptVersion: "p",
		Cases: []CaseResult{
			{ID: "a", Verdict: VerdictPass},
			{ID: "b", Verdict: VerdictFail},
		},
	}
	b.Record(first, t0)
	if err := b.Save(path); err != nil {
		t.Fatalf("Save: %v", err)
	}
	loaded, err := LoadBaseline(path)
	if err != nil {
		t.Fatalf("LoadBaseline: %v", err)
	}
	run := loaded.Lookup("fp-one")
	if run == nil {
		t.Fatal("recorded fingerprint is missing after reload")
	}
	if run.Model != "m" || run.PromptVersion != "p" || !run.UpdatedAt.Equal(t0) {
		t.Fatalf("run metadata = %+v", run)
	}
	if run.Cases["a"] != VerdictPass || run.Cases["b"] != VerdictFail {
		t.Fatalf("run cases = %v", run.Cases)
	}

	// A later run where a regressed: the baseline keeps the earlier pass.
	second := Report{
		Fingerprint: "fp-one", Model: "m", PromptVersion: "p",
		Cases: []CaseResult{
			{ID: "a", Verdict: VerdictRegressed},
			{ID: "b", Verdict: VerdictPass},
			{ID: "c", Verdict: VerdictPass},
		},
	}
	loaded.Record(second, t0.Add(time.Hour))
	run = loaded.Lookup("fp-one")
	if run.Cases["a"] != VerdictPass {
		t.Fatalf("regressed case overwrote the baseline: %v", run.Cases)
	}
	if run.Cases["b"] != VerdictPass || run.Cases["c"] != VerdictPass {
		t.Fatalf("updated cases = %v", run.Cases)
	}
	if !run.UpdatedAt.Equal(t0.Add(time.Hour)) {
		t.Fatalf("UpdatedAt = %v, want the later time", run.UpdatedAt)
	}

	// Another fingerprint is stored alongside, not instead.
	other := Report{Fingerprint: "fp-two", Model: "m2", PromptVersion: "p2", Cases: []CaseResult{{ID: "a", Verdict: VerdictPass}}}
	loaded.Record(other, t0.Add(2*time.Hour))
	if loaded.Lookup("fp-one") == nil || loaded.Lookup("fp-two") == nil {
		t.Fatalf("runs after recording another fingerprint = %v", loaded.Runs)
	}
	if loaded.Lookup("fp-two").Model != "m2" || loaded.Lookup("fp-one").Cases["c"] != VerdictPass {
		t.Fatalf("runs were mixed up: %+v", loaded.Runs)
	}

	// Lookup hands back a copy: mutating it does not touch the file's state.
	cp := loaded.Lookup("fp-one")
	cp.Cases["a"] = VerdictFail
	if loaded.Lookup("fp-one").Cases["a"] != VerdictPass {
		t.Fatal("Lookup exposed the stored map")
	}

	if err := loaded.Save(path); err != nil {
		t.Fatalf("Save: %v", err)
	}
	again, err := LoadBaseline(path)
	if err != nil {
		t.Fatalf("LoadBaseline: %v", err)
	}
	if len(again.Runs) != 2 || again.Lookup("fp-two") == nil {
		t.Fatalf("reloaded runs = %+v", again.Runs)
	}

	// A nil baseline file has no lookup.
	var nilFile *BaselineFile
	if nilFile.Lookup("fp-one") != nil {
		t.Fatal("nil baseline returned a run")
	}
	// A broken file is an error, not an empty baseline.
	if err := os.WriteFile(path, []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadBaseline(path); err == nil || !strings.Contains(err.Error(), "baseline") {
		t.Fatalf("LoadBaseline on broken JSON = %v, want an error", err)
	}
}

func TestLoadCases(t *testing.T) {
	cases, err := LoadCases(filepath.Join("testdata", "golden"))
	if err != nil {
		t.Fatalf("LoadCases golden: %v", err)
	}
	if len(cases) != 10 {
		t.Fatalf("golden cases = %d, want 10", len(cases))
	}
	for i, c := range cases {
		if c.ID == "" || c.Prompt == "" || len(c.Script) == 0 {
			t.Errorf("case %d is incomplete: %+v", i, c)
		}
		if i > 0 && cases[i-1].ID >= c.ID {
			t.Errorf("cases are not sorted by id: %q before %q", cases[i-1].ID, c.ID)
		}
	}

	dir := t.TempDir()
	write := func(name, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("b.json", `{"id":"b","prompt":"p","script":[{"text":"x"}]}`)
	write("a.json", `{"id":"a","prompt":"p","script":[{"text":"x"}]}`)
	write("notes.txt", "not a case")
	if err := os.Mkdir(filepath.Join(dir, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "sub", "c.json"), []byte(`{"id":"c"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := LoadCases(dir)
	if err != nil {
		t.Fatalf("LoadCases: %v", err)
	}
	if len(got) != 2 || got[0].ID != "a" || got[1].ID != "b" {
		t.Fatalf("cases = %+v, want a then b", got)
	}

	bad := t.TempDir()
	if err := os.WriteFile(filepath.Join(bad, "bad.json"), []byte(`{"id":`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadCases(bad); err == nil || !strings.Contains(err.Error(), "bad.json") {
		t.Fatalf("LoadCases broken JSON = %v, want an error naming the file", err)
	}
	noID := t.TempDir()
	if err := os.WriteFile(filepath.Join(noID, "noid.json"), []byte(`{"prompt":"p"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadCases(noID); err == nil || !strings.Contains(err.Error(), "no id") {
		t.Fatalf("LoadCases missing id = %v, want an error", err)
	}
	dup := t.TempDir()
	for _, name := range []string{"one.json", "two.json"} {
		if err := os.WriteFile(filepath.Join(dup, name), []byte(`{"id":"same","prompt":"p"}`), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := LoadCases(dup); err == nil || !strings.Contains(err.Error(), "duplicate case id") {
		t.Fatalf("LoadCases duplicate id = %v, want an error", err)
	}
	if _, err := LoadCases(filepath.Join(t.TempDir(), "missing")); err == nil {
		t.Fatal("LoadCases on a missing dir returned no error")
	}
}
