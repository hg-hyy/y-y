package app

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"yy/internal/runtime"
)

// TestStoppedRunCardHasRetryButton covers the error card of a stopped run:
// its Retry button sits at the right, and pressing it continues the same
// turn instead of restarting it as a new one.
func TestStoppedRunCardHasRetryButton(t *testing.T) {
	isolateHome(t)
	fm, baseURL := newFakeModel(t,
		modelTurn{status: 404, errBody: `{"error":{"message":"model not found"}}`},
		modelTurn{text: "recovered answer"},
	)
	a := newTestApp(t, config{BaseURL: baseURL, APIKey: "test", Model: "m", Theme: "dark", Approval: "auto"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()

	sendPrompt(t, tt, "retry me")
	waitIdle(t, tt, a)
	turns := a.turns.Peek()
	if len(turns) != 2 || turns[1].err.Peek() == "" {
		t.Fatalf("wanted a stopped reply, got %d turns with err %q", len(turns), turns[1].err.Peek())
	}
	stopped := turns[1]
	if !tt.HasText(tr("The run stopped", "运行已停止")) {
		t.Fatalf("the stopped card is missing: %q", tt.Texts())
	}
	label := tr("Retry", "重试")
	if err := tt.Click(label); err != nil {
		t.Fatalf("click %q: %v", label, err)
	}
	deadline := time.Now().Add(15 * time.Second)
	for {
		tt.Frame()
		turns = a.turns.Peek()
		if len(turns) == 2 && turns[1].done.Peek() && turns[1].err.Peek() == "" &&
			strings.Contains(turns[1].text.Peek(), "recovered answer") && !a.busy.Peek() {
			break
		}
		if time.Now().After(deadline) {
			last := ""
			if len(turns) > 1 {
				last = turns[1].text.Peek()
			}
			t.Fatalf("the retry did not run: turns=%d err=%q text=%q", len(turns), turns[len(turns)-1].err.Peek(), last)
		}
		time.Sleep(10 * time.Millisecond)
	}
	tt.Frame()
	if got := fm.requests(); got != 2 {
		t.Fatalf("model requests = %d, want 2 (one failed, one retried)", got)
	}
	if turns[1] != stopped {
		t.Fatalf("the retry replaced the stopped turn instead of continuing it")
	}
	if got := strings.Join(userTextsOf(fm.bodyAt(1)), "\n"); !strings.Contains(got, "retry me") {
		t.Fatalf("the retry lost the kept prompt: %q", got)
	}
	if got := strings.Join(userTextsOf(fm.bodyAt(1)), "\n"); !strings.Contains(got, tr("Please continue the task from where it stopped.", "请从这里继续完成任务。")) {
		t.Fatalf("the retry did not ask to continue: %q", got)
	}
	if tt.HasText(tr("The run stopped", "运行已停止")) {
		t.Fatalf("the stopped card stayed after the retry: %q", tt.Texts())
	}
	if !tt.HasText("recovered answer") {
		t.Fatalf("the retried answer is not shown: %q", tt.Texts())
	}
}

// TestRetryKeepsCompletedSteps checks that a run failing part way through a
// task keeps the tool calls it already completed when Retry is pressed: the
// same turn continues with its steps intact, and the next request carries
// the completed tool result and the recovery note instead of starting over.
func TestRetryKeepsCompletedSteps(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	args, _ := json.Marshal(map[string]string{"command": "echo kept-progress"})
	fm, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "c1", name: "bash", args: string(args)}},
		modelTurn{status: 400, errBody: `{"error":{"message":"boom"}}`},
		modelTurn{text: "finished the task"},
	)
	yes := true
	a, tt := appInProject(t, dir, baseURL, &yes, nil)
	sendPrompt(t, tt, "do the work")
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		if turns := a.turns.Peek(); len(turns) >= 2 && turns[1].done.Peek() && turns[1].err.Peek() != "" {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	turns := a.turns.Peek()
	if len(turns) != 2 || turns[1].err.Peek() == "" {
		t.Fatalf("wanted a failed reply, got %d turns", len(turns))
	}
	stopped := turns[1]
	steps := stopped.steps.Peek()
	if len(steps) != 1 || steps[0].callID != "c1" || !steps[0].done.Peek() {
		t.Fatalf("the failed turn's completed step is missing: %d steps", len(steps))
	}
	kept, _ := json.Marshal(a.cur.store.ItemsCopy())
	if !strings.Contains(string(kept), "kept-progress") || !strings.Contains(string(kept), runtime.FailedTurnNote) {
		t.Fatalf("the failed turn's transcript was not kept: %s", kept)
	}
	label := tr("Retry", "重试")
	if err := tt.Click(label); err != nil {
		t.Fatalf("click %q: %v", label, err)
	}
	deadline = time.Now().Add(15 * time.Second)
	for {
		tt.Frame()
		turns = a.turns.Peek()
		if len(turns) == 2 && turns[1].done.Peek() && turns[1].err.Peek() == "" && !a.busy.Peek() {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the retry did not finish: %d turns", len(turns))
		}
		time.Sleep(10 * time.Millisecond)
	}
	tt.Frame()
	if turns[1] != stopped {
		t.Fatalf("the retry discarded the stopped turn and started a new one")
	}
	if got := stopped.steps.Peek(); len(got) != 1 || got[0].callID != "c1" {
		t.Fatalf("the retry dropped the completed steps: %d steps", len(got))
	}
	if got := fm.requests(); got != 3 {
		t.Fatalf("model requests = %d, want 3 (tool call, failed request, retry)", got)
	}
	body, _ := json.Marshal(fm.bodyAt(2))
	for _, want := range []string{"kept-progress", "do the work", "- bash c1 (ok)", "Continue the work from where it stopped."} {
		if !strings.Contains(string(body), want) {
			t.Fatalf("the retry request lacks %q: %s", want, body)
		}
	}
	if !strings.Contains(stopped.text.Peek(), "finished the task") {
		t.Fatalf("the retried answer is not shown: %q", stopped.text.Peek())
	}
	if tt.HasText(tr("The run stopped", "运行已停止")) {
		t.Fatalf("the stopped card stayed after the retry: %q", tt.Texts())
	}
}
