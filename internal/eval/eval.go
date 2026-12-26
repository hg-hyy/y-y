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
	"math"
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
	// ToolResultsContain are substrings the tool results (joined in call
	// order) must carry, so a case can pin what the model was actually told.
	ToolResultsContain []string `json:"tool_results_contain,omitempty"`
	// FinalContains are substrings the final answer must carry.
	FinalContains []string `json:"final_contains,omitempty"`
	// FinalNotContains are substrings the final answer must not carry.
	FinalNotContains []string `json:"final_not_contains,omitempty"`
	// MaxSteps is the most model calls the case may take; 0 means no limit.
	MaxSteps int `json:"max_steps,omitempty"`
	// MaxToolCalls is the most tool calls the case may make; 0 means no limit.
	MaxToolCalls int `json:"max_tool_calls,omitempty"`
	// Files maps workspace paths to the content they must hold afterwards.
	Files map[string]string `json:"files,omitempty"`
	// Refused names tool calls that must have been refused before running
	// (a red line, a sandbox rule or a denied approval).
	Refused []string `json:"refused,omitempty"`
	// Approvals maps a tool name to the answer its approval request must
	// have received: "allow" or "deny".
	Approvals map[string]string `json:"approvals,omitempty"`
	// RequestToolsPresent are tool names the first request must offer.
	RequestToolsPresent []string `json:"request_tools_present,omitempty"`
	// RequestToolsAbsent are tool names the first request must not offer.
	RequestToolsAbsent []string `json:"request_tools_absent,omitempty"`
	// RequestContains are substrings the model requests must carry.
	RequestContains []string `json:"request_contains,omitempty"`
	// RequestNotContains are substrings the model requests must not carry,
	// so a case can pin that a prompt or tool schema stays off the wire.
	RequestNotContains []string `json:"request_not_contains,omitempty"`
	// TranscriptContains are substrings the saved transcript must carry.
	TranscriptContains []string `json:"transcript_contains,omitempty"`
	// TranscriptNotContains are substrings the saved transcript must not
	// carry, for example the middle of a tool result the prune tier cut.
	TranscriptNotContains []string `json:"transcript_not_contains,omitempty"`
	// Outcome, when set, is how the last turn must have ended, as the
	// session journal records it: "done", "truncated", "empty",
	// "no_final_answer", "stopped", "cost_capped", "timed_out", "tool_budget", "announced".
	Outcome string `json:"outcome,omitempty"`
}

// SetupOp is a file write the runner applies after a turn, so a case can
// change the workspace or the chat's transcript between turns.
type SetupOp struct {
	// AfterTurn is the 1-based turn after which the write happens; 0 writes
	// before the first prompt.
	AfterTurn int `json:"after_turn,omitempty"`
	// Path is relative to the workspace, or "$transcript" for the chat's
	// transcript file.
	Path string `json:"path"`
	// Content is what the write puts in the file.
	Content string `json:"content"`
	// Append adds to the end of the file instead of replacing it. For
	// "$transcript" the content becomes an assistant message appended to
	// the transcript's items, so a case can script a model edit.
	Append bool `json:"append,omitempty"`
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
	// FollowUps are further user messages sent in the same chat after the
	// first turn, for multi-turn cases.
	FollowUps []string `json:"follow_ups,omitempty"`
	// Approval is the approval mode the case runs in: "auto" (default),
	// "network", "always" or "unsafe".
	Approval string `json:"approval,omitempty"`
	// Ask maps a tool name to the answer the person gives its approval
	// request ("allow" or "deny"); a call with no entry is denied.
	Ask map[string]string `json:"ask,omitempty"`
	// ChatMode turns on a read-only mode for the run: "plan" or "grill".
	ChatMode string `json:"chat_mode,omitempty"`
	// ToolGroups names the optional tool groups the case turns on (browser,
	// desktop, memory, remote, script, install, research, or "all"); the
	// rest keep the default surface.
	ToolGroups []string `json:"tool_groups,omitempty"`
	// ToolGroupsOff names the switchable tool groups the case turns off,
	// so a case can prove a default-on group (browser) can be disabled.
	ToolGroupsOff []string `json:"tool_groups_off,omitempty"`
	// ModelWindow, when set, overrides the model's context window in tokens
	// (written to models.json), so compaction can be triggered in a case.
	ModelWindow int `json:"model_window,omitempty"`
	// MCPServer, when set, starts a fake MCP HTTP server with that name and
	// mounts its tools through request_tools.
	MCPServer string `json:"mcp_server,omitempty"`
	// MCPTools is how many tools the fake MCP server offers (default 1).
	MCPTools int `json:"mcp_tools,omitempty"`
	// Skills turns on the skills provider, so the skill tools and the
	// skill list in the instructions are offered.
	Skills bool `json:"skills,omitempty"`
	// Sandbox overrides the file sandbox mode for the run ("off",
	// "workspace_write" or "danger_full_access"); empty keeps the default.
	// Verification cases that run a real build tool use "off", because the
	// build cache lives outside the workspace and the OS sandbox blocks it.
	Sandbox string `json:"sandbox,omitempty"`
	// ToolOutputMaxChars bounds the shell output the model sees (zero keeps
	// the default), so a case can trigger truncation with a short command.
	ToolOutputMaxChars int `json:"tool_output_max_chars,omitempty"`
	// Home maps profile-relative paths to files written under the isolated
	// home before the app starts (for example a skill under .yy/skills).
	Home map[string]string `json:"home,omitempty"`
	// Setup writes files between turns (for example editing the transcript).
	Setup []SetupOp `json:"setup,omitempty"`
	// Split names which part of the evaluation set the case belongs to:
	// "train" (default when empty), "held-out" or "regression". The
	// three-split protocol keeps tuned cases apart from the ones that
	// measure generalization and from the ones that must never break.
	Split string `json:"split,omitempty"`
}

