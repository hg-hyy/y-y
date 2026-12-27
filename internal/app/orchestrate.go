// The app's side of the orchestration layer: it turns a delegation into a
// validated plan of task contracts, runs the plan through the orchestrator
// scheduler (state machine, shared board, deadlines, retries, saga
// compensation, span trace), persists the board and spans under the chat's
// folder, and resolves per-role permissions and model from the config.

package app

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"yy/internal/applog"
	"yy/internal/orchestrator"
	"yy/internal/transcript"
)

// roleConfig is the per-role override a person may write in config.json:
// the model the role runs on and a narrower tool list. A tool outside the
// role's built-in read-only set is ignored, so an override can never widen a
// role's permissions.
type roleConfig struct {
	Model string   `json:"model,omitempty"`
	Tools []string `json:"tools,omitempty"`
}

// roleFor resolves a built-in role and applies the config's override for it.
func roleFor(cfg config, name string) orchestrator.Role {
	role, ok := orchestrator.RoleFor(name)
	if !ok {
		role = orchestrator.Role{Name: name, ReadOnly: true}
	}
	if ov, ok := cfg.Roles[name]; ok {
		role = role.WithOverride(ov.Model, ov.Tools)
	}
	return role
}

// verifierInstructions is the verifier role's system prompt.
const verifierInstructions = `You are a read-only verifier subagent working for yy. You receive the reports of other subagents; check their claims against the files, memory and web pages you can read, resolve conflicts and name what is still unverified.

Rules:
- Only read. You cannot write files, run commands, change settings or ask the user; do not try.
- Open the files or pages behind a claim instead of trusting the report.
- Reply with a short verification report: what holds, what conflicts, what is unverified.`

// synthesizerInstructions is the synthesizer role's system prompt: it has no
// tools and only aggregates the reports it is given.
const synthesizerInstructions = `You are a read-only synthesizer subagent working for yy. You receive reports and aggregate them into one answer; you have no tools and must not try to call one.`

// roleInstructions returns the system prompt of a role.
func roleInstructions(role orchestrator.Role) string {
	switch role.Name {
	case orchestrator.RoleVerifier:
		return verifierInstructions
	case orchestrator.RoleSynthesizer:
		return synthesizerInstructions
	default:
		return researchInstructions
	}
}

// orchestrationRecord is the persisted form of one plan run under
// sessions/<id>/orchestration/: the plan (task contracts and their DAG), the
// trace id, the final state of every task on the shared board, the event
// log, messages and dead letters, and what a saga compensated.
type orchestrationRecord struct {
	Plan               orchestrator.Plan        `json:"plan"`
	TraceID            string                   `json:"trace_id"`
	Status             string                   `json:"status"`
	Tasks              []orchestrator.TaskEntry `json:"tasks"`
	Events             []orchestrator.Event     `json:"events,omitempty"`
	Messages           []orchestrator.Message   `json:"messages,omitempty"`
	DeadLetters        []orchestrator.Message   `json:"dead_letters,omitempty"`
	Compensated        []string                 `json:"compensated,omitempty"`
	CompensationErrors []string                 `json:"compensation_errors,omitempty"`
	Usage              orchestrator.Usage       `json:"usage"`
	At                 string                   `json:"at"`
	// ResumedFrom is the trace id of the interrupted run this one resumed.
	ResumedFrom string `json:"resumed_from,omitempty"`
	// Noticed marks an interrupted record whose notice was already shown in
	// the chat, so reopening the chat does not repeat it.
	Noticed bool `json:"noticed,omitempty"`
}

// newTraceID names a trace from the chat, turn and clock.
func newTraceID(ctx context.Context) string {
	conv, turn := 0, 0
	if rc := runFrom(ctx); rc != nil {
		conv, turn = rc.conv, rc.turn
	}
	return fmt.Sprintf("trace-c%d-t%d-%x", conv, turn, time.Now().UnixNano())
}

// runPlan runs a validated plan on the orchestrator scheduler and persists
// the board snapshot and span lines under the chat's folder. It never fails
// the delegation: a rejected plan comes back as a failed summary.
func (a *app) runPlan(ctx context.Context, plan orchestrator.Plan, exec orchestrator.Executor, concurrency int, policy string) (orchestrator.Summary, *orchestrator.Trace) {
	return a.runPlanFrom(ctx, plan, exec, concurrency, policy, orchestrationRecord{})
}

