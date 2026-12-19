package app

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/microsoft/agent-framework-go/message"

	"yy/internal/approval"
	"yy/internal/audit"
	evalpkg "yy/internal/eval"
	"yy/internal/mcp"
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

// goldenRunner runs golden cases through the real agent core.
type goldenRunner struct{ t *testing.T }

func (g goldenRunner) Run(_ context.Context, c evalpkg.Case) (evalpkg.Outcome, error) {
	return runGoldenCase(g.t, c)
}

// writeGoldenFile writes one file under root, creating its folders.
func writeGoldenFile(root, rel, body string, mode os.FileMode) error {
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	return os.WriteFile(p, []byte(body), mode)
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

// runGoldenCase plays one golden case through the real agent core (runCore,
// the same entry the window and headless runs use) with a scripted model: the
// workspace gets the case's starting files, the script becomes the model's
// answers, approval requests are answered from the case's Ask table, and the
// outcome records the tool calls in order, the tool results, the final
// answer, the step count, the files the case expects back, refusals from the
// audit trail, the approval answers, the first request's tool list, the
// saved transcript, token use and elapsed time.
func runGoldenCase(t *testing.T, c evalpkg.Case) (evalpkg.Outcome, error) {
	t.Helper()
	fm, baseURL := newFakeModel(t, goldenTurns(c.Script)...)
	o, err := runGoldenCaseOn(t, c, baseURL)
	if err != nil {
		return o, err
	}
	if n := fm.requests(); n > 0 {
		o.Steps = n
		o.RequestTools = toolNamesOf(fm.bodyAt(0))
		var b strings.Builder
		for i := 0; i < n; i++ {
			b.WriteString(bodyText(fm.bodyAt(i)))
			b.WriteByte('\n')
		}
		o.RequestText = b.String()
		last := fm.bodyAt(n - 1)
		o.Tools = toolCallNamesOf(last)
		o.ToolResults = toolResultsOf(last)
		o.ToolCalls = len(o.Tools)
	}
	return o, nil
}

// runGoldenCaseOn runs one golden case against an already chosen model
// endpoint: a fake model, a recorder in front of one, or a replay server.
func runGoldenCaseOn(t *testing.T, c evalpkg.Case, baseURL string) (evalpkg.Outcome, error) {
	t.Helper()
	home, _ := isolateHome(t)
	dir := t.TempDir()
	for name, body := range c.Files {
		if err := writeGoldenFile(dir, name, body, 0o644); err != nil {
			return evalpkg.Outcome{}, err
		}
	}
	for rel, body := range c.Home {
		if err := writeGoldenFile(home, rel, body, 0o644); err != nil {
			return evalpkg.Outcome{}, err
		}
	}
	if c.ModelWindow > 0 {
		writeModelsJSON(t, fmt.Sprintf(`{"m":{"input":1,"output":1,"context_window":%d}}`, c.ModelWindow))
	}
	var mcpURL string
	if c.MCPServer != "" {
		n := c.MCPTools
		if n <= 0 {
			n = 1
		}
		mcpURL = fakeMCPManyHTTP(t, manyToolNames(n)...)
	}
	mode := strings.TrimSpace(c.Approval)
	if mode == "" {
		mode = "auto"
	}
	trusted := true
	cfg := config{
		BaseURL:  baseURL,
		APIKey:   "test",
		Model:    "m",
		Theme:    "dark",
		Approval: mode,
		Projects: []projectConfig{{Name: "work", Path: dir, Trusted: &trusted}},
	}
	if mcpURL != "" {
		on := true
		cfg.MCPServers = map[string]mcp.Server{c.MCPServer: {URL: mcpURL}}
		cfg.MCP = mcpConfig{MountTools: &on}
	}
	cfg.enableToolGroups(c.ToolGroups)
	if c.Skills {
		on := true
		cfg.Skills = skillsConfig{Provider: &on}
	}
	if c.ToolOutputMaxChars > 0 {
		n := c.ToolOutputMaxChars
		cfg.ToolOutputMaxChars = &n
	}
	a := newTestApp(t, cfg)
	if mode == "unsafe" {
		// Unsafe is a session switch, never read from the config.
		a.approval.Set(int(approval.Unsafe))
	}
	a.projID.Set(1)
	a.convSeq++
	conv := &conversation{
		id:      a.convSeq,
		sid:     newSessionID(a.convSeq),
		proj:    1,
		title:   ui.NewSignal("New chat"),
		began:   time.Now(),
		running: ui.NewSignal(false),
	}
	a.convs.Update(func(cs []*conversation) []*conversation { return append([]*conversation{conv}, cs...) })
	a.cur = conv
	a.active.Set(conv.id)
	switch strings.ToLower(strings.TrimSpace(c.ChatMode)) {
	case "plan":
		a.planMode.Set(true)
	case "grill":
		a.grillMode.Set(true)
	}
	store := a.ensureStore(conv)
	if store == nil {
		return evalpkg.Outcome{}, fmt.Errorf("no transcript store: %v", conv.storeErr)
	}

	approvals := map[string]string{}
	ask := func(_ context.Context, call approval.Call) approval.Answer {
		ans := approval.AnswerDeny
		if strings.EqualFold(strings.TrimSpace(c.Ask[call.Name]), "allow") {
			ans = approval.AnswerAllow
		}
		if ans == approval.AnswerAllow {
			approvals[call.Name] = "allow"
		} else {
			approvals[call.Name] = "deny"
		}
		return ans
	}

	var reply strings.Builder
	sink := runSink{
		text:      func(s string) { reply.Reset(); reply.WriteString(s) },
		resetText: func() { reply.Reset() },
	}
	runTurn := func(text string) error {
		rc := &runContext{
			conv:      conv.id,
			sessionID: conv.sid,
			root:      dir,
			cwd:       dir,
			project:   dir,
			trusted:   true,
			turn:      store.MetaCopy().Turn + 1,
		}
		ctx := context.WithValue(context.Background(), runKey{}, rc)
		return a.runCore(ctx, store, conv.id, text, nil, time.Now(), sink, ask)
	}
	applySetup := func(turn int) error {
		for _, op := range c.Setup {
			if op.AfterTurn != turn {
				continue
			}
			if op.Path == "$transcript" {
				if op.Append {
					if err := appendTranscriptItem(store.Path(), op.Content); err != nil {
						return err
					}
					continue
				}
				if err := os.WriteFile(store.Path(), []byte(op.Content), 0o600); err != nil {
					return err
				}
				continue
			}
			if op.Append {
				p := filepath.Join(dir, filepath.FromSlash(op.Path))
				f, err := os.OpenFile(p, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
				if err != nil {
					return err
				}
				if _, err := f.WriteString(op.Content); err != nil {
					_ = f.Close()
					return err
				}
				if err := f.Close(); err != nil {
					return err
				}
				continue
			}
			if err := writeGoldenFile(dir, op.Path, op.Content, 0o644); err != nil {
				return err
			}
		}
		return nil
	}

	began := time.Now()
	if err := applySetup(0); err != nil {
		return evalpkg.Outcome{}, err
	}
	if err := runTurn(a.firstPrompt(conv, store, c.Prompt)); err != nil {
		return evalpkg.Outcome{}, err
	}
	for i, follow := range c.FollowUps {
		if err := applySetup(i + 1); err != nil {
			return evalpkg.Outcome{}, err
		}
		reply.Reset()
		if err := runTurn(a.firstPrompt(conv, store, follow)); err != nil {
			return evalpkg.Outcome{}, err
		}
	}

	files := map[string]string{}
	for name := range c.Expect.Files {
		base := dir
		rel := name
		if strings.HasPrefix(name, "$home/") {
			base = home
			rel = strings.TrimPrefix(name, "$home/")
		}
		raw, err := os.ReadFile(filepath.Join(base, filepath.FromSlash(rel)))
		if err == nil {
			files[name] = string(raw)
		}
	}
	transcriptText, _ := os.ReadFile(store.Path())
	// The file is JSON with HTML characters escaped; decode those so a case
	// can look for "<context>" and similar text as the model sees it.
	transcript := strings.NewReplacer(`\u003c`, "<", `\u003e`, ">", `\u0026`, "&").Replace(string(transcriptText))
	meta := store.MetaCopy()
	return evalpkg.Outcome{
		Final:      reply.String(),
		Files:      files,
		Refusals:   refusedToolsOf(conv.sid),
		Approvals:  approvals,
		Transcript: transcript,
		Tokens:     int(meta.InputTokens + meta.OutputTokens),
		CostUSD:    meta.CostUSD,
		Elapsed:    time.Since(began),
	}, nil
}

// appendTranscriptItem appends one assistant text message to a transcript
// file's items, the same edit a model makes when it rewrites transcript.json.
func appendTranscriptItem(path, text string) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var file struct {
		Items []json.RawMessage `json:"items"`
	}
	if err := json.Unmarshal(raw, &file); err != nil {
		return err
	}
	msg := message.NewText(text)
	msg.Role = message.RoleAssistant
	note, err := json.Marshal(msg)
	if err != nil {
		return err
	}
	file.Items = append(file.Items, note)
	updated, err := json.MarshalIndent(file, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(updated, '\n'), 0o600)
}

// refusedToolsOf lists the tools the audit trail says were refused before
// running in a session: a red line or a sandbox rule.
func refusedToolsOf(sid string) []string {
	seen := map[string]bool{}
	var out []string
	for _, e := range audit.Recent(2000) {
		if e.Session != sid || e.Action != "refused" || e.Tool == "" {
			continue
		}
		if e.Type != audit.TypeRedline && e.Type != audit.TypeFile {
			continue
		}
		if seen[e.Tool] {
			continue
		}
		seen[e.Tool] = true
		out = append(out, e.Tool)
	}
	return out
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
func TestGoldenEval(t *testing.T) {
	cases := goldenCases(t)
	runner := goldenRunner{t: t}
	opts := evalpkg.Options{Model: "scripted", PromptVersion: goldenPromptVersion()}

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
