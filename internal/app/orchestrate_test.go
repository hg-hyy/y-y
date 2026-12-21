package app

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"yy/internal/orchestrator"
	"yy/internal/transcript"
)

// readOrchestration loads the newest orchestration record under a chat's
// folder and the spans appended to spans.jsonl.
func readOrchestration(t *testing.T, sessionDir string) (orchestrationRecord, []orchestrator.Span) {
	t.Helper()
	dir := filepath.Join(sessionDir, "orchestration")
	ents, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("orchestration folder: %v", err)
	}
	var rec orchestrationRecord
	found := false
	for _, e := range ents {
		if !strings.HasPrefix(e.Name(), "tasks-turn-") || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(data, &rec); err != nil {
			t.Fatalf("orchestration record %s: %v", e.Name(), err)
		}
		found = true
	}
	if !found {
		t.Fatalf("no tasks-turn-*.json under %s (entries %v)", dir, ents)
	}
	data, err := os.ReadFile(filepath.Join(dir, "spans.jsonl"))
	if err != nil {
		t.Fatalf("spans.jsonl: %v", err)
	}
	var spans []orchestrator.Span
	for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		var sp orchestrator.Span
		if err := json.Unmarshal([]byte(line), &sp); err != nil {
			t.Fatalf("span line %q: %v", line, err)
		}
		spans = append(spans, sp)
	}
	return rec, spans
}

// spanBy finds the first span matching kind and task id.
func spanBy(spans []orchestrator.Span, kind, taskID string) (orchestrator.Span, bool) {
	for _, sp := range spans {
		if sp.Kind == kind && sp.TaskID == taskID {
			return sp, true
		}
	}
	return orchestrator.Span{}, false
}

// TestResearchOrchestrationRecordAndTrace runs a whole research delegation
// through the real agent and checks the orchestration layer's artifacts: the
// one-task plan persisted on the chat's board (task contract, state,
// output, usage, events), the span tree (plan -> task -> subagent) and the
// research record's task/role/trace ids.
func TestResearchOrchestrationRecordAndTrace(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "note.txt"), []byte("SUBSECRET-1234\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	fm, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call-1", name: "research", args: `{"question":"where is the loader?"}`}},
		modelTurn{call: &modelCall{id: "sub-1", name: "read_file", args: `{"path":"note.txt"}`}},
		modelTurn{text: "Report: the loader is in note.txt.", usage: &modelUsage{prompt: 100, completion: 20}},
		modelTurn{text: "The loader is in note.txt."},
	)
	trusted := true
	a, tt := projectAppWithEdit(t, dir, baseURL, &trusted, withGroups("research"))
	sendAndWait(t, tt, a, "find the loader")
	if got := fm.requests(); got != 4 {
		t.Fatalf("model requests = %d, want 4", got)
	}

	rec, spans := readOrchestration(t, a.cur.store.Dir())
	if rec.Plan.Name != orchestrator.FlowSingle || len(rec.Plan.Tasks) != 1 {
		t.Fatalf("plan = %+v, want one single_research task", rec.Plan)
	}
	contract := rec.Plan.Tasks[0]
	if contract.ID != "research" || contract.Role != orchestrator.RoleResearcher || contract.Objective != "where is the loader?" ||
		contract.OutputSchema != "research/report" || contract.Parent == "" || len(contract.InputRefs) != 1 {
		t.Errorf("task contract = %+v", contract)
	}
	if len(contract.AllowedTools) == 0 || strings.Contains(strings.Join(contract.AllowedTools, ","), "bash") {
		t.Errorf("contract tools = %v, want the read-only researcher set", contract.AllowedTools)
	}
	if contract.Budget.TimeoutMS <= 0 || contract.Budget.MaxChars != researchMaxChars || contract.Deadline.IsZero() {
		t.Errorf("contract budget = %+v deadline=%v, want timeout, max chars and a deadline", contract.Budget, contract.Deadline)
	}
	if rec.Status != "ok" || len(rec.Tasks) != 1 {
		t.Fatalf("record status = %s tasks = %+v", rec.Status, rec.Tasks)
	}
	entry := rec.Tasks[0]
	if entry.TaskID != "research" || entry.State != orchestrator.StateCompleted || !entry.OutputValid ||
		!strings.Contains(entry.Output, "Report: the loader is in note.txt.") || entry.ToolCalls != 1 ||
		entry.Usage.InputTokens != 100 || entry.Usage.OutputTokens != 20 || entry.StartedAt == "" || entry.EndedAt == "" {
		t.Errorf("board entry = %+v, want completed with output, meter and times", entry)
	}
	if rec.TraceID == "" || len(rec.Events) == 0 {
		t.Errorf("trace id = %q events = %d", rec.TraceID, len(rec.Events))
	}
	// The branch's result is also a message row on the shared board.
	if len(rec.Messages) != 1 {
		t.Fatalf("board messages = %+v, want one result message", rec.Messages)
	}
	if msg := rec.Messages[0]; msg.From != "research" || msg.To != "*" || msg.Type != orchestrator.MsgResult ||
		msg.CorrelationID != rec.TraceID || msg.SchemaVersion != orchestrator.CurrentSchemaVersion || msg.PayloadRef == "" || msg.Seq != 1 {
		t.Errorf("result message = %+v, want a deduped result row correlated with the trace", msg)
	}

	root, ok := spanBy(spans, "plan", "")
	if !ok || root.Name != "plan:"+orchestrator.FlowSingle || root.Status != "ok" || root.TraceID != rec.TraceID {
		t.Fatalf("root span = %+v ok=%v, want the plan span of trace %s", root, ok, rec.TraceID)
	}
	taskSpan, ok := spanBy(spans, "task", "research")
	if !ok || taskSpan.ParentID != root.SpanID || taskSpan.Status != "completed" || taskSpan.Role != orchestrator.RoleResearcher {
		t.Errorf("task span = %+v ok=%v, want a completed child of the plan span", taskSpan, ok)
	}
	var subSpan orchestrator.Span
	for _, sp := range spans {
		if sp.Kind == "subagent" {
			subSpan = sp
		}
	}
	if subSpan.SpanID == "" || subSpan.ParentID != taskSpan.SpanID || subSpan.Status != "ok" || subSpan.Role != orchestrator.RoleResearcher || subSpan.Attrs["tool_calls"] != "1" {
		t.Errorf("subagent span = %+v, want an ok child of the task span", subSpan)
	}
	for _, sp := range spans {
		if sp.TraceID != rec.TraceID {
			t.Errorf("span %s has trace %s, want %s", sp.Name, sp.TraceID, rec.TraceID)
		}
	}

	// The research record carries the contract, role and trace ids, and so
	// does its stored envelope.
	rr := readResearchRecord(t, a)
	if rr.TaskID != "research" || rr.Role != orchestrator.RoleResearcher || rr.TraceID != rec.TraceID {
		t.Errorf("research record ids = task %q role %q trace %q, want research/researcher/%s", rr.TaskID, rr.Role, rr.TraceID, rec.TraceID)
	}
	if rr.Envelope == nil || rr.Envelope.TaskID != "research" || rr.Envelope.Role != orchestrator.RoleResearcher || rr.Envelope.TraceID != rec.TraceID {
		t.Errorf("record envelope ids = %+v", rr.Envelope)
	}
}

