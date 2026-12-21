package app

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/microsoft/agent-framework-go/tool"
	"github.com/microsoft/agent-framework-go/tool/functool"

	"yy/internal/memory"
)

// The task work-log tools: the model appends one six-field entry when a task
// ends and searches past entries before starting similar work. The log lives
// under the memory root but is never injected into a prompt, so it costs
// nothing until it is searched. Mounted under the same rules as the memory
// tools: only when memory is enabled, the folder is trusted and a chat run is
// in flight; plan mode mounts only the read-only two.

type worklogWriteInput struct {
	Task        string `json:"task"`
	Result      string `json:"result"`
	Decisions   string `json:"decisions,omitempty"`
	DeadEnds    string `json:"dead_ends,omitempty"`
	Environment string `json:"environment,omitempty"`
	Open        string `json:"open,omitempty"`
	Cost        string `json:"cost,omitempty"`
}

type worklogSearchInput struct {
	Query string `json:"query"`
	Limit int    `json:"limit,omitempty"`
}

type worklogReadInput struct {
	Day string `json:"day,omitempty"`
}

// worklogMaxRead bounds one day's work log sent back to the model.
const worklogMaxRead = 8000

// worklogTools are the three work-log tools for a normal chat.
func (a *app) worklogTools() []tool.Tool {
	return append(a.worklogReadTools(), tool.ApprovalRequiredFunc(functool.MustNew(functool.Config{
		Name:        "worklog_write",
		Description: "Append one work-log entry for a finished task: task and result required; decisions, dead_ends, environment, open, cost are one short line each (entry under 1 KB).",
	}, func(ctx context.Context, in worklogWriteInput) (string, error) {
		store, _, _, err := a.memoryTarget(ctx, "")
		if err != nil {
			return toolText("", err)
		}
		e, err := store.AppendWorklog(time.Now(), memory.WorklogEntry{
			Task:        in.Task,
			Result:      in.Result,
			Decisions:   in.Decisions,
			DeadEnds:    in.DeadEnds,
			Environment: in.Environment,
			Open:        in.Open,
			Cost:        in.Cost,
		})
		if err != nil {
			return toolText("", err)
		}
		a.toastMemory(tr("Logged to work log: ", "已写入工作日志：") + oneLineText(e.Task, 60))
		return fmt.Sprintf("Logged task %q in %s.", e.Task, store.WorklogDir()), nil
	})))
}

// worklogReadTools are the read-only work-log tools: mounted in plan mode too.
func (a *app) worklogReadTools() []tool.Tool {
	return []tool.Tool{
		tool.ApprovalRequiredFunc(functool.MustNew(functool.Config{
			Name:        "worklog_search",
			Description: "Search the task work log (newest day first) for lines matching a query; returns the day and the line.",
		}, func(ctx context.Context, in worklogSearchInput) (string, error) {
			store, _, _, err := a.memoryTarget(ctx, "")
			if err != nil {
				return toolText("", err)
			}
			q := strings.TrimSpace(in.Query)
			if q == "" {
				return toolText("", errors.New("worklog_search needs a query"))
			}
			hits, err := store.SearchWorklog(q, in.Limit)
			if err != nil {
				return toolText("", err)
			}
			if len(hits) == 0 {
				return fmt.Sprintf("No work-log lines match %q.", q), nil
			}
			var b strings.Builder
			fmt.Fprintf(&b, "%d work-log lines match %q:", len(hits), q)
			for _, h := range hits {
				fmt.Fprintf(&b, "\n- %s: %s", h.Day, h.Line)
			}
			return b.String(), nil
		})),
		tool.ApprovalRequiredFunc(functool.MustNew(functool.Config{
			Name:        "worklog_read",
			Description: "Read one day of the task work log (YYYY-MM-DD); omit day for today.",
		}, func(ctx context.Context, in worklogReadInput) (string, error) {
			store, _, _, err := a.memoryTarget(ctx, "")
			if err != nil {
				return toolText("", err)
			}
			day := strings.TrimSpace(in.Day)
			if day == "" {
				day = time.Now().Format("2006-01-02")
			}
			text, err := store.ReadWorklog(day)
			if err != nil {
				return toolText("", err)
			}
			if r := []rune(text); len(r) > worklogMaxRead {
				text = string(r[:worklogMaxRead]) + "\n…[truncated; read another day or search to narrow]"
			}
			return text, nil
		})),
	}
}
