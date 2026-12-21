package app

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
	"unicode/utf8"

	"yy/internal/applog"
	"yy/internal/orchestrator"
	"yy/internal/transcript"
)

// researchRecord is one subagent run written under the chat's own folder
// (sessions/<id>/research/): what it was asked, how many tool calls it made,
// how long it took and the report it handed back. The subagent's own tool
// calls and tool results stay in its separate session and never enter the
// main transcript; this record is the audit trail the person can open.
type researchRecord struct {
	Question string `json:"question"`
	Model    string `json:"model"`
	Chat     int    `json:"chat"`
	// Item is the fan-out ordinal (1..3) of the question, 0 for a single
	// research call.
	Item      int    `json:"item,omitempty"`
	Status    string `json:"status"`
	Error     string `json:"error,omitempty"`
	Steps     int    `json:"steps"`
	Chars     int    `json:"chars,omitempty"`
	ElapsedMS int64  `json:"elapsed_ms"`
	Report    string `json:"report,omitempty"`
	At        string `json:"at"`
	// TaskID, Role and TraceID tie the record to its task contract, the
	// role it ran as and the trace that spans the plan.
	TaskID  string `json:"task_id,omitempty"`
	Role    string `json:"role,omitempty"`
	TraceID string `json:"trace_id,omitempty"`
	// Envelope is the structured result of the run: status, tool calls,
	// evidence references with their times, usage, errors and timing (see
	// envelope.go). The readable tool result carries the same header line.
	Envelope *resultEnvelope `json:"envelope,omitempty"`
}

// saveResearchOutcome writes the record of one subagent run, including its
// result envelope, and returns the record path (empty when it could not be
// written).
func saveResearchOutcome(ctx context.Context, question string, conv, item int, out researchOutcome) string {
	postOutcomeMessage(ctx, out)
	env := out.envelope("research")
	rec := researchRecord{
		Question:  question,
		Model:     out.model,
		Chat:      conv,
		Item:      item,
		Status:    out.status,
		Error:     out.errText,
		Steps:     out.steps,
		Chars:     out.chars,
		ElapsedMS: out.elapsed.Milliseconds(),
		TaskID:    out.taskID,
		Role:      out.role,
		TraceID:   out.traceID,
		Envelope:  &env,
	}
	if out.status == "ok" {
		rec.Report = out.text
	}
	return saveResearchRecord(ctx, rec)
}

// postOutcomeMessage puts the run's result on the plan's shared task board as
// a message row (from the task to the board, typed result or error, carrying
// the correlation id and a reference to the research record). The id is
// derived from the task and status, so a repeated save is deduped by the
// board; a run outside a plan has no task id and posts nothing.
func postOutcomeMessage(ctx context.Context, out researchOutcome) {
	if out.taskID == "" || out.traceID == "" {
		return
	}
	board := orchestrator.BoardFrom(ctx)
	if board == nil {
		return
	}
	typ := orchestrator.MsgError
	if out.status == "ok" {
		typ = orchestrator.MsgResult
	}
	_, _ = board.Post(orchestrator.Message{
		ID:            "result:" + out.taskID + ":" + out.status,
		From:          out.taskID,
		To:            "*",
		Type:          typ,
		CorrelationID: out.traceID,
		SchemaVersion: orchestrator.CurrentSchemaVersion,
		PayloadRef:    "research-record:" + out.taskID,
	})
}

// saveResearchRecord writes one subagent record under the chat's folder and
// returns its path. It is best effort: a failed write is logged and never
// fails the research call.
func saveResearchRecord(ctx context.Context, rec researchRecord) string {
	rc := runFrom(ctx)
	if rc == nil || rc.sessionID == "" {
		return ""
	}
	dir, err := transcript.SessionDir(rc.sessionID)
	if err != nil {
		applog.Printf("could not locate the chat folder for the research record: %v", err)
		return ""
	}
	rec.At = time.Now().UTC().Format(time.RFC3339)
	outDir := filepath.Join(dir, "research")
	if err := os.MkdirAll(outDir, 0o700); err != nil {
		applog.Printf("could not create the research folder: %v", err)
		return ""
	}
	data, err := json.MarshalIndent(rec, "", "  ")
	if err != nil {
		applog.Printf("could not encode the research record: %v", err)
		return ""
	}
	name := fmt.Sprintf("research-turn-%04d-%d.json", rc.turn, time.Now().UnixNano())
	if rec.Item > 0 {
		name = fmt.Sprintf("research-turn-%04d-q%d-%d.json", rc.turn, rec.Item, time.Now().UnixNano())
	}
	path := filepath.Join(outDir, name)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		applog.Printf("could not save the research record: %v", err)
		return ""
	}
	return path
}

// truncateReport cuts a subagent report to max runes and marks the cut.
func truncateReport(s string, max int) string {
	if max <= 0 || utf8.RuneCountInString(s) <= max {
		return s
	}
	r := []rune(s)
	return string(r[:max]) + "\n…(report truncated)"
}