// TestFanoutOrchestrationPlanAndSpans runs a two-question fan-out through
// the real agent: the plan is a parallel DAG of two task contracts, each
// branch has its own task span with a subagent span under it, and both
// research records point at their task and the shared trace.
func TestFanoutOrchestrationPlanAndSpans(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	fm, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call-1", name: "fanout", args: `{"questions":["where is alpha?","where is beta?"],"max_chars_per":300}`}},
		modelTurn{text: "Report alpha", usage: &modelUsage{prompt: 100, completion: 20}},
		modelTurn{text: "Report beta", usage: &modelUsage{prompt: 110, completion: 25}},
		modelTurn{text: "Combined answer"},
	)
	trusted := true
	a, tt := projectAppWithEdit(t, dir, baseURL, &trusted, withGroups("research"))
	sendAndWait(t, tt, a, "fan out")
	if got := fm.requests(); got != 4 {
		t.Fatalf("model requests = %d, want 4", got)
	}

	rec, spans := readOrchestration(t, a.cur.store.Dir())
	if rec.Plan.Name != orchestrator.FlowFanout || len(rec.Plan.Tasks) != 2 {
		t.Fatalf("plan = %+v, want parallel_research with two tasks", rec.Plan)
	}
	byID := map[string]orchestrator.TaskEntry{}
	for _, e := range rec.Tasks {
		byID[e.TaskID] = e
	}
	for i, q := range []string{"where is alpha?", "where is beta?"} {
		id := "q" + string(rune('1'+i))
		contract := rec.Plan.Tasks[i]
		if contract.ID != id || contract.Objective != q || contract.Role != orchestrator.RoleResearcher || contract.Budget.ToolCalls != fanoutBranchCalls || contract.Budget.TimeoutMS != fanoutItemTimeout.Milliseconds() {
			t.Errorf("contract %d = %+v", i, contract)
		}
		e, ok := byID[id]
		if !ok || e.State != orchestrator.StateCompleted || !e.OutputValid || !strings.Contains(e.Output, "Report ") {
			t.Errorf("entry %s = %+v ok=%v, want completed", id, e, ok)
		}
	}
	if rec.Status != "ok" || rec.Usage.ModelCalls != 2 || rec.Usage.InputTokens != 210 || rec.Usage.OutputTokens != 45 {
		t.Errorf("record status/usage = %s %+v, want ok with both branches summed", rec.Status, rec.Usage)
	}
	// Each branch posts its result row to the shared board with the shared
	// trace as the correlation id.
	if len(rec.Messages) != 2 {
		t.Fatalf("board messages = %+v, want two result messages", rec.Messages)
	}
	froms := map[string]bool{}
	for _, msg := range rec.Messages {
		froms[msg.From] = true
		if msg.Type != orchestrator.MsgResult || msg.CorrelationID != rec.TraceID || msg.PayloadRef == "" {
			t.Errorf("message = %+v, want a result row correlated with the trace", msg)
		}
	}
	if !froms["q1"] || !froms["q2"] {
		t.Errorf("message senders = %v, want q1 and q2", froms)
	}
	root, ok := spanBy(spans, "plan", "")
	if !ok || root.Name != "plan:"+orchestrator.FlowFanout {
		t.Fatalf("root span = %+v ok=%v", root, ok)
	}
	for _, id := range []string{"q1", "q2"} {
		ts, ok := spanBy(spans, "task", id)
		if !ok || ts.ParentID != root.SpanID || ts.Status != "completed" {
			t.Errorf("task span %s = %+v ok=%v, want a completed child of the plan span", id, ts, ok)
		}
		var sub orchestrator.Span
		for _, sp := range spans {
			if sp.Kind == "subagent" && sp.TaskID == id {
				sub = sp
			}
		}
		if sub.SpanID == "" || sub.ParentID != ts.SpanID || sub.Status != "ok" || sub.Attrs["model"] != "m" {
			t.Errorf("subagent span %s = %+v, want an ok child of its task span", id, sub)
		}
	}
	if len(spans) != 5 {
		t.Errorf("spans = %d, want plan + 2 task + 2 subagent", len(spans))
	}

	// Both research records point at their branch task and the same trace.
	entries, err := os.ReadDir(filepath.Join(a.cur.store.Dir(), "research"))
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, e := range entries {
		data, err := os.ReadFile(filepath.Join(a.cur.store.Dir(), "research", e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		var rr researchRecord
		if err := json.Unmarshal(data, &rr); err != nil {
			t.Fatal(err)
		}
		if rr.TaskID != "q1" && rr.TaskID != "q2" {
			t.Errorf("record %s task id = %q, want q1 or q2", e.Name(), rr.TaskID)
			continue
		}
		seen[rr.TaskID] = true
		if rr.Role != orchestrator.RoleResearcher || rr.TraceID != rec.TraceID {
			t.Errorf("record %s role/trace = %q/%q, want researcher/%s", e.Name(), rr.Role, rr.TraceID, rec.TraceID)
		}
		if rr.Envelope == nil || rr.Envelope.TaskID != rr.TaskID || rr.Envelope.TraceID != rec.TraceID {
			t.Errorf("record %s envelope = %+v", e.Name(), rr.Envelope)
		}
	}
	if !seen["q1"] || !seen["q2"] {
		t.Errorf("research records by task = %v, want q1 and q2", seen)
	}
}

// TestRoleModelAndNarrowedTools checks per-role configuration: the
// researcher role runs on its own model while the main agent keeps the
// configured one, and its tool override only narrows the read-only set (a
// writing tool named in the override is ignored).
func TestRoleModelAndNarrowedTools(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "note.txt"), []byte("SUBSECRET-1234\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	fm, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call-1", name: "research", args: `{"question":"read the note"}`}},
		modelTurn{call: &modelCall{id: "sub-1", name: "read_file", args: `{"path":"note.txt"}`}},
		modelTurn{text: "Report: the note says SUBSECRET-1234."},
		modelTurn{text: "The note is read."},
	)
	trusted := true
	edit := func(c *config) {
		c.enableToolGroups([]string{"research"})
		c.Roles = map[string]roleConfig{
			orchestrator.RoleResearcher: {Model: "cheap-model", Tools: []string{"read_file", "bash", "write_file"}},
		}
	}
	a, tt := projectAppWithEdit(t, dir, baseURL, &trusted, edit)
	sendAndWait(t, tt, a, "read the note")
	if got := fm.requests(); got != 4 {
		t.Fatalf("model requests = %d, want 4", got)
	}
	if got := fm.bodyAt(0)["model"]; got != "m" {
		t.Errorf("main request model = %v, want m", got)
	}
	sub := fm.bodyAt(1)
	if got := sub["model"]; got != "cheap-model" {
		t.Errorf("subagent request model = %v, want the researcher role's cheap-model", got)
	}
	tools := toolNamesOf(sub)
	if len(tools) != 1 || tools[0] != "read_file" {
		t.Errorf("subagent tools = %v, want only read_file (override narrows; bash and write_file are not read-only)", tools)
	}
	rec := readResearchRecord(t, a)
	if rec.Model != "cheap-model" || rec.Role != orchestrator.RoleResearcher || rec.TaskID != "research" {
		t.Errorf("record = %+v, want model cheap-model, role researcher, task research", rec)
	}

	// The same resolution is what the gate and the pool use.
	role := roleFor(config{Roles: map[string]roleConfig{orchestrator.RoleResearcher: {Tools: []string{"bash", "write_file"}}}}, orchestrator.RoleResearcher)
	if len(role.Tools) != 0 {
		t.Errorf("override with only writing tools left %v, want no tools (never widened)", role.Tools)
	}
}

