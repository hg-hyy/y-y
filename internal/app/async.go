// Local background commands: bash_async starts a shell command that runs on
// its own after the turn that started it, task_status reads its state and
// output, and task_stop stops it. A task belongs to the chat that started it;
// it shows above the composer and notifies when it ends.
package app

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/microsoft/agent-framework-go/tool"
	"github.com/microsoft/agent-framework-go/tool/functool"

	"yy/internal/hooks"
	"yy/internal/session"
	"yy/internal/tools"
	"yy/internal/transcript"
)

// bgTask is one local background command started with bash_async.
type bgTask struct {
	id     int
	convID int
	sid    string
	// title is what the strip and the notifications call it: the
	// description given with the command, or the command itself.
	title   string
	command string
	started time.Time
	done    bool
	doneAt  time.Time
	code    int
	// timedOut is true when the command hit its timeout and was stopped.
	timedOut bool
	// stopped is true when the person stopped it before it ended.
	stopped bool
	// err is why the command could not run at all.
	err string
	// output is the path of the saved output, "" when it could not be saved.
	output string
	// text is the output task_status hands the model, capped.
	text string
	// cancel stops the command's process.
	cancel context.CancelFunc
}

// asyncTools are the background task tools, mounted after the basic six.
func (a *app) asyncTools() []tool.Tool {
	return []tool.Tool{
		tool.ApprovalRequiredFunc(functool.MustNew(functool.Config{
			Name:        "bash_async",
			Description: "Start a shell command in the background and return at once; its output is saved when it ends (timeout_s defaults to 30 min).",
		}, func(ctx context.Context, in tools.BashInput) (string, error) {
			return a.startBackgroundTask(ctx, in)
		})),
		functool.MustNew(functool.Config{
			Name:        "task_status",
			Description: "Show this chat's background tasks, or one task's state and output.",
		}, func(ctx context.Context, in tools.TaskStatusInput) (string, error) {
			return a.taskStatus(ctx, in), nil
		}),
		functool.MustNew(functool.Config{
			Name:        "task_stop",
			Description: "Stop a running background task of this chat.",
		}, func(ctx context.Context, in tools.TaskStopInput) (string, error) {
			return a.stopTaskTool(ctx, in), nil
		}),
	}
}

// startBackgroundTask is bash_async: the pre_bash hook runs now, then the
// command starts on a context of its own, so the turn that started it can end
// while the command keeps going. The task is stopped only by task_stop, the
// strip's stop button, a deleted chat or yy quitting.
func (a *app) startBackgroundTask(ctx context.Context, in tools.BashInput) (string, error) {
	ws := a.workspace(ctx)
	if ws.Unavailable != nil {
		return toolText("", ws.Unavailable)
	}
	sh, err := a.shell()
	if err != nil {
		return toolText("", err)
	}
	cfg := a.cfgCopy()
	runner := hooks.Runner{Config: cfg.Hooks, Shell: sh, OnRun: a.hookRan(ctx), BlockProgram: programBlocker(),
		Sandbox: a.osSandbox(ws), BlockNetwork: cfg.shellNetworkBlocked()}
	if reason, blocked := runner.PreBash(ctx, ws.Root, in.Command); blocked {
		return toolText("the command was refused by the pre_bash hook: "+reason, nil)
	}
	timeout := tools.MaxTimeout
	if in.TimeoutS > 0 {
		timeout = time.Duration(in.TimeoutS) * time.Second
		if timeout > tools.MaxTimeout {
			timeout = tools.MaxTimeout
		}
	}
	rc := runFrom(ctx)
	convID := 0
	if rc != nil {
		convID = rc.conv
	}
	title := strings.TrimSpace(in.Description)
	if title == "" {
		title = oneLineText(in.Command, 60)
	}
	taskCtx, cancel := context.WithCancel(context.Background())
	task := &bgTask{
		convID:  convID,
		sid:     ws.Session,
		title:   title,
		command: in.Command,
		started: time.Now(),
		cancel:  cancel,
	}
	a.taskMu.Lock()
	a.taskSeq++
	task.id = a.taskSeq
	a.taskList = append(a.taskList, task)
	a.taskMu.Unlock()
	// The task's own context keeps the chat's run context, so its output and
	// audit entries still land in the chat's folder after the turn is over.
	bgCtx := context.Background()
	if rc != nil {
		bgCtx = context.WithValue(bgCtx, runKey{}, rc)
	}
	if ws.Session != "" {
		if dir, derr := transcript.SessionDir(ws.Session); derr == nil {
			_ = session.AppendEvent(dir, session.Event{
				Type: "task_start",
				Text: fmt.Sprintf("task %d: %s", task.id, oneLineText(in.Command, 80)),
			})
		}
	}
	a.post(func() {
		a.syncTasks()
		a.startTicker()
	})
	maxChars := cfg.outputMaxChars()
	go a.runBackgroundTask(taskCtx, bgCtx, task, sh, runner, ws.Root, in.Command, timeout, maxChars, a.osSandbox(ws))
	// A command that starts a local server opens its page once it answers.
	go a.watchLocalService(taskCtx, task.id, in.Command)
	return fmt.Sprintf("Started background task %d: %s. It runs on its own and does not hold up this turn; its output is saved to the chat's outputs folder when it ends and the task shows above the composer. Check it with task_status (id %d) or stop it with task_stop.",
		task.id, oneLineText(in.Command, 80), task.id), nil
}

