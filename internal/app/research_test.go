package app

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/microsoft/agent-framework-go/agent"
	"github.com/microsoft/agent-framework-go/tool/functool"

	"yy/internal/approval"
	"yy/internal/sandbox"
)

// TestResearchIsOffByDefault checks the read-only subagent stays off the
// default tool surface: the group is opt-in, so a default session offers no
// research tool.
func TestResearchIsOffByDefault(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	fm, baseURL := newFakeModel(t, modelTurn{text: "ok"})
	a, tt := projectAppWithEdit(t, dir, baseURL, boolPtr(true), nil)
	sendAndWait(t, tt, a, "hello")
	if names := toolNamesOf(fm.bodyAt(0)); hasString(names, "research") {
		t.Fatalf("the default surface mounts research: %v", names)
	}
}

// TestResearchTimeoutBoundsRun checks one subagent run is cut off at its
// timeout instead of holding the turn: the slow model call is cancelled and
// the main agent gets an Error result it can recover from.
func TestResearchTimeoutBoundsRun(t *testing.T) {
	isolateProfile(t)
	fm, baseURL := newFakeModel(t, modelTurn{text: "late report", delay: 5 * time.Second})
	a := newTestApp(t, config{BaseURL: baseURL, APIKey: "test", Model: "m", Theme: "dark", Approval: "auto"})
	old := researchTimeout
	researchTimeout = 200 * time.Millisecond
	t.Cleanup(func() { researchTimeout = old })
	ctx := sandbox.WithWorkspace(context.Background(), t.TempDir(), sandbox.WorkspaceWrite)
	start := time.Now()
	got := a.research(ctx, "slow question")
	if elapsed := time.Since(start); elapsed > 3*time.Second {
		t.Fatalf("research took %s, want the timeout to stop it near 200ms", elapsed)
	}
	if !strings.Contains(got, "Error: research subagent stopped") {
		t.Fatalf("research = %q, want a timeout stop", got)
	}
	if fm.requests() != 1 {
		t.Fatalf("subagent requests = %d, want 1", fm.requests())
	}
}

// TestResearchToolPoolIsReadOnly locks the subagent's tool set: the parent's
// pool cut down to the read-only definition, with nothing that writes, runs
// commands, changes settings, drives the desktop, reaches MCP or delegates
// again.
func TestResearchToolPoolIsReadOnly(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "http://127.0.0.1:1/v1", APIKey: "test", Model: "m", Theme: "dark", Approval: "auto",
		Tools: toolConfig{Memory: boolPtr(true)}})
	pool := a.researchToolPool()
	var names []string
	for _, tl := range pool {
		names = append(names, tl.Name())
		if !researchTools[tl.Name()] {
			t.Errorf("the subagent pool holds %q, which is not in the read-only set", tl.Name())
		}
	}
	want := []string{"read_file", "calculate", "rg", "fetch_url", "web_search",
		"memory_read", "memory_search", "memory_list", "now"}
	if strings.Join(names, ",") != strings.Join(want, ",") {
		t.Fatalf("subagent tools = %v, want %v", names, want)
	}
	for _, banned := range []string{"write_file", "edit_file", "bash", "research", "ask_user",
		"run_script", "ssh", "ssh_file", "skill_install", "mcp_add"} {
		if hasString(names, banned) {
			t.Errorf("subagent tools include %q: %v", banned, names)
		}
	}
}

// TestResearchGateRefusesCallsOutsideTheReadOnlySet checks the gate on the
// subagent's own calls: a whitelisted read inside the workspace runs, a tool
// outside the set is refused, the research tool itself is refused (depth 1),
// and a path rule that asks fails closed because the subagent has no dialog.
func TestResearchGateRefusesCallsOutsideTheReadOnlySet(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "http://127.0.0.1:1/v1", APIKey: "test", Model: "m", Theme: "dark", Approval: "auto"})
	gate := researchGate(a).(agent.Hooks).Function
	if gate == nil {
		t.Fatal("researchGate has no function hook")
	}
	ctx := sandbox.WithWorkspace(context.Background(), t.TempDir(), sandbox.WorkspaceWrite)
	call := func(name, args string) (string, bool) {
		ran := false
		tl := functool.MustNew(functool.Config{Name: name, Description: "test", ArgName: "x"},
			func(ctx context.Context, x string) (string, error) { return "ran", nil })
		res, err := gate(func(context.Context) (any, error) {
			ran = true
			return "ran", nil
		}, ctx, &agent.FunctionInvocationContext{Function: tl, CallID: "c1", Arguments: args})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		text, _ := res.(string)
		return text, ran
	}

	if text, ran := call("read_file", `{"path":"note.txt"}`); !ran || text != "ran" {
		t.Errorf("read_file in the workspace did not run: %q ran=%v", text, ran)
	}
	for _, tc := range []struct {
		name string
		args string
		want string
	}{
		{"bash", `{"command":"ls"}`, "may not call bash"},
		{"write_file", `{"path":"a.txt","content":"x"}`, "may not call write_file"},
		{"research", `{"question":"go deeper"}`, "may not call research"},
		{"ask_user", `{"question":"which one?"}`, "may not call ask_user"},
	} {
		text, ran := call(tc.name, tc.args)
		if ran || !strings.Contains(text, tc.want) {
			t.Errorf("%s: got %q ran=%v, want a refusal containing %q", tc.name, text, ran, tc.want)
		}
	}
	// A path rule that asks (the .env floor rule) fails closed: the subagent
	// cannot ask the person, so the read is refused.
	if text, ran := call("read_file", `{"path":".env"}`); ran || !strings.HasPrefix(text, "Error:") {
		t.Errorf("read_file .env: got %q ran=%v, want a fail-closed Error", text, ran)
	}
}

