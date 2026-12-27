package app

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"yy/internal/platform"
	"yy/internal/tools"
)

// tasksWindow is a window with the panel shut and one running background
// command in the strip.
func tasksWindow(t *testing.T) (*app, *ui.Tester, context.Context) {
	t.Helper()
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	a.taskMu.Lock()
	a.taskSeq = 1
	a.taskList = append(a.taskList, &bgTask{
		id: 1, convID: a.active.Get(), title: "slow job", command: "npx vite --port 5173 --strictPort",
		started: time.Now(), cancel: cancel,
	})
	a.taskMu.Unlock()
	a.syncTasks()
	a.panel.Set(false)
	tt := ui.NewTester(a.view, 1200, 760)
	t.Cleanup(tt.Close)
	tt.Frame()
	return a, tt, ctx
}

// TestBackgroundStripShowsFullCommandOnExpand opens the strip's card and
// folds one task's full command line open and shut: the row is the toggle,
// and nothing else opens.
func TestBackgroundStripShowsFullCommandOnExpand(t *testing.T) {
	a, tt, _ := tasksWindow(t)
	if tt.HasText("npx vite --port 5173 --strictPort") {
		t.Fatalf("the folded card shows its command line: %q", tt.Texts())
	}
	if err := tt.Click("Expand background tasks"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("Expand background task: slow job"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("npx vite --port 5173 --strictPort") {
		t.Fatalf("the opened card does not show its command line: %q", tt.Texts())
	}
	if _, ok := tt.Find("Collapse background task: slow job"); !ok {
		t.Fatalf("the row does not offer to fold: %q", tt.Texts())
	}
	if err := tt.Click("Collapse background task: slow job"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if tt.HasText("npx vite --port 5173 --strictPort") {
		t.Fatalf("the folded card kept its command line: %q", tt.Texts())
	}
	if a.panel.Peek() {
		t.Fatal("opening a command line opened the panel")
	}
}

// TestBackgroundStripStopsTask clicks the strip's stop button: the task's
// context is cancelled.
func TestBackgroundStripStopsTask(t *testing.T) {
	_, tt, ctx := tasksWindow(t)
	if err := tt.Click("Expand background tasks"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("Stop background task: slow job"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if ctx.Err() == nil {
		t.Fatal("the stop button did not stop the task")
	}
}

// TestBackgroundStripHidesFinishedTaskAtOnce ends the task on its own: the
// strip and its pill leave at once with no dismiss click, while the task
// stays in the registry task_status reads.
func TestBackgroundStripHidesFinishedTaskAtOnce(t *testing.T) {
	a, tt, _ := tasksWindow(t)
	if !tt.HasText("Background tasks") || !tt.HasText("1 running") {
		t.Fatalf("the strip does not show the running task: %q", tt.Texts())
	}
	if err := tt.Click("Expand background tasks"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	a.taskMu.Lock()
	a.taskList[0].done = true
	a.taskList[0].doneAt = time.Now()
	a.taskList[0].code = 0
	a.taskList[0].output = "/tmp/async-out.txt"
	a.taskMu.Unlock()
	a.syncTasks()
	tt.Frame()
	if tt.HasText("Background tasks") {
		t.Fatalf("the strip stayed after the task ended: %q", tt.Texts())
	}
	if _, ok := tt.Find("Expand background task: slow job"); ok {
		t.Fatalf("the strip kept the ended task: %q", tt.Texts())
	}
	if joined := strings.Join(tt.Texts(), "\n"); strings.Contains(joined, "finished") {
		t.Fatalf("the strip kept a finished count: %q", tt.Texts())
	}
	ctx := context.WithValue(context.Background(), runKey{}, &runContext{conv: a.active.Get()})
	out := a.taskStatus(ctx, tools.TaskStatusInput{ID: 1})
	for _, want := range []string{"task 1: done · exit 0", "output saved to: /tmp/async-out.txt"} {
		if !strings.Contains(out, want) {
			t.Fatalf("task_status = %q, want %q", out, want)
		}
	}
}

// TestBackgroundTaskStripFoldsToTitleAndListsTasks keeps the strip above the
// composer folded to its title and count: clicking it lists every task, and
// the header's fold button puts the pill back.
func TestBackgroundTaskStripFoldsToTitleAndListsTasks(t *testing.T) {
	a, tt, _ := tasksWindow(t)
	a.taskMu.Lock()
	a.taskSeq = 2
	a.taskList = append(a.taskList, &bgTask{
		id: 2, convID: a.active.Get(), title: "dev server", command: "go run ./cmd/dev", started: time.Now(),
	})
	a.taskMu.Unlock()
	a.syncTasks()
	tt.Frame()
	if !tt.HasText("Background tasks") || !tt.HasText("2 running") {
		t.Fatalf("the folded strip does not show its title and count: %q", tt.Texts())
	}
	if tt.HasText("slow job") || tt.HasText("dev server") {
		t.Fatalf("the folded strip lists its tasks: %q", tt.Texts())
	}
	if err := tt.Click("Expand background tasks"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("slow job") || !tt.HasText("dev server") {
		t.Fatalf("the opened strip does not list every task: %q", tt.Texts())
	}
	if err := tt.Click("Fold background tasks"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if tt.HasText("slow job") || tt.HasText("dev server") {
		t.Fatalf("the folded strip kept its rows: %q", tt.Texts())
	}
	if !tt.HasText("Background tasks") {
		t.Fatalf("the folded strip lost its title: %q", tt.Texts())
	}
}

// TestPanelHasNoTasksTab checks the panel's Tasks tab is gone, the Table
// tab stays, and a config naming the removed tab opens the web page.
func TestPanelHasNoTasksTab(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	tt := ui.NewTester(a.view, 1200, 760)
	defer tt.Close()
	a.panel.Set(true)
	tt.Frame()
	if _, ok := tt.Find("Tasks"); ok {
		t.Fatalf("the panel still has a Tasks tab: %q", tt.Texts())
	}
	if _, ok := tt.Find("Table"); !ok {
		t.Fatalf("the panel lost its Table tab: %q", tt.Texts())
	}
	if got := (platform.WindowConfig{PanelTab: "tasks"}).PanelTabIndex(); got != platform.TabWeb {
		t.Fatalf("a saved tasks tab opens tab %d, want the web page", got)
	}
}