// runBackgroundTask waits for one background command, saves its output under
// the chat's outputs folder, records it in the chat's journal and notifies
// the person when it ended.
func (a *app) runBackgroundTask(taskCtx, bgCtx context.Context, task *bgTask, sh tools.Shell, runner hooks.Runner, dir, command string, timeout time.Duration, maxChars int, sandboxed bool) {
	cfg := a.cfgCopy()
	res, err := sh.Exec(taskCtx, tools.ShellRun{
		Command:      command,
		Dir:          dir,
		Timeout:      timeout,
		MaxChars:     maxChars,
		BlockProgram: programBlocker(),
		Sandbox:      sandboxed,
		BlockNetwork: cfg.shellNetworkBlocked(),
	})
	a.auditBlockedPrograms(bgCtx, "bash_async", res.Blocked)
	stopped := taskCtx.Err() != nil
	full := ""
	if err != nil {
		if stopped {
			full = "[stopped] the command was stopped before it finished\n"
		} else {
			full = "[error] " + err.Error() + "\n"
		}
	} else {
		runner.Fire(bgCtx, hooks.EventPostBash, dir,
			"YY_BASH_COMMAND="+command,
			"YY_BASH_EXIT="+strconv.Itoa(res.Code))
		full = tools.ShellOutput(res, timeout)
	}
	output, _ := a.saveOutputFile(bgCtx, "async", full)
	capped := tools.TruncateMiddle(full, maxChars)
	a.taskMu.Lock()
	task.done = true
	task.doneAt = time.Now()
	task.stopped = stopped
	task.code = res.Code
	task.timedOut = res.TimedOut
	task.output = output
	task.text = capped
	if err != nil && !stopped {
		task.err = err.Error()
	}
	snap := *task
	a.taskMu.Unlock()
	a.recordTaskEnd(snap)
	a.post(func() {
		a.syncTasks()
		a.notifyTaskDone(snap)
	})
}

// recordTaskEnd writes the task's end into the chat's journal, next to the
// turn events.
func (a *app) recordTaskEnd(t bgTask) {
	if t.sid == "" {
		return
	}
	dir, err := transcript.SessionDir(t.sid)
	if err != nil {
		return
	}
	_ = session.AppendEvent(dir, session.Event{
		Type: "task_end",
		Text: fmt.Sprintf("task %d %s: %s", t.id, taskState(t, t.doneAt), oneLineText(t.command, 80)),
	})
}

// taskState is one task's state as the strip and task_status read it.
func taskState(t bgTask, now time.Time) string {
	if !t.done {
		return tr("running ", "运行中 ") + elapsed(t.started, now)
	}
	d := elapsed(t.started, t.doneAt)
	switch {
	case t.stopped:
		return tr("stopped after ", "已停止，运行 ") + d
	case t.err != "":
		return tr("could not run: ", "无法运行：") + t.err
	case t.timedOut:
		return tr("timed out after ", "超时，运行 ") + d
	default:
		return fmt.Sprintf(tr("done · exit %d · %s", "完成 · 退出码 %d · %s"), t.code, d)
	}
}

// taskFailed reports whether a finished task ended badly: a non-zero exit, a
// timeout or a command that could not run. A task the person stopped is not
// a failure.
func taskFailed(t bgTask) bool {
	if !t.done {
		return false
	}
	return t.err != "" || t.timedOut || (!t.stopped && t.code != 0)
}