// TestRunPlanPersistsSagaCompensation drives the app's plan runner directly
// with an aborting saga: the completed branch is compensated in reverse
// order, the failed task is recorded, and the persisted record and spans
// carry the compensation.
func TestRunPlanPersistsSagaCompensation(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "http://127.0.0.1:1/v1", APIKey: "test", Model: "m", Theme: "dark", Approval: "auto"})
	plan := orchestrator.Plan{Name: orchestrator.FlowGatherVerify, Tasks: []orchestrator.Task{
		{ID: "q1", Role: orchestrator.RoleResearcher, Objective: "one", OutputSchema: "research/report"},
		{ID: "q2", Role: orchestrator.RoleResearcher, Objective: "two", OutputSchema: "research/report"},
		{ID: "verify", Role: orchestrator.RoleVerifier, Objective: "check", OutputSchema: "research/report", DependsOn: []string{"q1", "q2"}},
	}}
	var mu sync.Mutex
	var compensated []string
	exec := func(ctx context.Context, task orchestrator.Task) orchestrator.Result {
		if task.ID == "verify" {
			return orchestrator.Result{Status: "failed", Error: "verifier failed"}
		}
		id := task.ID
		return orchestrator.Result{Status: "ok", Output: "report " + id, Usage: orchestrator.Usage{ModelCalls: 1, InputTokens: 10}, Compensate: func(context.Context) error {
			mu.Lock()
			compensated = append(compensated, id)
			mu.Unlock()
			return nil
		}}
	}
	sid := "saga-test"
	dir, err := transcript.SessionDir(sid)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	rc := &runContext{conv: 1, sessionID: sid, turn: 2, root: t.TempDir()}
	ctx := context.WithValue(context.Background(), runKey{}, rc)
	sum, tr := a.runPlan(ctx, plan, exec, 2, orchestrator.PolicyAbort)
	if sum.Status != "failed" {
		t.Fatalf("summary status = %s, want failed", sum.Status)
	}
	if len(compensated) != 2 || len(sum.Compensated) != 2 {
		t.Fatalf("compensated exec=%v summary=%v, want both completed branches unwound", compensated, sum.Compensated)
	}
	if tr == nil || tr.ID() == "" {
		t.Fatal("runPlan returned no trace")
	}
	rec, spans := readOrchestration(t, dir)
	if rec.Status != "failed" || rec.TraceID != tr.ID() {
		t.Errorf("record status/trace = %s/%s, want failed/%s", rec.Status, rec.TraceID, tr.ID())
	}
	if len(rec.Compensated) != 2 {
		t.Errorf("record compensated = %v, want the two branches", rec.Compensated)
	}
	byID := map[string]orchestrator.TaskEntry{}
	for _, e := range rec.Tasks {
		byID[e.TaskID] = e
	}
	for _, id := range []string{"q1", "q2"} {
		if e := byID[id]; e.State != orchestrator.StateCompensated || e.Compensation != "done" || e.Usage.InputTokens != 10 {
			t.Errorf("task %s = %+v, want compensated (done) with its usage kept", id, e)
		}
	}
	if e := byID["verify"]; e.State != orchestrator.StateFailed || e.Error != "verifier failed" {
		t.Errorf("verify = %+v, want failed with the error", e)
	}
	compSpans := 0
	for _, sp := range spans {
		if sp.Kind == "compensation" {
			compSpans++
		}
	}
	if compSpans != 2 {
		t.Errorf("compensation spans = %d, want 2", compSpans)
	}
	// The events log the whole unwind: completed -> compensating -> compensated.
	path := map[string]string{}
	for _, ev := range rec.Events {
		if ev.TaskID == "q1" {
			path["q1"] += string(ev.To) + " "
		}
	}
	if !strings.Contains(path["q1"], "completed") || !strings.Contains(path["q1"], "compensating") || !strings.Contains(path["q1"], "compensated") {
		t.Errorf("q1 events = %q, want completed -> compensating -> compensated", path["q1"])
	}
}
