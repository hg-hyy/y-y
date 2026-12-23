package app

import (
	"context"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// tasksWindow is a window with the panel open on its Tasks tab and one
// running background command in the strip.
func tasksWindow(t *testing.T) (*app, *ui.Tester, context.Context) {
	t.Helper()
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	a.taskMu.Lock()
	a.taskSeq = 1
	a.taskList = append(a.taskList, &bgTask{
		id: 1, title: "slow job", command: "npx vite --port 5173 --strictPort",
		started: time.Now(), cancel: cancel,
	})
	a.taskMu.Unlock()
	a.syncTasks()
	a.panel.Set(true)
	a.panelTab.Set(tabTasks)
	tt := ui.NewTester(a.view, 1200, 760)
	t.Cleanup(tt.Close)
	tt.Frame()
	return a, tt, ctx
}

// TestTasksTabShowsTaskDetail lists a background command in the panel's
// Tasks tab: its title, full command line and stop button.
func TestTasksTabShowsTaskDetail(t *testing.T) {
	a, tt, ctx := tasksWindow(t)
	if a.panelTab.Peek() != tabTasks {
		t.Fatal("the panel did not open on the Tasks tab")
	}
	if !tt.HasText("npx vite --port 5173 --strictPort") {
		t.Fatalf("the Tasks tab does not show the full command: %q", tt.Texts())
	}
	if _, ok := tt.Find("Stop background task: slow job"); !ok {
		t.Fatalf("the Tasks tab has no stop button: %q", tt.Texts())
	}
	if err := tt.Click("Stop background task: slow job"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if ctx.Err() == nil {
		t.Fatal("the stop button did not stop the task")
	}
}

// TestTasksTabIsEmptyWithoutTasks opens the Tasks tab with nothing running:
// it says so.
func TestTasksTabIsEmptyWithoutTasks(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	a.panel.Set(true)
	a.panelTab.Set(tabTasks)
	tt := ui.NewTester(a.view, 1200, 760)
	defer tt.Close()
	tt.Frame()
	if !tt.HasText("No background tasks") {
		t.Fatalf("the empty Tasks tab says nothing: %q", tt.Texts())
	}
}

// TestBackgroundTaskCardOpensPanelAndFolds clicks the strip's task card: the
// panel comes up on the Tasks tab with the task marked, and the chevron folds
// the command line open and shut in the strip.
func TestBackgroundTaskCardOpensPanelAndFolds(t *testing.T) {
	a, tt, _ := tasksWindow(t)
	// Fold the panel away so the strip is the only place the task shows.
	a.panel.Set(false)
	tt.Frame()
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
		t.Fatalf("the chevron does not offer to fold: %q", tt.Texts())
	}
	if err := tt.Click("Collapse background task: slow job"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if tt.HasText("npx vite --port 5173 --strictPort") {
		t.Fatalf("the folded card kept its command line: %q", tt.Texts())
	}

	// Clicking the card opens the panel on the Tasks tab with the task marked.
	if err := tt.Click("Open background task: slow job"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.panel.Peek() || a.panelTab.Peek() != tabTasks {
		t.Fatalf("panel open = %v tab = %v, want the Tasks tab open", a.panel.Peek(), a.panelTab.Peek())
	}
	if got := a.bgUI.focusSignal().Peek(); got != 1 {
		t.Fatalf("the panel marks task %d, want 1", got)
	}
	if !tt.HasText("npx vite --port 5173 --strictPort") {
		t.Fatalf("the Tasks tab does not show the full command: %q", tt.Texts())
	}
}

// TestBackgroundTaskStripFoldsToTitleAndListsTasks keeps the strip above the
// composer folded to its title and count: clicking it lists every task, and
// the header's fold button puts the pill back.
func TestBackgroundTaskStripFoldsToTitleAndListsTasks(t *testing.T) {
	a, tt, _ := tasksWindow(t)
	a.panel.Set(false)
	a.taskMu.Lock()
	a.taskSeq = 2
	a.taskList = append(a.taskList, &bgTask{
		id: 2, title: "dev server", command: "go run ./cmd/dev", started: time.Now(),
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

// TestTasksTabDismissesFinishedTask takes a finished task off the strip and
// the Tasks tab.
func TestTasksTabDismissesFinishedTask(t *testing.T) {
	a, tt, _ := tasksWindow(t)
	a.taskMu.Lock()
	a.taskList[0].done = true
	a.taskList[0].doneAt = time.Now()
	a.taskMu.Unlock()
	a.syncTasks()
	tt.Frame()
	if _, ok := tt.Find("Dismiss background task: slow job"); !ok {
		t.Fatalf("the Tasks tab has no dismiss button: %q", tt.Texts())
	}
	if err := tt.Click("Dismiss background task: slow job"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(a.bgTasks.Peek()) != 0 {
		t.Fatalf("the dismissed task stayed: %+v", a.bgTasks.Peek())
	}
	if !tt.HasText("No background tasks") {
		t.Fatalf("the Tasks tab does not say it is empty: %q", tt.Texts())
	}
}
