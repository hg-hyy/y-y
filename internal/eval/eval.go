// Package eval is yy's smallest behavior regression loop: golden cases replay
// a scripted model through a runner, check the tool order, the final answer,
// the step count and the files, fingerprint the case set with the model and
// prompt version, and compare a run against a baseline with three verdicts:
// pass, fail and regressed.
package eval

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Turn is one scripted model answer in a golden case: text, or a tool call,
// with an optional finish_reason ("length" scripts a cut-off answer).
type Turn struct {
	Text   string `json:"text,omitempty"`
	Tool   string `json:"tool,omitempty"`
	Args   string `json:"args,omitempty"`
	Finish string `json:"finish,omitempty"`
}

// Expect is what a case requires of the run.
type Expect struct {
	// Tools are the tool calls in the order they must happen.
	Tools []string `json:"tools,omitempty"`
	// FinalContains are substrings the final answer must carry.
	FinalContains []string `json:"final_contains,omitempty"`
	// MaxSteps is the most model calls the case may take; 0 means no limit.
	MaxSteps int `json:"max_steps,omitempty"`
	// MaxToolCalls is the most tool calls the case may make; 0 means no limit.
	MaxToolCalls int `json:"max_tool_calls,omitempty"`
	// Files maps workspace paths to the content they must hold afterwards.
	Files map[string]string `json:"files,omitempty"`
}

// Case is one golden behavior case: the prompt, the files the workspace
// starts with, the scripted model answers and what the run must do.
type Case struct {
	ID     string            `json:"id"`
	Prompt string            `json:"prompt"`
	Files  map[string]string `json:"files,omitempty"`
	Script []Turn            `json:"script"`
	Expect Expect            `json:"expect"`
	// Rubric, when set, asks an optional Judge to score the final answer.
	Rubric string `json:"rubric,omitempty"`
}

// Outcome is what a runner observed from one case.
type Outcome struct {
	Tools     []string
	Final     string
	Steps     int
	ToolCalls int
	Files     map[string]string
}

// Runner runs one golden case through the harness.
type Runner interface {
	Run(ctx context.Context, c Case) (Outcome, error)
}

// RunnerFunc adapts a function to Runner.
type RunnerFunc func(ctx context.Context, c Case) (Outcome, error)

// Run calls f(ctx, c).
func (f RunnerFunc) Run(ctx context.Context, c Case) (Outcome, error) { return f(ctx, c) }

// Judge is the optional LLM judge for a case's final answer.
type Judge interface {
	Judge(ctx context.Context, c Case, o Outcome) (ok bool, detail string)
}

// JudgeFunc adapts a function to Judge.
type JudgeFunc func(ctx context.Context, c Case, o Outcome) (bool, string)

// Judge calls f(ctx, c, o).
func (f JudgeFunc) Judge(ctx context.Context, c Case, o Outcome) (bool, string) { return f(ctx, c, o) }

// Verdicts of one case.
const (
	VerdictPass      = "pass"
	VerdictFail      = "fail"
	VerdictRegressed = "regressed"
)

// CaseResult is one case's verdict.
type CaseResult struct {
	ID      string `json:"id"`
	Verdict string `json:"verdict"`
	Detail  string `json:"detail,omitempty"`
}

// Report is the result of one run of a case set.
type Report struct {
	Fingerprint   string       `json:"fingerprint"`
	Model         string       `json:"model"`
	PromptVersion string       `json:"prompt_version"`
	Cases         []CaseResult `json:"cases"`
	Passed        int          `json:"passed"`
	Failed        int          `json:"failed"`
	Regressed     int          `json:"regressed"`
	PassRate      float64      `json:"pass_rate"`
}