// TestResearchSubagentEndToEnd runs a whole delegation through the real
// agents: the main model calls research, the subagent reads a file in its own
// session and reports back, and the main chat only receives the report.
func TestResearchSubagentEndToEnd(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "note.txt"), []byte("SUBSECRET-1234\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	fm, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call-1", name: "research", args: `{"question":"where is the loader?"}`}},
		modelTurn{call: &modelCall{id: "sub-1", name: "read_file", args: `{"path":"note.txt"}`}},
		modelTurn{text: "Report: the loader is in note.txt."},
		modelTurn{text: "The loader is in note.txt."},
	)
	trusted := true
	a, tt := projectAppWithEdit(t, dir, baseURL, &trusted, withGroups("research"))
	sendAndWait(t, tt, a, "find the loader")

	if got := fm.requests(); got != 4 {
		t.Fatalf("model requests = %d, want 4 (main call, subagent tool call, subagent report, main answer)", got)
	}
	if names := toolNamesOf(fm.bodyAt(0)); !hasString(names, "research") {
		t.Errorf("the main request does not offer research: %v", names)
	}

	// The subagent's first request carries its own system prompt and only
	// the read-only tools.
	sub := fm.bodyAt(1)
	if sys := systemTextOf(sub); !strings.Contains(sys, "read-only research subagent") {
		t.Errorf("subagent system prompt = %q", sys)
	}
	subTools := toolNamesOf(sub)
	if !hasString(subTools, "read_file") {
		t.Errorf("subagent tools = %v, want read_file", subTools)
	}
	for _, name := range subTools {
		if !researchTools[name] {
			t.Errorf("subagent request offers %q, which is not read-only: %v", name, subTools)
		}
	}
	for _, banned := range []string{"write_file", "edit_file", "bash", "research", "ask_user", "run_script"} {
		if hasString(subTools, banned) {
			t.Errorf("subagent request offers %q: %v", banned, subTools)
		}
	}
	if q := strings.Join(userTextsOf(sub), "\n"); !strings.Contains(q, "where is the loader?") {
		t.Errorf("subagent question = %q", q)
	}

	// The subagent read the file in its own context.
	if results := strings.Join(toolResultsOf(fm.bodyAt(2)), "\n"); !strings.Contains(results, "SUBSECRET-1234") {
		t.Errorf("the subagent did not receive the file content: %q", results)
	}

	// The main agent gets the report, not the subagent's tool output.
	main := fm.bodyAt(3)
	if results := strings.Join(toolResultsOf(main), "\n"); !strings.Contains(results, "Report: the loader is in note.txt.") {
		t.Errorf("main tool results = %q, want the subagent report", results)
	}
	if raw, _ := json.Marshal(main); strings.Contains(string(raw), "SUBSECRET-1234") {
		t.Errorf("the main request carries the subagent's tool output:\n%s", raw)
	}

	// The main transcript only grew by the research call and its report.
	transcript, err := os.ReadFile(a.cur.store.Path())
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(transcript), "SUBSECRET-1234") {
		t.Errorf("the main transcript carries the subagent's tool output:\n%s", transcript)
	}
	if !strings.Contains(string(transcript), "Report: the loader is in note.txt.") {
		t.Errorf("the main transcript does not carry the report:\n%s", transcript)
	}
	if got := lastReplyText(a); got != "The loader is in note.txt." {
		t.Errorf("reply = %q", got)
	}
}

