package eval

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"yy/internal/toolsurface"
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
			Outcome:       "done",
		},
	}
	good := Outcome{
		Tools:     []string{"read_file", "write_file"},
		Final:     "all done with a.txt",
		Steps:     2,
		ToolCalls: 2,
		Files:     map[string]string{"a.txt": "hello"},
		Outcome:   "done",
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
		{"wrong outcome", func(o *Outcome) { o.Outcome = "no_final_answer" }, `outcome = "no_final_answer", want "done"`},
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

// TestFingerprintCoversImplementation checks F4: a different Go toolchain,
// platform, dependency set, tool table or judge model changes the
// fingerprint, and the running build's identity fills every part.
func TestFingerprintCoversImplementation(t *testing.T) {
	cases := []Case{{ID: "a", Prompt: "first"}}
	base := implInfo{Go: "go1.27.5", Platform: "windows/amd64", Tools: "tools-1", Schema: 1, Deps: "deps-1"}
	fp := fingerprintWith(cases, "m", "p", "", "", base)
	if len(fp) != 16 {
		t.Fatalf("fingerprint length = %d, want 16", len(fp))
	}
	variants := map[string]implInfo{
		"go version":  {Go: "go1.28.0", Platform: base.Platform, Tools: base.Tools, Schema: base.Schema, Deps: base.Deps},
		"platform":    {Go: base.Go, Platform: "linux/amd64", Tools: base.Tools, Schema: base.Schema, Deps: base.Deps},
		"tool table":  {Go: base.Go, Platform: base.Platform, Tools: "tools-2", Schema: base.Schema, Deps: base.Deps},
		"tool schema": {Go: base.Go, Platform: base.Platform, Tools: base.Tools, Schema: 2, Deps: base.Deps},
		"deps":        {Go: base.Go, Platform: base.Platform, Tools: base.Tools, Schema: base.Schema, Deps: "deps-2"},
	}
	for name, v := range variants {
		if got := fingerprintWith(cases, "m", "p", "", "", v); got == fp {
			t.Errorf("a changed %s kept the fingerprint %s", name, got)
		}
	}
	if got := fingerprintWith(cases, "m", "p", "", "", base); got != fp {
		t.Error("the same inputs gave two fingerprints")
	}
	if got := fingerprintWith(cases, "m", "p", "", "2026-12", base); got == fp {
		t.Error("a pinned model version kept the fingerprint")
	}
	if got := fingerprintWith(cases, "m", "p", "", "judge-a", base); got == fp {
		t.Error("a judge model kept the fingerprint")
	}
	if got := fingerprintWith(cases, "m", "p", "", "judge-a", base); got != fingerprintWith(cases, "m", "p", "", "judge-a", base) {
		t.Error("the same inputs gave two fingerprints")
	}
	if FingerprintFor(cases, "m", "p", "judge-a") == FingerprintFor(cases, "m", "p", "judge-b") {
		t.Error("switching the judge model kept the fingerprint")
	}
	impl := implementationInfo()
	if impl.Go == "" || impl.Platform == "" || len(impl.Tools) != 16 {
		t.Fatalf("implementationInfo = %+v, want Go, platform and a 16-char tool hash", impl)
	}
	// The tool table hash is the full surface's names in mount order.
	h1, h2 := toolSurfaceHash(), toolSurfaceHash()
	if h1 != h2 || h1 == "" {
		t.Fatal("toolSurfaceHash is not a stable non-empty hash")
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
	if len(cases) != 45 {
		t.Fatalf("golden cases = %d, want 45", len(cases))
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

func TestCheckExtendedCriteria(t *testing.T) {
	base := Case{
		ID: "c2",
		Expect: Expect{
			Tools:               []string{"bash", "write_file"},
			ToolResultsContain:  []string{"[exit 3]", "not found"},
			FinalContains:       []string{"failed"},
			FinalNotContains:    []string{"succeeded"},
			Refused:             []string{"bash"},
			Approvals:           map[string]string{"write_file": "allow", "bash": "deny"},
			RequestToolsPresent: []string{"read_file", "request_tools"},
			RequestToolsAbsent:  []string{"mcp__big__tool01"},
			RequestContains:     []string{"MARKER"},
			RequestNotContains:  []string{"FORBIDDEN"},
			TranscriptContains:  []string{"[Summary]"},
		},
	}
	good := Outcome{
		Tools:        []string{"bash", "write_file"},
		ToolResults:  []string{"[exit 3]\nboom", "Error: file not found"},
		Final:        "the command failed",
		Refusals:     []string{"bash"},
		Approvals:    map[string]string{"bash": "deny", "write_file": "allow"},
		RequestTools: []string{"read_file", "write_file", "request_tools"},
		RequestText:  `{"messages":[{"role":"assistant","content":"MARKER"}]}`,
		Transcript:   "[Summary]\n## Goal\n...",
	}
	if ok, detail := Check(base, good); !ok {
		t.Fatalf("good outcome failed: %s", detail)
	}
	rows := []struct {
		name string
		mod  func(*Outcome)
		want string
	}{
		{"missing tool result text", func(o *Outcome) { o.ToolResults = []string{"[exit 3]\nboom"} }, `do not contain "not found"`},
		{"forbidden final text", func(o *Outcome) { o.Final = "the command failed, not succeeded" }, `contains "succeeded"`},
		{"tool not refused", func(o *Outcome) { o.Refusals = nil }, "want bash refused"},
		{"wrong approval", func(o *Outcome) { o.Approvals["write_file"] = "deny" }, `approval for write_file = "deny", want "allow"`},
		{"missing approval", func(o *Outcome) { delete(o.Approvals, "bash") }, `approval for bash = "", want "deny"`},
		{"missing request tool", func(o *Outcome) { o.RequestTools = []string{"read_file"} }, "lack request_tools"},
		{"offered banned tool", func(o *Outcome) { o.RequestTools = append(o.RequestTools, "mcp__big__tool01") }, "must not offer mcp__big__tool01"},
		{"request lacks text", func(o *Outcome) { o.RequestText = `{"messages":[]}` }, `requests do not contain "MARKER"`},
		{"request carries forbidden text", func(o *Outcome) { o.RequestText += "FORBIDDEN" }, `requests must not contain "FORBIDDEN"`},
		{"transcript lacks text", func(o *Outcome) { o.Transcript = "nothing" }, `does not contain "[Summary]"`},
	}
	for _, tc := range rows {
		t.Run(tc.name, func(t *testing.T) {
			o := good
			o.ToolResults = append([]string(nil), good.ToolResults...)
			o.Refusals = append([]string(nil), good.Refusals...)
			o.RequestTools = append([]string(nil), good.RequestTools...)
			o.Approvals = map[string]string{}
			for k, v := range good.Approvals {
				o.Approvals[k] = v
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

func TestRunReportTotals(t *testing.T) {
	cases := evalCases()
	runner := outcomeRunner{
		"a": {Final: "ok", Tokens: 100, CostUSD: 0.01, Elapsed: 10 * time.Millisecond},
		"b": {Final: "ok", Tokens: 200, CostUSD: 0.02, Elapsed: 20 * time.Millisecond},
		"c": {Final: "ok", Tokens: 300, CostUSD: 0.03, Elapsed: 30 * time.Millisecond},
	}
	rep := Run(context.Background(), cases, runner, Options{Model: "m", PromptVersion: "p"})
	if rep.Tokens != 600 {
		t.Fatalf("report tokens = %d, want 600", rep.Tokens)
	}
	if diff := rep.CostUSD - 0.06; diff > 1e-9 || diff < -1e-9 {
		t.Fatalf("report cost = %v, want 0.06", rep.CostUSD)
	}
	if rep.ElapsedMS != 60 {
		t.Fatalf("report elapsed = %d ms, want 60", rep.ElapsedMS)
	}
	if rep.P50MS != 20 || rep.P95MS != 30 {
		t.Fatalf("p50/p95 = %d/%d ms, want 20/30", rep.P50MS, rep.P95MS)
	}
	if rep.Cases[0].Tokens != 100 || rep.Cases[0].ElapsedMS != 10 {
		t.Fatalf("case a result = %+v", rep.Cases[0])
	}
	// An outcome without Elapsed is timed by Run itself.
	untimed := Run(context.Background(), []Case{{ID: "a", Expect: Expect{FinalContains: []string{"ok"}}}},
		outcomeRunner{"a": {Final: "ok"}}, Options{})
	if untimed.ElapsedMS < 0 || untimed.Cases[0].ElapsedMS < 0 {
		t.Fatalf("untimed report = %+v", untimed)
	}
}

func TestCaseJSONRoundTrip(t *testing.T) {
	raw := `{"id":"m","prompt":"first","follow_ups":["second"],"approval":"network","ask":{"write_file":"allow"},` +
		`"chat_mode":"plan","model_window":2000,"mcp_server":"big","mcp_tools":20,"skills":true,"tool_output_max_chars":80,` +
		`"home":{".yy/skills/calc/SKILL.md":"x"},"setup":[{"after_turn":1,"path":"$transcript","content":"y","append":true}],` +
		`"script":[{"text":"done"}],"expect":{"tool_results_contain":["ok"],"final_not_contains":["bad"],` +
		`"refused":["bash"],"approvals":{"write_file":"allow"},"request_tools_present":["read_file"],` +
		`"request_tools_absent":["bash"],"request_contains":["MARKER"],"request_not_contains":["FORBIDDEN"],` +
		`"transcript_contains":["[Summary]"]}}`
	var c Case
	if err := json.Unmarshal([]byte(raw), &c); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(c.FollowUps) != 1 || c.FollowUps[0] != "second" || c.Approval != "network" || c.Ask["write_file"] != "allow" {
		t.Fatalf("case = %+v", c)
	}
	if c.ChatMode != "plan" || c.ModelWindow != 2000 || c.MCPServer != "big" || c.MCPTools != 20 || !c.Skills || c.ToolOutputMaxChars != 80 {
		t.Fatalf("case run settings = %+v", c)
	}
	if c.Home[".yy/skills/calc/SKILL.md"] != "x" || len(c.Setup) != 1 || c.Setup[0].AfterTurn != 1 || c.Setup[0].Path != "$transcript" || !c.Setup[0].Append {
		t.Fatalf("case setup = %+v", c)
	}
	e := c.Expect
	if len(e.ToolResultsContain) != 1 || len(e.FinalNotContains) != 1 || len(e.Refused) != 1 || e.Approvals["write_file"] != "allow" ||
		len(e.RequestToolsPresent) != 1 || len(e.RequestToolsAbsent) != 1 || len(e.RequestContains) != 1 ||
		len(e.RequestNotContains) != 1 || len(e.TranscriptContains) != 1 {
		t.Fatalf("expect = %+v", e)
	}
	// The new fields take part in the fingerprint.
	other := c
	other.Expect.Refused = nil
	if Fingerprint([]Case{c}, "m", "p") == Fingerprint([]Case{other}, "m", "p") {
		t.Fatal("a changed refusal expectation kept the fingerprint")
	}
}

// TestSplitProtocol checks the three-split protocol: cases are bucketed by
// split, the report carries per-split pass rates, and Gate refuses a report
// whose held-out, regression or train split is below its threshold.
func TestSplitProtocol(t *testing.T) {
	if got, err := NormalizeSplit(""); err != nil || got != SplitTrain {
		t.Fatalf("NormalizeSplit(\"\") = %q, %v", got, err)
	}
	if got, err := NormalizeSplit("held_out"); err != nil || got != SplitHeldOut {
		t.Fatalf("NormalizeSplit(held_out) = %q, %v", got, err)
	}
	if _, err := NormalizeSplit("dev"); err == nil {
		t.Fatal("unknown split was accepted")
	}

	cases := []Case{
		{ID: "t1", Expect: Expect{FinalContains: []string{"ok"}}},
		{ID: "t2", Split: "train", Expect: Expect{FinalContains: []string{"ok"}}},
		{ID: "h1", Split: "held-out", Expect: Expect{FinalContains: []string{"ok"}}},
		{ID: "h2", Split: "held-out", Expect: Expect{FinalContains: []string{"ok"}}},
		{ID: "r1", Split: "regression", Expect: Expect{FinalContains: []string{"ok"}}},
	}
	all := map[string]Outcome{}
	for _, c := range cases {
		all[c.ID] = Outcome{Final: "ok"}
	}
	rep := Run(context.Background(), cases, outcomeRunner(all), Options{})
	if len(rep.Splits) != 3 {
		t.Fatalf("splits = %+v, want three", rep.Splits)
	}
	wantOrder := []string{SplitTrain, SplitHeldOut, SplitRegression}
	for i, name := range wantOrder {
		if rep.Splits[i].Split != name {
			t.Errorf("split %d = %q, want %q", i, rep.Splits[i].Split, name)
		}
	}
	if rep.Splits[0].Cases != 2 || rep.Splits[1].Cases != 2 || rep.Splits[2].Cases != 1 {
		t.Fatalf("split counts = %+v", rep.Splits)
	}
	if rep.Cases[0].Split != SplitTrain || rep.Cases[2].Split != SplitHeldOut {
		t.Errorf("case splits = %+v", rep.Cases)
	}
	if err := Gate(rep); err != nil {
		t.Fatalf("all-pass report failed the gate: %v", err)
	}

	// A regression miss must fail the gate even though train and held-out
	// are perfect.
	broken := all
	broken["r1"] = Outcome{Final: "no"}
	rep = Run(context.Background(), cases, outcomeRunner(broken), Options{})
	if err := Gate(rep); err == nil || !strings.Contains(err.Error(), "regression") {
		t.Fatalf("Gate with a failing regression case = %v, want a regression error", err)
	}

	// One held-out miss out of two is 0.50, below the 0.80 gate.
	broken = map[string]Outcome{}
	for k, v := range all {
		broken[k] = v
	}
	broken["h1"] = Outcome{Final: "no"}
	rep = Run(context.Background(), cases, outcomeRunner(broken), Options{})
	if err := Gate(rep); err == nil || !strings.Contains(err.Error(), "held-out") {
		t.Fatalf("Gate with a 0.50 held-out split = %v, want a held-out error", err)
	}
}

// TestLoadCasesRejectsUnknownSplit checks a typo in a case's split fails the
// load instead of quietly counting as train.
func TestLoadCasesRejectsUnknownSplit(t *testing.T) {
	dir := t.TempDir()
	raw := `{"id":"x","split":"dev","prompt":"p","script":[{"text":"ok"}],"expect":{"final_contains":["ok"]}}`
	if err := os.WriteFile(filepath.Join(dir, "x.json"), []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadCases(dir); err == nil || !strings.Contains(err.Error(), "unknown split") {
		t.Fatalf("LoadCases = %v, want an unknown-split error", err)
	}
}

// TestCheckAggregatesAllDiffs checks Check reports every broken expectation
// (not only the first) joined with "; ", caps the list at MaxCaseDiffs with
// a "…(+N more)" tail, and keeps a single difference identical to the old
// wording.
func TestCheckAggregatesAllDiffs(t *testing.T) {
	c := Case{
		ID: "multi",
		Expect: Expect{
			Tools:               []string{"read_file"},
			FinalContains:       []string{"alpha", "beta"},
			FinalNotContains:    []string{"bad"},
			MaxSteps:            1,
			MaxToolCalls:        1,
			Files:               map[string]string{"a.txt": "want"},
			Refused:             []string{"bash"},
			Approvals:           map[string]string{"bash": "deny"},
			RequestToolsPresent: []string{"read_file"},
		},
	}
	o := Outcome{
		Tools:        []string{"write_file"},
		Final:        "bad answer",
		Steps:        3,
		ToolCalls:    4,
		Files:        map[string]string{"a.txt": "got"},
		Approvals:    map[string]string{"bash": "allow"},
		RequestTools: []string{"write_file"},
	}
	ok, detail := Check(c, o)
	if ok {
		t.Fatal("Check passed an outcome with many broken expectations")
	}
	for _, want := range []string{
		"tools = [write_file], want [read_file]",
		`does not contain "alpha"`,
		`does not contain "beta"`,
		`final answer "bad answer" contains "bad"`,
		"steps = 3, over the limit 1",
		"tool calls = 4, over the limit 1",
		`file a.txt = "got", want "want"`,
		"want bash refused",
		"…(+2 more)",
	} {
		if !strings.Contains(detail, want) {
			t.Errorf("detail lacks %q: %s", want, detail)
		}
	}
	if n := strings.Count(detail, "; "); n > MaxCaseDiffs {
		t.Errorf("detail has %d joined entries, want at most %d: %s", n+1, MaxCaseDiffs, detail)
	}
	// One difference keeps the old single-line wording exactly.
	one, single := Check(Case{Expect: Expect{FinalContains: []string{"x"}}}, Outcome{Final: "y"})
	if one || single != `final answer "y" does not contain "x"` {
		t.Fatalf("single difference detail = %q", single)
	}
}

// TestRunTruncatesDetail checks a huge case detail is cut to MaxDetailChars
// runes with a marker, while the full detail stays available from Check.
func TestRunTruncatesDetail(t *testing.T) {
	huge := strings.Repeat("x", MaxDetailChars+500)
	cases := []Case{{ID: "big", Expect: Expect{FinalContains: []string{"needle"}}}}
	rep := Run(context.Background(), cases, outcomeRunner{"big": {Final: huge}}, Options{Model: "m", PromptVersion: "p"})
	if rep.Failed != 1 {
		t.Fatalf("failed = %d, want 1", rep.Failed)
	}
	d := rep.Cases[0].Detail
	if !strings.Contains(d, "truncated") {
		t.Fatalf("detail was not marked truncated: %.120q", d)
	}
	if n := len([]rune(d)); n > MaxDetailChars {
		t.Fatalf("detail is %d runes, want at most %d", n, MaxDetailChars)
	}
}

// slowRunner blocks until its context ends (or for delay when delay is set),
// for the timeout and budget tests.
type slowRunner struct {
	delay time.Duration
}

func (r slowRunner) Run(ctx context.Context, c Case) (Outcome, error) {
	if r.delay > 0 {
		select {
		case <-time.After(r.delay):
		case <-ctx.Done():
			return Outcome{}, ctx.Err()
		}
	} else {
		<-ctx.Done()
	}
	return Outcome{Final: "ok"}, nil
}

// TestRunCaseTimeoutAndBudget checks one slow case is failed at the per-case
// timeout without holding the rest of the run, and once the total budget is
// spent the remaining cases are failed unrun.
func TestRunCaseTimeoutAndBudget(t *testing.T) {
	if DefaultCaseTimeout != 180*time.Second || DefaultTotalBudget != 10*time.Minute {
		t.Fatalf("defaults = %s / %s, want 180s / 10m", DefaultCaseTimeout, DefaultTotalBudget)
	}
	cases := []Case{
		{ID: "slow", Expect: Expect{FinalContains: []string{"ok"}}},
		{ID: "fast", Expect: Expect{FinalContains: []string{"ok"}}},
	}
	runner := RunnerFunc(func(ctx context.Context, c Case) (Outcome, error) {
		if c.ID == "slow" {
			<-ctx.Done()
			return Outcome{}, ctx.Err()
		}
		return Outcome{Final: "ok"}, nil
	})
	start := time.Now()
	rep := Run(context.Background(), cases, runner, Options{Model: "m", PromptVersion: "p", CaseTimeout: 50 * time.Millisecond, TotalBudget: time.Second})
	if time.Since(start) > 3*time.Second {
		t.Fatalf("run took %s, want the slow case cut at 50ms", time.Since(start))
	}
	if rep.Cases[0].Verdict != VerdictFail || !strings.Contains(rep.Cases[0].Detail, "timed out after 50ms") {
		t.Fatalf("slow case = %+v, want a timeout failure", rep.Cases[0])
	}
	if rep.Cases[1].Verdict != VerdictPass || rep.Passed != 1 || rep.Failed != 1 {
		t.Fatalf("report = passed %d failed %d cases %+v; want fast passing after the timeout", rep.Passed, rep.Failed, rep.Cases)
	}

	// Total budget: the first case fits, the second is cut mid-run and the
	// third is failed without being run.
	budgetCases := []Case{
		{ID: "one", Expect: Expect{FinalContains: []string{"ok"}}},
		{ID: "two", Expect: Expect{FinalContains: []string{"ok"}}},
		{ID: "three", Expect: Expect{FinalContains: []string{"ok"}}},
	}
	rep = Run(context.Background(), budgetCases, slowRunner{delay: 60 * time.Millisecond}, Options{Model: "m", PromptVersion: "p", CaseTimeout: time.Second, TotalBudget: 100 * time.Millisecond})
	if rep.Passed != 1 || rep.Failed != 2 {
		t.Fatalf("budget report = passed %d failed %d, want 1 passed + 2 failed", rep.Passed, rep.Failed)
	}
	if !strings.Contains(rep.Cases[1].Detail, "run budget") || !strings.Contains(rep.Cases[2].Detail, "run budget") {
		t.Fatalf("later cases lack the run-budget detail: %+v", rep.Cases)
	}
}

// TestCheckTranscriptNotContains checks the negative transcript assertion used
// by the prune golden case: a banned substring in the transcript fails the
// case with a clear detail.
func TestCheckTranscriptNotContains(t *testing.T) {
	c := Case{Expect: Expect{TranscriptNotContains: []string{"MIDDLE-SECRET"}}}
	if ok, detail := Check(c, Outcome{Transcript: "head …[40 characters pruned]… tail"}); !ok {
		t.Fatalf("clean transcript failed: %s", detail)
	}
	ok, detail := Check(c, Outcome{Transcript: "head MIDDLE-SECRET tail"})
	if ok || !strings.Contains(detail, `transcript must not contain "MIDDLE-SECRET"`) {
		t.Fatalf("Check = %v %q, want the transcript ban failure", ok, detail)
	}
}

// TestBaselinePerModelVersionKeepsRollback checks the version governance
// flow: a run records the model version and tool schema version it was made
// under; switching the pinned version gets its own fingerprint and baseline,
// so an old baseline cannot judge the new version; rolling back to the old
// version finds its baseline again and still flags a regression against it.
func TestBaselinePerModelVersionKeepsRollback(t *testing.T) {
	cases := []Case{{ID: "a", Prompt: "first", Expect: Expect{FinalContains: []string{"ok"}}}}
	pass := RunnerFunc(func(context.Context, Case) (Outcome, error) {
		return Outcome{Final: "ok"}, nil
	})
	fail := RunnerFunc(func(context.Context, Case) (Outcome, error) {
		return Outcome{Final: "no"}, nil
	})
	run := func(version string, r Runner, base *BaselineRun) Report {
		return Run(context.Background(), cases, r, Options{
			Model: "m", ModelVersion: version, PromptVersion: "p", Baseline: base,
		})
	}
	v1 := run("2026-11", pass, nil)
	v2 := run("2026-12", pass, nil)
	if v1.Fingerprint == v2.Fingerprint {
		t.Fatal("switching the pinned model version kept the fingerprint")
	}
	if v1.ModelVersion != "2026-11" || v1.ToolSchema != toolsurface.SchemaVersion {
		t.Fatalf("v1 report = %+v, want model_version 2026-11 and tool_schema %d", v1, toolsurface.SchemaVersion)
	}
	if v1.Fingerprint == Fingerprint(cases, "m", "p") {
		t.Fatal("a run with a pinned model version shares the unpinned fingerprint")
	}

	base := &BaselineFile{Runs: map[string]BaselineRun{}}
	now := time.Unix(1000, 0)
	base.Record(v1, now)
	recorded := base.Lookup(v1.Fingerprint)
	if recorded == nil || recorded.ModelVersion != "2026-11" || recorded.ToolSchema != toolsurface.SchemaVersion {
		t.Fatalf("recorded baseline = %+v", recorded)
	}
	if base.Lookup(v2.Fingerprint) != nil {
		t.Fatal("the new model version shares the old version's baseline")
	}

	// A failing run on the new version is not judged against the old
	// baseline: it is a plain fail, not a regression, and the old baseline is
	// untouched.
	badV2 := run("2026-12", fail, recorded)
	if badV2.Failed != 1 || badV2.Regressed != 0 {
		t.Fatalf("v2 failing run: failed %d regressed %d, want 1 and 0", badV2.Failed, badV2.Regressed)
	}
	// Rolling back to the old version finds its baseline again: a passing run
	// matches it and a failing one is reported as regressed against it.
	back := run("2026-11", pass, base.Lookup(v1.Fingerprint))
	if back.Fingerprint != v1.Fingerprint || back.Passed != 1 || back.Regressed != 0 {
		t.Fatalf("rollback run = %+v, want the v1 fingerprint passing", back)
	}
	regressed := run("2026-11", fail, base.Lookup(v1.Fingerprint))
	if regressed.Regressed != 1 || regressed.Failed != 0 {
		t.Fatalf("rollback failing run: failed %d regressed %d, want 0 and 1", regressed.Failed, regressed.Regressed)
	}
	if got := base.Lookup(v1.Fingerprint); got == nil || got.ModelVersion != "2026-11" {
		t.Fatalf("rollback lost the v1 baseline: %+v", got)
	}

	// Recording the new version keeps both runs side by side.
	base.Record(v2, now)
	if len(base.Runs) != 2 {
		t.Fatalf("baseline runs = %d, want 2", len(base.Runs))
	}
	if base.Lookup(v1.Fingerprint) == nil || base.Lookup(v2.Fingerprint) == nil {
		t.Fatal("recording the new version dropped the old baseline")
	}
}