// runPlanFrom is runPlan with the option of resuming an interrupted run:
// prior holds the saved board, whose completed tasks are kept and never run
// again. While the plan runs a "running" snapshot is written under the
// chat's orchestration folder, so a restart can tell the run was cut off.
func (a *app) runPlanFrom(ctx context.Context, plan orchestrator.Plan, exec orchestrator.Executor, concurrency int, policy string, prior orchestrationRecord) (orchestrator.Summary, *orchestrator.Trace) {
	traceID := newTraceID(ctx)
	runningPath := ""
	if rc := runFrom(ctx); rc != nil && rc.sessionID != "" {
		if dir, err := orchestrationDir(rc.sessionID); err == nil {
			if err := os.MkdirAll(dir, 0o700); err == nil {
				runningPath = filepath.Join(dir, runningRecordName(traceID))
			}
		}
	}
	opts := orchestrator.Options{
		Concurrency:   concurrency,
		FailurePolicy: policy,
		TraceID:       traceID,
		Resume:        prior.Tasks,
	}
	if runningPath != "" {
		opts.OnProgress = func(tasks []orchestrator.TaskEntry, events []orchestrator.Event, usage orchestrator.Usage) {
			rec := orchestrationRecord{
				Plan: plan, TraceID: traceID, Status: orchestrationStatusRunning,
				Tasks: tasks, Events: events, Usage: usage,
				At:          time.Now().UTC().Format(time.RFC3339),
				ResumedFrom: prior.TraceID,
			}
			if err := writeOrchestrationFile(runningPath, rec); err != nil {
				applog.Printf("could not save the orchestration snapshot: %v", err)
			}
		}
	}
	s, err := orchestrator.NewScheduler(plan, exec, opts)
	if err != nil {
		applog.Printf("orchestration plan %s rejected: %v", plan.Name, err)
		return orchestrator.Summary{Status: "failed"}, orchestrator.NewTrace(opts.TraceID, nil)
	}
	sum, err := s.Run(ctx)
	if err != nil {
		applog.Printf("orchestration plan %s failed: %v", plan.Name, err)
		if runningPath != "" {
			_ = os.Remove(runningPath)
		}
		return orchestrator.Summary{Status: "failed"}, s.Trace()
	}
	saveOrchestration(ctx, plan, sum, s.Board(), s.Trace(), prior.TraceID)
	applog.Printf("orchestration %s: %d task(s), status %s, %d compensated",
		plan.Name, len(plan.Tasks), sum.Status, len(sum.Compensated))
	return sum, s.Trace()
}

// saveOrchestration writes the board snapshot (tasks, events, messages) as
// JSON and appends the run's spans to spans.jsonl under the chat's folder,
// then drops the in-flight running snapshot of the run. It is best effort: a
// failed write is logged and never fails the run.
func saveOrchestration(ctx context.Context, plan orchestrator.Plan, sum orchestrator.Summary, board *orchestrator.Board, tr *orchestrator.Trace, resumedFrom string) {
	rc := runFrom(ctx)
	if rc == nil || rc.sessionID == "" || tr == nil {
		return
	}
	dir, err := transcript.SessionDir(rc.sessionID)
	if err != nil {
		applog.Printf("could not locate the chat folder for the orchestration record: %v", err)
		return
	}
	outDir := filepath.Join(dir, "orchestration")
	if err := os.MkdirAll(outDir, 0o700); err != nil {
		applog.Printf("could not create the orchestration folder: %v", err)
		return
	}
	rec := orchestrationRecord{
		Plan:               plan,
		TraceID:            tr.ID(),
		Status:             sum.Status,
		Tasks:              sum.Tasks,
		Events:             sum.Events,
		Compensated:        sum.Compensated,
		CompensationErrors: sum.CompensationErrors,
		Usage:              sum.Usage,
		At:                 time.Now().UTC().Format(time.RFC3339),
		ResumedFrom:        resumedFrom,
	}
	if board != nil {
		rec.Messages = board.Messages()
		rec.DeadLetters = board.DeadLetters()
	}
	data, err := json.MarshalIndent(rec, "", "  ")
	if err != nil {
		applog.Printf("could not encode the orchestration record: %v", err)
		return
	}
	now := time.Now()
	name := fmt.Sprintf("tasks-turn-%04d-%d.json", rc.turn, now.UnixNano())
	if err := os.WriteFile(filepath.Join(outDir, name), data, 0o600); err != nil {
		applog.Printf("could not save the orchestration record: %v", err)
	}
	_ = os.Remove(filepath.Join(outDir, runningRecordName(tr.ID())))
	f, err := os.OpenFile(filepath.Join(outDir, "spans.jsonl"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		applog.Printf("could not open the spans file: %v", err)
		return
	}
	if _, err := f.Write(tr.JSONLines()); err != nil {
		applog.Printf("could not append spans: %v", err)
	}
	_ = f.Close()
}

// outcomeResult maps one subagent outcome to the orchestrator result.
func outcomeResult(out researchOutcome) orchestrator.Result {
	env := out.envelope("research")
	raw, _ := json.Marshal(env)
	res := orchestrator.Result{
		Status:    "ok",
		Output:    out.text,
		Error:     out.errText,
		Envelope:  raw,
		ToolCalls: len(out.tools),
		Usage: orchestrator.Usage{
			ModelCalls:   out.usage.ModelCalls,
			InputTokens:  out.usage.InputTokens,
			OutputTokens: out.usage.OutputTokens,
			CostMicros:   out.usage.CostMicros,
		},
	}
	for _, ev := range out.evidence {
		res.Evidence = append(res.Evidence, ev.Tool+" "+ev.Ref)
	}
	switch out.status {
	case "ok":
		res.Status = "ok"
	case "stopped":
		res.Status = "canceled"
		if res.Error == "" {
			res.Error = "stopped"
		}
	default:
		res.Status = "failed"
	}
	return res
}

// unrunOutcome builds the outcome of a task that never produced one (it was
// canceled before it started, or the scheduler refused its result).
func unrunOutcome(entry orchestrator.TaskEntry) researchOutcome {
	status, reason := "failed", entry.Error
	if entry.State == orchestrator.StateCanceled {
		status = "stopped"
	}
	if reason == "" {
		reason = "the task did not run"
	}
	verb := "failed"
	if status == "stopped" {
		verb = "stopped"
	}
	return researchOutcome{
		status:  status,
		errText: reason,
		text:    "Error: research subagent " + verb + ": " + reason,
	}
}

// findTask returns the board entry of a task from a summary.
func findTask(entries []orchestrator.TaskEntry, id string) orchestrator.TaskEntry {
	for _, e := range entries {
		if e.TaskID == id {
			return e
		}
	}
	return orchestrator.TaskEntry{TaskID: id}
}