// TestResearchSubagentFailureIsReportedToMain: a subagent that fails hands
// the main agent a structured "Error: ..." result and the turn finishes.
func TestResearchSubagentFailureIsReportedToMain(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	fm, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call-1", name: "research", args: `{"question":"anything"}`}},
		modelTurn{status: 400, errBody: `{"error":{"message":"boom","type":"invalid_request_error"}}`},
		modelTurn{text: "The research failed, so I will say so."},
	)
	trusted := true
	a, tt := projectAppWithEdit(t, dir, baseURL, &trusted, withGroups("research"))
	sendAndWait(t, tt, a, "look into it")

	if got := fm.requests(); got != 3 {
		t.Fatalf("model requests = %d, want 3", got)
	}
	results := strings.Join(fm.lastToolResults(), "\n")
	if !strings.Contains(results, "Error: research subagent failed") {
		t.Errorf("main tool results = %q, want the subagent failure", results)
	}
	if got := lastReplyText(a); got != "The research failed, so I will say so." {
		t.Errorf("reply = %q", got)
	}
}

// TestResearchBlankQuestionNeedsNoSubagent: an empty question is refused
// without calling the model again.
func TestResearchBlankQuestionNeedsNoSubagent(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	fm, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call-1", name: "research", args: `{"question":"   "}`}},
		modelTurn{text: "I will ask something else."},
	)
	trusted := true
	a, tt := projectAppWithEdit(t, dir, baseURL, &trusted, withGroups("research"))
	sendAndWait(t, tt, a, "research nothing")

	if got := fm.requests(); got != 2 {
		t.Fatalf("model requests = %d, want 2 (no subagent run)", got)
	}
	results := strings.Join(fm.lastToolResults(), "\n")
	if !strings.Contains(results, "Error: pass the research question") {
		t.Errorf("main tool results = %q, want the blank-question error", results)
	}
}

// TestResearchSharesTheTurnBudget calls research directly with the turn's
// limits in the context: the subagent's model usage lands in the same meter
// the parent turn uses.
func TestResearchSharesTheTurnBudget(t *testing.T) {
	isolateProfile(t)
	fm, baseURL := newFakeModel(t,
		modelTurn{text: "Report: the answer is 42.", usage: &modelUsage{prompt: 120, completion: 15}},
	)
	a := newTestApp(t, config{BaseURL: baseURL, APIKey: "test", Model: "m", Theme: "dark", Approval: "auto"})
	lim := newTurnLimits(5)
	ctx := withTurnLimits(context.Background(), lim)
	ctx = sandbox.WithWorkspace(ctx, t.TempDir(), sandbox.WorkspaceWrite)

	got := a.research(ctx, "what is the answer?")
	if !strings.HasPrefix(got, "[research] status: ok · model: m · tool calls: 0 · evidence: 0 · usage: 120 in / 15 out tokens") {
		t.Fatalf("research = %q, want the readable envelope header", got)
	}
	if !strings.HasSuffix(got, "\n\nReport: the answer is 42.") {
		t.Fatalf("research = %q, want the report under the envelope", got)
	}
	if fm.requests() != 1 {
		t.Fatalf("subagent requests = %d, want 1", fm.requests())
	}
	if lim.inputTokens != 120 || lim.usageCalls != 1 {
		t.Errorf("turn meter = %d input tokens over %d calls, want 120 over 1", lim.inputTokens, lim.usageCalls)
	}
}

// TestResearchRecordIsSaved: each subagent run leaves one record under the
// chat's own folder (sessions/<id>/research/) so the person can see what the
// subagent was asked, how many steps it took and what it reported, while its
// tool output stays out of the main transcript and out of the record.
func TestResearchRecordIsSaved(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "note.txt"), []byte("SUBSECRET-1234\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	fm, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call-1", name: "research", args: `{"question":"where is the loader?"}`}},
		modelTurn{call: &modelCall{id: "sub-1", name: "read_file", args: `{"path":"note.txt"}`}},
		modelTurn{text: "Report: the loader is in note.txt."},
		modelTurn{text: "The loader is in note.txt."},
	)
	trusted := true
	a, tt := projectAppWithEdit(t, dir, baseURL, &trusted, withGroups("research"))
	sendAndWait(t, tt, a, "find the loader")
	if got := fm.requests(); got != 4 {
		t.Fatalf("model requests = %d, want 4", got)
	}
	rec := readResearchRecord(t, a)
	if rec.Status != "ok" || rec.Steps != 1 || rec.Question != "where is the loader?" {
		t.Errorf("record = %+v, want an ok record with 1 step and the question", rec)
	}
	if !strings.Contains(rec.Report, "Report: the loader is in note.txt.") {
		t.Errorf("record report = %q", rec.Report)
	}
	if rec.Model != "m" || rec.Chat != 1 || rec.At == "" || rec.ElapsedMS < 0 || rec.Chars == 0 {
		t.Errorf("record metadata = %+v", rec)
	}
	path := researchRecordPath(t, a)
	if raw, err := os.ReadFile(path); err != nil {
		t.Fatal(err)
	} else if strings.Contains(string(raw), "SUBSECRET-1234") {
		t.Errorf("research record carries the subagent's tool output://n%s", raw)
	}
}

