package app

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"yy/internal/tools"
)

// asyncSleepCommand is a shell command for the shell the app uses: wait for
// the seconds, print out, then write done into marker.
func asyncSleepCommand(sh tools.Shell, seconds int, out, marker string) string {
	if strings.HasPrefix(sh.Name, "pwsh") || strings.HasPrefix(sh.Name, "powershell") {
		return "Start-Sleep -Seconds " + strconv.Itoa(seconds) + "; Write-Output '" + out + "'; Set-Content -Path '" + marker + "' -Value done"
	}
	return "sleep " + strconv.Itoa(seconds) + "; echo " + out + "; echo done > " + marker
}

// TestBashAsyncTaskRunsAfterTurnAndSavesOutput starts a slow command with
// bash_async: the turn ends at once while the command keeps running, the task
// shows above the composer, its output is saved when it ends, and dismissing
// it takes the row off the strip.
func TestBashAsyncTaskRunsAfterTurnAndSavesOutput(t *testing.T) {
	sh, err := tools.FindShell("")
	if err != nil {
		t.Skipf("no shell to run the command: %v", err)
	}
	dir := t.TempDir()
	cmd := asyncSleepCommand(sh, 2, "bg-finished", "done.txt")
	args, _ := json.Marshal(map[string]string{"command": cmd, "description": "slow job"})
	fm, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call-1", name: "bash_async", args: string(args)}},
		modelTurn{text: "all done"},
	)
	a, tt := projectApp(t, dir, baseURL)
	t.Cleanup(a.cancelAllTasks)
	sendPrompt(t, tt, "start the slow job")
	waitTurnDone(t, tt, a, 2)
	if !tt.HasText("all done") {
		t.Fatalf("the turn did not finish: %q", tt.Texts())
	}
	if joined := strings.Join(fm.lastToolResults(), "\n"); !strings.Contains(joined, "Started background task 1: ") {
		t.Fatalf("bash_async result = %q, want the task id", joined)
	}
	// The turn ended while the command still runs.
	tt.Frame()
	tasks := a.bgTasks.Peek()
	if len(tasks) != 1 || tasks[0].done {
		t.Fatalf("background tasks after the turn = %+v, want one still running", tasks)
	}
	// The strip is folded to its title; open it to see the task.
	if err := tt.Click("Expand background tasks"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if _, ok := tt.Find("Expand background task: slow job"); !ok {
		t.Fatalf("the strip does not list the task: %q", tt.Texts())
	}
	if _, ok := tt.Find("Stop background task: slow job"); !ok {
		t.Fatalf("the strip has no stop button for the task: %q", tt.Texts())
	}
	// Wait for the command to end on its own.
	deadline := time.Now().Add(20 * time.Second)
	var task bgTask
	for time.Now().Before(deadline) {
		tt.Frame()
		tasks = a.bgTasks.Peek()
		if len(tasks) == 1 && tasks[0].done {
			task = tasks[0]
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if !task.done {
		t.Fatalf("the background command never ended: %+v", a.bgTasks.Peek())
	}
	if task.code != 0 || task.err != "" || task.timedOut || task.stopped {
		t.Fatalf("task ended badly: %+v", task)
	}
	if !strings.Contains(task.text, "bg-finished") {
		t.Fatalf("task output = %q, want the command's output", task.text)
	}
	if task.output == "" {
		t.Fatal("the task output was not saved")
	}
	raw, err := os.ReadFile(task.output)
	if err != nil || !strings.Contains(string(raw), "bg-finished") {
		t.Fatalf("saved output %q = %q, %v", task.output, string(raw), err)
	}
	if _, err := os.Stat(filepath.Join(dir, "done.txt")); err != nil {
		t.Fatalf("the command did not run to the end: %v", err)
	}
	// The task ended on its own: the strip and its pill leave at once,
	// with no dismiss click, while task_status still reads the task.
	tt.Frame()
	if tt.HasText("Background tasks") {
		t.Fatalf("the strip stayed after the task ended: %q", tt.Texts())
	}
	if _, ok := tt.Find("Expand background task: slow job"); ok {
		t.Fatalf("the strip kept the ended task: %q", tt.Texts())
	}
	a.taskMu.Lock()
	convID := a.taskList[0].convID
	a.taskMu.Unlock()
	ctx := context.WithValue(context.Background(), runKey{}, &runContext{conv: convID})
	out := a.taskStatus(ctx, tools.TaskStatusInput{ID: 1})
	if !strings.Contains(out, "bg-finished") {
		t.Fatalf("task_status lost the ended task's output: %q", out)
	}
}

// TestBashAsyncTaskStopAndStatusTools stops a long background command with
// task_stop and reads it back with task_status: one task by id, then the
// chat's list.
func TestBashAsyncTaskStopAndStatusTools(t *testing.T) {
	sh, err := tools.FindShell("")
	if err != nil {
		t.Skipf("no shell to run the command: %v", err)
	}
	dir := t.TempDir()
	cmd := asyncSleepCommand(sh, 60, "never", "never.txt")
	bgArgs, _ := json.Marshal(map[string]string{"command": cmd, "description": "long job"})
	fm, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call-1", name: "bash_async", args: string(bgArgs)}},
		modelTurn{call: &modelCall{id: "call-2", name: "task_stop", args: `{"id":1}`}},
		modelTurn{text: "stopped it"},
		modelTurn{call: &modelCall{id: "call-3", name: "task_status", args: `{"id":1}`}},
		modelTurn{text: "read it"},
		modelTurn{call: &modelCall{id: "call-4", name: "task_status", args: `{}`}},
		modelTurn{text: "listed"},
	)
	a, tt := projectApp(t, dir, baseURL)
	t.Cleanup(a.cancelAllTasks)
	sendPrompt(t, tt, "start a long job then stop it")
	waitTurnDone(t, tt, a, 2)
	if joined := strings.Join(fm.lastToolResults(), "\n"); !strings.Contains(joined, "Stopping background task 1") {
		t.Fatalf("task_stop result = %q, want it stopping the task", joined)
	}
	// Wait until the stopped command is reported done.
	deadline := time.Now().Add(20 * time.Second)
	var task bgTask
	for time.Now().Before(deadline) {
		tt.Frame()
		tasks := a.bgTasks.Peek()
		if len(tasks) == 1 && tasks[0].done {
			task = tasks[0]
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if !task.done || !task.stopped {
		t.Fatalf("task after stop = %+v, want stopped", task)
	}
	if _, err := os.Stat(filepath.Join(dir, "never.txt")); err == nil {
		t.Fatal("the stopped background command kept running and wrote its marker")
	}
	// task_status reads the stopped task's state and saved output.
	sendPrompt(t, tt, "check the task")
	waitTurnDone(t, tt, a, 4)
	joined := strings.Join(fm.lastToolResults(), "\n")
	for _, want := range []string{"task 1: stopped after", "output saved to:", "--- output ---"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("task_status result = %q, want %q", joined, want)
		}
	}
	// task_status with no id lists the chat's tasks.
	sendPrompt(t, tt, "list the tasks")
	waitTurnDone(t, tt, a, 6)
	joined = strings.Join(fm.lastToolResults(), "\n")
	for _, want := range []string{"Background tasks of this chat:", "- 1: stopped after"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("task_status list = %q, want %q", joined, want)
		}
	}
}