// Outcome is what a runner observed from one case.
type Outcome struct {
	Tools     []string
	Final     string
	Steps     int
	ToolCalls int
	Files     map[string]string
	// ToolResults are the tool result texts in call order.
	ToolResults []string
	// Refusals names the tool calls that were refused before running.
	Refusals []string
	// Approvals maps a tool name to "allow" or "deny" for the approval
	// requests the run asked about.
	Approvals map[string]string
	// RequestTools are the tool names the first request offered.
	RequestTools []string
	// RequestText is every request body the model received, joined in order.
	RequestText string
	// Transcript is the saved transcript text after the run.
	Transcript string
	// Tokens is the total input and output tokens the run spent.
	Tokens int
	// CostUSD is the run's reported cost in US dollars.
	CostUSD float64
	// Outcome is how the last turn ended, as the session journal recorded
	// it in its turn_end event.
	Outcome string
	// Elapsed is how long the run took; zero lets Run time it.
	Elapsed time.Duration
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
	ID        string  `json:"id"`
	Split     string  `json:"split,omitempty"`
	Verdict   string  `json:"verdict"`
	Detail    string  `json:"detail,omitempty"`
	Tokens    int     `json:"tokens,omitempty"`
	CostUSD   float64 `json:"cost_usd,omitempty"`
	ElapsedMS int64   `json:"elapsed_ms,omitempty"`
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
	// Tokens and CostUSD are the run's totals across cases.
	Tokens  int     `json:"tokens,omitempty"`
	CostUSD float64 `json:"cost_usd,omitempty"`
	// ElapsedMS is the sum of the case times; P50MS and P95MS summarize
	// them, so a slow case shows up without a separate profiler.
	ElapsedMS int64 `json:"elapsed_ms,omitempty"`
	P50MS     int64 `json:"p50_ms,omitempty"`
	P95MS     int64 `json:"p95_ms,omitempty"`
	// Splits breaks the run down by evaluation split (train, held-out,
	// regression) so a tuned set cannot hide a held-out or regression miss.
	Splits []SplitSummary `json:"splits,omitempty"`
}

// PromptVersion hashes a prompt text into a short version id, so a change to
// the instructions changes the fingerprint.
func PromptVersion(prompt string) string {
	sum := sha256.Sum256([]byte(prompt))
	return hex.EncodeToString(sum[:6])
}

// Fingerprint hashes the case set (canonical JSON), the model name, the
// prompt version and the running implementation into a short id: runs with
// the same fingerprint are comparable, runs with another are not.
func Fingerprint(cases []Case, model, promptVersion string) string {
	return FingerprintFor(cases, model, promptVersion, "")
}

// FingerprintFor is Fingerprint with the judge model named too, so switching
// the judge to another model changes the fingerprint as well. The
// implementation identity (Go toolchain, module dependencies, tool table and
// platform) is always part of it, so an upgraded build cannot pass an old
// baseline.
func FingerprintFor(cases []Case, model, promptVersion, judgeModel string) string {
	return fingerprintWith(cases, model, promptVersion, judgeModel, implementationInfo())
}

// fingerprintWith is the pure fingerprint computation over explicit inputs,
// so tests can vary the implementation identity without changing the build.
func fingerprintWith(cases []Case, model, promptVersion, judgeModel string, impl implInfo) string {
	sorted := append([]Case(nil), cases...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].ID < sorted[j].ID })
	raw, _ := json.Marshal(struct {
		Cases         []Case   `json:"cases"`
		Model         string   `json:"model"`
		PromptVersion string   `json:"prompt_version"`
		JudgeModel    string   `json:"judge_model,omitempty"`
		Impl          implInfo `json:"impl"`
	}{sorted, model, promptVersion, judgeModel, impl})
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:8])
}

// Default limits of one Run: a case taking longer than DefaultCaseTimeout is
// failed without holding the rest of the run, and once DefaultTotalBudget is
// spent the remaining cases are failed unrun. The case limit leaves room for
// the verify cases, which run `go test` in a subprocess: on a loaded machine
// one of them can take well over a minute without being stuck.
const (
	DefaultCaseTimeout = 180 * time.Second
	DefaultTotalBudget = 10 * time.Minute
)