// Check compares an outcome with the case's expectations and returns whether
// it passed and, when not, why.
func Check(c Case, o Outcome) (bool, string) {
	want := c.Expect.Tools
	if len(want) != len(o.Tools) {
		return false, fmt.Sprintf("tools = %v, want %v", o.Tools, want)
	}
	for i := range want {
		if want[i] != o.Tools[i] {
			return false, fmt.Sprintf("tools = %v, want %v", o.Tools, want)
		}
	}
	for _, s := range c.Expect.FinalContains {
		if !strings.Contains(o.Final, s) {
			return false, fmt.Sprintf("final answer %q does not contain %q", o.Final, s)
		}
	}
	if c.Expect.MaxSteps > 0 && o.Steps > c.Expect.MaxSteps {
		return false, fmt.Sprintf("steps = %d, over the limit %d", o.Steps, c.Expect.MaxSteps)
	}
	if c.Expect.MaxToolCalls > 0 && o.ToolCalls > c.Expect.MaxToolCalls {
		return false, fmt.Sprintf("tool calls = %d, over the limit %d", o.ToolCalls, c.Expect.MaxToolCalls)
	}
	paths := make([]string, 0, len(c.Expect.Files))
	for p := range c.Expect.Files {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	for _, p := range paths {
		if got, wantText := o.Files[p], c.Expect.Files[p]; got != wantText {
			return false, fmt.Sprintf("file %s = %q, want %q", p, got, wantText)
		}
	}
	return true, ""
}

// PromptVersion hashes a prompt text into a short version id, so a change to
// the instructions changes the fingerprint.
func PromptVersion(prompt string) string {
	sum := sha256.Sum256([]byte(prompt))
	return hex.EncodeToString(sum[:6])
}

// Fingerprint hashes the case set (canonical JSON), the model name and the
// prompt version into a short id: runs with the same fingerprint are
// comparable, runs with another are not.
func Fingerprint(cases []Case, model, promptVersion string) string {
	sorted := append([]Case(nil), cases...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].ID < sorted[j].ID })
	raw, _ := json.Marshal(struct {
		Cases         []Case `json:"cases"`
		Model         string `json:"model"`
		PromptVersion string `json:"prompt_version"`
	}{sorted, model, promptVersion})
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:8])
}

// Options are the run settings that are not part of a case.
type Options struct {
	Model         string
	PromptVersion string
	Baseline      *BaselineRun
	Judge         Judge
}

// Run executes every case through r and returns the report. A case that fails
// its expectations is "fail"; one that failed while the baseline for the same
// fingerprint had it passing is "regressed".
func Run(ctx context.Context, cases []Case, r Runner, opts Options) Report {
	fp := Fingerprint(cases, opts.Model, opts.PromptVersion)
	rep := Report{Fingerprint: fp, Model: opts.Model, PromptVersion: opts.PromptVersion}
	base := opts.Baseline
	if base != nil && base.Fingerprint != fp {
		base = nil
	}
	for _, c := range cases {
		o, err := r.Run(ctx, c)
		ok := false
		detail := ""
		if err != nil {
			detail = "runner error: " + err.Error()
		} else {
			ok, detail = Check(c, o)
			if ok && c.Rubric != "" && opts.Judge != nil {
				if jok, jdetail := opts.Judge.Judge(ctx, c, o); !jok {
					ok = false
					detail = "judge: " + jdetail
				}
			}
		}
		verdict := VerdictPass
		if !ok {
			verdict = VerdictFail
			if base != nil && base.Cases[c.ID] == VerdictPass {
				verdict = VerdictRegressed
			}
		}
		switch verdict {
		case VerdictPass:
			rep.Passed++
		case VerdictRegressed:
			rep.Regressed++
		default:
			rep.Failed++
		}
		rep.Cases = append(rep.Cases, CaseResult{ID: c.ID, Verdict: verdict, Detail: detail})
	}
	if n := len(cases); n > 0 {
		rep.PassRate = float64(rep.Passed) / float64(n)
	}
	return rep
}

