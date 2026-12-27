// Reloading orchestration records after a restart: a plan run keeps a
// "running" snapshot under sessions/<id>/orchestration while it runs and is
// replaced by the final record when it finishes. A snapshot still marked
// running on the next start was cut off by a crash or a kill; it is marked
// interrupted, said once in the chat, and its finished tasks are kept so a
// resume does not run them again.

package app

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"yy/internal/applog"
	"yy/internal/orchestrator"
	"yy/internal/transcript"
)

const (
	orchestrationStatusRunning     = "running"
	orchestrationStatusInterrupted = "interrupted"
)

// orchestrationDir is the chat's orchestration folder.
func orchestrationDir(sessionID string) (string, error) {
	dir, err := transcript.SessionDir(sessionID)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "orchestration"), nil
}

// runningRecordName is the in-flight snapshot file of one plan run.
func runningRecordName(traceID string) string {
	return "running-" + traceID + ".json"
}

// writeOrchestrationFile writes a record atomically (temp file, then rename).
func writeOrchestrationFile(path string, rec orchestrationRecord) error {
	data, err := json.MarshalIndent(rec, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

// loadOrchestrationRecord reads one saved record.
func loadOrchestrationRecord(path string) (orchestrationRecord, error) {
	var rec orchestrationRecord
	data, err := os.ReadFile(path)
	if err != nil {
		return rec, err
	}
	err = json.Unmarshal(data, &rec)
	return rec, err
}

// markInterruptedOrchestrations marks the plan runs still marked running in
// a chat's orchestration folder as interrupted, once each, and returns the
// notice lines for the chat. A record already noticed (or one that finished)
// is left alone, so reopening the chat does not repeat the notice.
func markInterruptedOrchestrations(sessionDir string) []string {
	outDir := filepath.Join(sessionDir, "orchestration")
	entries, err := os.ReadDir(outDir)
	if err != nil {
		return nil
	}
	var notes []string
	for _, ent := range entries {
		name := ent.Name()
		if ent.IsDir() || !strings.HasPrefix(name, "running-") || !strings.HasSuffix(name, ".json") {
			continue
		}
		path := filepath.Join(outDir, name)
		rec, err := loadOrchestrationRecord(path)
		if err != nil {
			applog.Printf("could not read the orchestration record %s: %v", path, err)
			continue
		}
		if rec.Status != orchestrationStatusRunning || rec.Noticed {
			continue
		}
		rec.Status = orchestrationStatusInterrupted
		rec.Noticed = true
		if err := writeOrchestrationFile(path, rec); err != nil {
			applog.Printf("could not mark the orchestration record interrupted: %v", err)
			continue
		}
		notes = append(notes, interruptedOrchestrationNotice(rec))
	}
	return notes
}

// interruptedOrchestrationNotice names a plan that was cut off by the
// restart: how many tasks finished, how many did not, and that the finished
// ones are kept.
func interruptedOrchestrationNotice(rec orchestrationRecord) string {
	done, total := 0, len(rec.Tasks)
	for _, t := range rec.Tasks {
		if t.State == orchestrator.StateCompleted {
			done++
		}
	}
	if total == 0 {
		total = len(rec.Plan.Tasks)
	}
	return fmt.Sprintf(tr("The plan %q was interrupted by a restart before it finished (%d of %d tasks completed; their results are kept and will not run again).",
		"计划“%s”在完成前被重启中断（%d/%d 个任务已完成，已完成的结果会保留、不会重跑）。"), rec.Plan.Name, done, total)
}

// unfinishedOrchestrations returns the plan runs of a chat that did not
// finish (still running or marked interrupted), for a resume.
func unfinishedOrchestrations(sessionID string) []orchestrationRecord {
	outDir, err := orchestrationDir(sessionID)
	if err != nil {
		return nil
	}
	entries, err := os.ReadDir(outDir)
	if err != nil {
		return nil
	}
	var out []orchestrationRecord
	for _, ent := range entries {
		name := ent.Name()
		if ent.IsDir() || !strings.HasPrefix(name, "running-") || !strings.HasSuffix(name, ".json") {
			continue
		}
		rec, err := loadOrchestrationRecord(filepath.Join(outDir, name))
		if err != nil {
			continue
		}
		if rec.Status == orchestrationStatusRunning || rec.Status == orchestrationStatusInterrupted {
			out = append(out, rec)
		}
	}
	return out
}

// resumePlan runs an interrupted plan from its saved board: completed tasks
// keep their results and are not executed again, the rest run as before.
func (a *app) resumePlan(ctx context.Context, rec orchestrationRecord, exec orchestrator.Executor, concurrency int, policy string) (orchestrator.Summary, *orchestrator.Trace) {
	return a.runPlanFrom(ctx, rec.Plan, exec, concurrency, policy, rec)
}