// taskStatus is task_status: the chat's background tasks, or one task with
// its state and output.
func (a *app) taskStatus(ctx context.Context, in tools.TaskStatusInput) string {
	convID := 0
	if rc := runFrom(ctx); rc != nil {
		convID = rc.conv
	}
	now := time.Now()
	a.taskMu.Lock()
	var list []bgTask
	for _, t := range a.taskList {
		if t.convID != convID || (in.ID > 0 && t.id != in.ID) {
			continue
		}
		list = append(list, *t)
	}
	a.taskMu.Unlock()
	if len(list) == 0 {
		if in.ID > 0 {
			return fmt.Sprintf("No background task %d in this chat.", in.ID)
		}
		return "This chat has no background tasks."
	}
	if in.ID > 0 {
		t := list[0]
		var b strings.Builder
		fmt.Fprintf(&b, "task %d: %s\n", t.id, taskState(t, now))
		fmt.Fprintf(&b, "command: %s\n", oneLineText(t.command, 200))
		if t.output != "" {
			fmt.Fprintf(&b, "output saved to: %s\n", t.output)
		}
		if t.done {
			if strings.TrimSpace(t.text) != "" {
				fmt.Fprintf(&b, "--- output ---\n%s", tools.TruncateMiddle(t.text, 8000))
			}
		} else {
			b.WriteString("(still running; the output is saved when the task ends)")
		}
		return b.String()
	}
	var b strings.Builder
	b.WriteString("Background tasks of this chat:\n")
	for _, t := range list {
		fmt.Fprintf(&b, "- %d: %s — %s\n", t.id, taskState(t, now), oneLineText(t.command, 80))
	}
	return strings.TrimRight(b.String(), "\n")
}

// stopTaskTool is task_stop: it cancels the command's process; the task row
// then shows it stopped and its output is saved.
func (a *app) stopTaskTool(ctx context.Context, in tools.TaskStopInput) string {
	convID := 0
	if rc := runFrom(ctx); rc != nil {
		convID = rc.conv
	}
	if in.ID <= 0 {
		return "Give the id of the background task to stop (task_status lists them)."
	}
	a.taskMu.Lock()
	var found *bgTask
	for _, t := range a.taskList {
		if t.id == in.ID && t.convID == convID {
			found = t
			break
		}
	}
	if found == nil {
		a.taskMu.Unlock()
		return fmt.Sprintf("No background task %d in this chat.", in.ID)
	}
	if found.done {
		state := taskState(*found, time.Now())
		a.taskMu.Unlock()
		return fmt.Sprintf("Background task %d already finished (%s).", in.ID, state)
	}
	cancel := found.cancel
	cmd := found.command
	a.taskMu.Unlock()
	if cancel != nil {
		cancel()
	}
	return fmt.Sprintf("Stopping background task %d: %s", in.ID, oneLineText(cmd, 120))
}

// syncTasks copies the task registry into the view's signal; main thread.
func (a *app) syncTasks() {
	if a.bgTasks == nil {
		return
	}
	a.taskMu.Lock()
	out := make([]bgTask, 0, len(a.taskList))
	for _, t := range a.taskList {
		out = append(out, *t)
	}
	a.taskMu.Unlock()
	a.bgTasks.Set(out)
	a.stopTickerIfIdle()
}

// hasRunningTask reports whether a background command is still running; the
// 250ms ticker keeps running while one is, so the strip's elapsed time moves.
func (a *app) hasRunningTask() bool {
	if a.bgTasks == nil {
		return false
	}
	for _, t := range a.bgTasks.Peek() {
		if !t.done {
			return true
		}
	}
	return false
}

// stopTask cancels a running background command, as its stop button does.
// Main thread.
func (a *app) stopTask(id int) {
	a.taskMu.Lock()
	var cancel context.CancelFunc
	for _, t := range a.taskList {
		if t.id == id && !t.done {
			cancel = t.cancel
		}
	}
	a.taskMu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// dismissTask takes a background task off the strip; a running one is
// stopped first. Its output file stays in the chat's outputs folder.
func (a *app) dismissTask(id int) {
	a.taskMu.Lock()
	kept := make([]*bgTask, 0, len(a.taskList))
	for _, t := range a.taskList {
		if t.id == id {
			if !t.done && t.cancel != nil {
				t.cancel()
			}
			continue
		}
		kept = append(kept, t)
	}
	a.taskList = kept
	a.taskMu.Unlock()
	a.syncTasks()
}

// dropTasksOfChat stops and forgets the background tasks of a deleted chat.
func (a *app) dropTasksOfChat(convID int) {
	a.taskMu.Lock()
	kept := make([]*bgTask, 0, len(a.taskList))
	for _, t := range a.taskList {
		if t.convID == convID {
			if !t.done && t.cancel != nil {
				t.cancel()
			}
			continue
		}
		kept = append(kept, t)
	}
	a.taskList = kept
	a.taskMu.Unlock()
	a.post(a.syncTasks)
}

// cancelAllTasks stops every running background command: a task outlives the
// turn that started it, but not the app.
func (a *app) cancelAllTasks() {
	if a == nil {
		return
	}
	a.taskMu.Lock()
	for _, t := range a.taskList {
		if !t.done && t.cancel != nil {
			t.cancel()
		}
	}
	a.taskMu.Unlock()
}