// Variance is the spread of the pass rates of repeated runs with the same
// fingerprint, as a fraction of their mean: 0 means identical, and the gate
// is under 0.10.
func Variance(reports []Report) float64 {
	if len(reports) < 2 {
		return 0
	}
	min, max, sum := reports[0].PassRate, reports[0].PassRate, 0.0
	for _, r := range reports {
		if r.PassRate < min {
			min = r.PassRate
		}
		if r.PassRate > max {
			max = r.PassRate
		}
		sum += r.PassRate
	}
	mean := sum / float64(len(reports))
	if mean == 0 {
		return 0
	}
	return (max - min) / mean
}

// BaselineRun is the recorded verdicts of one fingerprint.
type BaselineRun struct {
	Fingerprint   string            `json:"fingerprint"`
	Model         string            `json:"model"`
	PromptVersion string            `json:"prompt_version"`
	Cases         map[string]string `json:"cases"`
	UpdatedAt     time.Time         `json:"updated_at"`
}

// BaselineFile keeps one BaselineRun per fingerprint, so changing the model
// or the prompt does not erase what was known good for another fingerprint.
type BaselineFile struct {
	Runs map[string]BaselineRun `json:"runs"`
}

// LoadBaseline reads a baseline file; a missing file is an empty baseline.
func LoadBaseline(path string) (*BaselineFile, error) {
	b := &BaselineFile{Runs: map[string]BaselineRun{}}
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return b, nil
		}
		return nil, err
	}
	if err := json.Unmarshal(raw, b); err != nil {
		return nil, fmt.Errorf("baseline %s: %w", path, err)
	}
	if b.Runs == nil {
		b.Runs = map[string]BaselineRun{}
	}
	return b, nil
}

// Save writes the baseline file atomically.
func (b *BaselineFile) Save(path string) error {
	if b.Runs == nil {
		b.Runs = map[string]BaselineRun{}
	}
	raw, err := json.MarshalIndent(b, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(raw, '\n'), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// Lookup returns the baseline of a fingerprint, or nil.
func (b *BaselineFile) Lookup(fingerprint string) *BaselineRun {
	if b == nil {
		return nil
	}
	run, ok := b.Runs[fingerprint]
	if !ok {
		return nil
	}
	cp := run
	cp.Cases = make(map[string]string, len(run.Cases))
	for k, v := range run.Cases {
		cp.Cases[k] = v
	}
	return &cp
}

// Record folds a report into the baseline. A regressed case keeps the
// baseline's "pass" (a regression never overwrites what was known good), and
// other fingerprints' baselines are left untouched.
func (b *BaselineFile) Record(rep Report, now time.Time) {
	if b.Runs == nil {
		b.Runs = map[string]BaselineRun{}
	}
	run := b.Runs[rep.Fingerprint]
	if run.Cases == nil {
		run.Cases = map[string]string{}
	}
	run.Fingerprint = rep.Fingerprint
	run.Model = rep.Model
	run.PromptVersion = rep.PromptVersion
	for _, c := range rep.Cases {
		if c.Verdict == VerdictRegressed {
			// Keep the earlier pass: the regression is the signal, not the
			// new baseline.
			continue
		}
		run.Cases[c.ID] = c.Verdict
	}
	run.UpdatedAt = now
	b.Runs[rep.Fingerprint] = run
}

// LoadCases reads every *.json case in dir, sorted by id.
func LoadCases(dir string) ([]Case, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var cases []Case
	seen := map[string]bool{}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			return nil, err
		}
		var c Case
		if err := json.Unmarshal(raw, &c); err != nil {
			return nil, fmt.Errorf("%s: %w", e.Name(), err)
		}
		if strings.TrimSpace(c.ID) == "" {
			return nil, fmt.Errorf("%s: case has no id", e.Name())
		}
		if seen[c.ID] {
			return nil, fmt.Errorf("%s: duplicate case id %q", e.Name(), c.ID)
		}
		seen[c.ID] = true
		cases = append(cases, c)
	}
	sort.Slice(cases, func(i, j int) bool { return cases[i].ID < cases[j].ID })
	return cases, nil
}