// Options are the run settings that are not part of a case.
type Options struct {
	Model         string
	PromptVersion string
	// JudgeModel names the judge model for the fingerprint. When empty and
	// Judge implements JudgeNamer, its model name is used instead.
	JudgeModel string
	Baseline   *BaselineRun
	Judge      Judge
	// CaseTimeout bounds one case; zero uses DefaultCaseTimeout.
	CaseTimeout time.Duration
	// TotalBudget bounds the whole run; zero uses DefaultTotalBudget.
	TotalBudget time.Duration
}

// JudgeNamer is optionally implemented by a Judge that can name the model it
// calls, so switching the judge model changes the run's fingerprint.
type JudgeNamer interface {
	ModelName() string
}

// ModelName returns the judge model OpenAIJudge calls, the default when none
// is set.
func (j *OpenAIJudge) ModelName() string {
	if m := strings.TrimSpace(j.Model); m != "" {
		return m
	}
	return DefaultJudgeModel
}

// Run executes every case through r and returns the report. A case that fails
// its expectations is "fail"; one that failed while the baseline for the same
// fingerprint had it passing is "regressed".
func Run(ctx context.Context, cases []Case, r Runner, opts Options) Report {
	judgeModel := opts.JudgeModel
	if judgeModel == "" {
		if namer, ok := opts.Judge.(JudgeNamer); ok {
			judgeModel = namer.ModelName()
		}
	}
	fp := FingerprintFor(cases, opts.Model, opts.PromptVersion, judgeModel)
	rep := Report{Fingerprint: fp, Model: opts.Model, PromptVersion: opts.PromptVersion}
	base := opts.Baseline
	if base != nil && base.Fingerprint != fp {
		base = nil
	}
	caseTimeout := opts.CaseTimeout
	if caseTimeout <= 0 {
		caseTimeout = DefaultCaseTimeout
	}
	totalBudget := opts.TotalBudget
	if totalBudget <= 0 {
		totalBudget = DefaultTotalBudget
	}
	runCtx, cancelRun := context.WithTimeout(ctx, totalBudget)
	defer cancelRun()
	var elapsed []int64
	splits := map[string]*SplitSummary{}
	for _, c := range cases {
		start := time.Now()
		var o Outcome
		var err error
		if runCtx.Err() != nil {
			err = fmt.Errorf("run budget of %s exceeded before this case ran", totalBudget)
		} else {
			caseCtx, cancelCase := context.WithTimeout(runCtx, caseTimeout)
			type runResult struct {
				o   Outcome
				err error
			}
			done := make(chan runResult, 1)
			go func() {
				ro, rerr := r.Run(caseCtx, c)
				done <- runResult{ro, rerr}
			}()
			select {
			case rr := <-done:
				o, err = rr.o, rr.err
			case <-caseCtx.Done():
			}
			if caseCtx.Err() != nil {
				if runCtx.Err() != nil {
					err = fmt.Errorf("run budget of %s exceeded", totalBudget)
				} else {
					err = fmt.Errorf("case timed out after %s", caseTimeout)
				}
			}
			cancelCase()
		}
		took := o.Elapsed
		if took <= 0 {
			took = time.Since(start)
		}
		ok := false
		detail := ""
		if err != nil {
			detail = "runner error: " + err.Error()
		} else {
			ok, detail = Check(c, o)
			if ok && c.Rubric != "" && opts.Judge != nil {
				if jok, jdetail := opts.Judge.Judge(runCtx, c, o); !jok {
					ok = false
					detail = "judge: " + jdetail
				}
			}
		}
		split, splitErr := NormalizeSplit(c.Split)
		if splitErr != nil {
			ok = false
			detail = splitErr.Error()
			split = c.Split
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
		ms := took.Milliseconds()
		rep.Cases = append(rep.Cases, CaseResult{ID: c.ID, Split: split, Verdict: verdict, Detail: truncateDetail(detail), Tokens: o.Tokens, CostUSD: o.CostUSD, ElapsedMS: ms})
		rep.Tokens += o.Tokens
		rep.CostUSD += o.CostUSD
		rep.ElapsedMS += ms
		elapsed = append(elapsed, ms)
		ss := splits[split]
		if ss == nil {
			ss = &SplitSummary{Split: split}
			splits[split] = ss
		}
		ss.Cases++
		ss.Tokens += o.Tokens
		ss.CostUSD += o.CostUSD
		switch verdict {
		case VerdictPass:
			ss.Passed++
		case VerdictRegressed:
			ss.Regressed++
		default:
			ss.Failed++
		}
	}
	if n := len(cases); n > 0 {
		rep.PassRate = float64(rep.Passed) / float64(n)
	}
	rep.Splits = sortedSplits(splits)
	rep.P50MS = percentile(elapsed, 0.50)
	rep.P95MS = percentile(elapsed, 0.95)
	return rep
}

// percentile returns the nearest-rank p-th percentile of values (0..1); an
// empty slice is zero.
func percentile(values []int64, p float64) int64 {
	if len(values) == 0 {
		return 0
	}
	sorted := append([]int64(nil), values...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i] < sorted[j] })
	rank := int(math.Ceil(p*float64(len(sorted)))) - 1
	if rank < 0 {
		rank = 0
	}
	if rank >= len(sorted) {
		rank = len(sorted) - 1
	}
	return sorted[rank]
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