// TestResearchFailureRecordIsSaved: a subagent that fails still leaves a
// record with its status and error, so a failed delegation can be diagnosed
// without the main transcript growing.
func TestResearchFailureRecordIsSaved(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	fm, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call-1", name: "research", args: `{"question":"anything"}`}},
		modelTurn{status: 400, errBody: `{"error":{"message":"boom","type":"invalid_request_error"}}`},
		modelTurn{text: "The research failed, so I will say so."},
	)
	trusted := true
	a, tt := projectAppWithEdit(t, dir, baseURL, &trusted, withGroups("research"))
	sendAndWait(t, tt, a, "look into it")
	if got := fm.requests(); got != 3 {
		t.Fatalf("model requests = %d, want 3", got)
	}
	rec := readResearchRecord(t, a)
	if rec.Status != "failed" || rec.Error == "" || rec.Report != "" {
		t.Errorf("record = %+v, want a failed record with an error and no report", rec)
	}
	if rec.Question != "anything" {
		t.Errorf("record question = %q", rec.Question)
	}
}

// researchRecordPath finds the single research record saved for the current
// chat.
func researchRecordPath(t *testing.T, a *app) string {
	t.Helper()
	matches, err := filepath.Glob(filepath.Join(a.sessionRoot(), "*", "research", "research-turn-*.json"))
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) != 1 {
		t.Fatalf("research records = %v, want exactly 1", matches)
	}
	return matches[0]
}

// readResearchRecord decodes the single research record saved for the chat.
func readResearchRecord(t *testing.T, a *app) researchRecord {
	t.Helper()
	path := researchRecordPath(t, a)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var rec researchRecord
	if err := json.Unmarshal(data, &rec); err != nil {
		t.Fatalf("research record is not JSON: %v\n%s", err, data)
	}
	return rec
}

// TestResearchAsksInAlwaysMode: in always mode the research call opens the
// dialog with its own label and detail, and a deny never runs the subagent.
func TestResearchAsksInAlwaysMode(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	fm, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call-1", name: "research", args: `{"question":"where is the loader?"}`}},
		modelTurn{text: "Stopped at the dialog."},
	)
	a, tt := appInProject(t, dir, baseURL, boolPtr(true), func(cfg *config) {
		cfg.Approval = "ask"
		cfg.enableToolGroups([]string{"research"})
	})
	tt.Type("find the loader")
	if err := tt.Click("Send"); err != nil {
		t.Fatal(err)
	}
	waitDialog(t, tt, a)
	if !tt.HasText("where is the loader?") {
		t.Fatalf("the dialog does not show the research question: %q", tt.Texts())
	}
	if !tt.HasText("Runs a read-only research subagent in its own context") {
		t.Fatalf("the dialog does not describe the call: %q", tt.Texts())
	}
	if err := tt.Click("Deny"); err != nil {
		t.Fatal(err)
	}
	waitTurnDone(t, tt, a, 2)
	if got := fm.requests(); got != 2 {
		t.Errorf("model requests = %d, want 2 (the subagent never ran)", got)
	}
	results := strings.Join(fm.lastToolResults(), "\n")
	if !strings.Contains(results, approval.ReasonDenied) {
		t.Errorf("main tool results = %q, want the denial reason", results)
	}
}

// TestTruncateReport cuts a long report at a rune boundary and marks the cut.
func TestTruncateReport(t *testing.T) {
	if got := truncateReport("short", 10); got != "short" {
		t.Errorf("short report changed: %q", got)
	}
	long := strings.Repeat("字", 12)
	got := truncateReport(long, 4)
	if !strings.HasPrefix(got, "字字字字") || !strings.HasSuffix(got, "(report truncated)") {
		t.Errorf("truncateReport = %q", got)
	}
	if n := utf8.RuneCountInString(got); n > 4+len("\n…(report truncated)") {
		t.Errorf("truncated report is %d runes, want at most the limit plus the marker", n)
	}
	if got := truncateReport(long, 0); got != long {
		t.Errorf("zero limit changed the report: %q", got)
	}
}
