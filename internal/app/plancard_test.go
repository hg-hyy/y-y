package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// planAnswer is a plan-mode reply with a concrete diff block.
const planAnswer = "## Steps\n\n1. Read note.txt\n2. Change the first line\n3. Run the tests\n\n" +
	"```diff\n--- a/note.txt\n+++ b/note.txt\n-old\n+new\n```\n"

// TestPlanDiffReadsTheProposedChange checks a fenced diff block becomes the
// card's inline diff, lines past the limit are counted, and other fenced
// blocks are ignored.
func TestPlanDiffReadsTheProposedChange(t *testing.T) {
	lines, more := planDiff(planAnswer)
	if len(lines) != 4 || more != 0 {
		t.Fatalf("diff lines = %d more %d (%+v), want 4 and 0", len(lines), more, lines)
	}
	if lines[0].Op != "·" || lines[1].Op != "·" || lines[2].Op != "-" || lines[2].Text != "old" ||
		lines[3].Op != "+" || lines[3].Text != "new" {
		t.Fatalf("diff lines = %+v", lines)
	}
	if got, _ := planDiff("text\n```go\n-old\n+new\n```\n"); len(got) != 0 {
		t.Fatalf("a go block was read as a diff: %+v", got)
	}
	long := "```diff\n"
	for i := 0; i < planDiffMaxLines+3; i++ {
		long += "+line\n"
	}
	long += "```\n"
	lines, more = planDiff(long)
	if len(lines) != planDiffMaxLines || more != 3 {
		t.Fatalf("long diff = %d lines, more %d, want %d and 3", len(lines), more, planDiffMaxLines)
	}
}

// TestPlanTurnSavesPlanFileAndShowsCard checks a plan-mode reply is written
// under .yy/plans of the chat workspace and shown as a card with the
// proposed diff and the approve and keep buttons.
func TestPlanTurnSavesPlanFileAndShowsCard(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "note.txt"), []byte("old\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	fm, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call-1", name: "read_file", args: `{"path":"note.txt"}`}},
		modelTurn{text: planAnswer},
	)
	trusted := true
	a, tt := appInProject(t, dir, baseURL, &trusted, nil)
	sendPrompt(t, tt, "/plan on")
	sendPrompt(t, tt, "make a plan for note.txt")
	waitTurnDone(t, tt, a, 4)

	turns := a.turns.Peek()
	reply := turns[3]
	if reply.plan == nil {
		t.Fatalf("the plan-mode reply has no plan card: %q", tt.Texts())
	}
	p := reply.plan
	if !strings.HasPrefix(p.path, filepath.Join(dir, ".yy", "plans")) || filepath.Ext(p.path) != ".md" {
		t.Fatalf("plan file = %q, want a .md under the chat workspace .yy/plans", p.path)
	}
	data, err := os.ReadFile(p.path)
	if err != nil {
		t.Fatalf("plan file was not written: %v", err)
	}
	if !strings.Contains(string(data), "## Steps") || !strings.Contains(string(data), "+new") {
		t.Fatalf("plan file = %q, want the plan text", data)
	}
	if p.state.Peek() != planPending || len(p.diff) == 0 {
		t.Fatalf("plan note = %+v", p)
	}
	if !tt.HasText("Plan ready") || !tt.HasText("Approve and run") || !tt.HasText("Keep planning") {
		t.Fatalf("the plan card is not shown: %q", tt.Texts())
	}
	if !tt.HasText("+ new") || !tt.HasText("- old") {
		t.Fatalf("the inline diff is not shown: %q", tt.Texts())
	}
	if fm.requests() != 2 {
		t.Fatalf("model requests = %d, want 2", fm.requests())
	}
}

// TestApprovePlanRunsItWithFullTools checks approving the card leaves plan
// mode, restores the write tools and starts a turn that carries the plan
// out, naming the plan file.
func TestApprovePlanRunsItWithFullTools(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "note.txt"), []byte("old\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	fm, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call-1", name: "read_file", args: `{"path":"note.txt"}`}},
		modelTurn{text: planAnswer},
		modelTurn{call: &modelCall{id: "call-2", name: "write_file", args: `{"path":"note.txt","content":"new\n"}`}},
		modelTurn{text: "all done"},
	)
	trusted := true
	a, tt := appInProject(t, dir, baseURL, &trusted, nil)
	sendPrompt(t, tt, "/plan on")
	sendPrompt(t, tt, "make a plan for note.txt")
	waitTurnDone(t, tt, a, 4)
	plan := a.turns.Peek()[3].plan
	if plan == nil || !a.planOn() {
		t.Fatalf("no plan card or plan mode is off: %q", tt.Texts())
	}
	if toolNamesIn(fm.bodyAt(1))["write_file"] {
		t.Fatal("the plan-mode request already offered write_file")
	}

	tt.Resize(1120, 1600)
	tt.Frame()
	if err := tt.Click("Approve and run"); err != nil {
		t.Fatalf("the approve button is not clickable: %v", err)
	}
	tt.Frame()
	if a.planOn() {
		t.Fatal("plan mode stayed on after approving the plan")
	}
	if plan.state.Peek() != planApproved {
		t.Fatalf("plan state = %q, want approved", plan.state.Peek())
	}
	waitTurnDone(t, tt, a, 6)
	if !tt.HasText("Approved: plan mode is off") {
		t.Fatalf("the card does not show the approved state: %q", tt.Texts())
	}
	exec := fm.bodyAt(2)
	if exec == nil {
		t.Fatal("the approved plan did not start a run")
	}
	names := toolNamesIn(exec)
	if !names["write_file"] || !names["bash"] || !names["read_file"] {
		t.Fatalf("the approved run lacks the normal tools: %v", names)
	}
	texts := userTextsOf(exec)
	if len(texts) == 0 || !strings.Contains(texts[len(texts)-1], plan.path) {
		t.Fatalf("the approved prompt does not name the plan file %q: %q", plan.path, texts)
	}
	got, err := os.ReadFile(filepath.Join(dir, "note.txt"))
	if err != nil || string(got) != "new\n" {
		t.Fatalf("note.txt = %q, err %v, want the approved change", got, err)
	}
	if joined := strings.Join(fm.lastToolResults(), "\n"); !strings.Contains(joined, "Wrote") {
		t.Fatalf("tool results = %q, want the write to have run", joined)
	}
}

// TestKeepPlanningKeepsPlanMode checks keeping the plan hides the approve
// button, stays in plan mode and starts no run.
func TestKeepPlanningKeepsPlanMode(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	fm, baseURL := newFakeModel(t, modelTurn{text: planAnswer})
	trusted := true
	a, tt := appInProject(t, dir, baseURL, &trusted, nil)
	sendPrompt(t, tt, "/plan on")
	sendPrompt(t, tt, "make a plan")
	waitTurnDone(t, tt, a, 4)
	plan := a.turns.Peek()[3].plan
	if plan == nil {
		t.Fatalf("no plan card: %q", tt.Texts())
	}
	before := len(a.turns.Peek())
	tt.Resize(1120, 1600)
	tt.Frame()
	if err := tt.Click("Keep planning"); err != nil {
		t.Fatalf("the keep button is not clickable: %v", err)
	}
	tt.Frame()
	if plan.state.Peek() != planDismissed {
		t.Fatalf("plan state = %q, want dismissed", plan.state.Peek())
	}
	if !a.planOn() {
		t.Fatal("plan mode turned off when the plan was kept")
	}
	if tt.HasText("Approve and run") {
		t.Fatalf("the approve button is still shown: %q", tt.Texts())
	}
	if !tt.HasText("Kept for later") {
		t.Fatalf("the kept state is not shown: %q", tt.Texts())
	}
	if len(a.turns.Peek()) != before || fm.requests() != 1 {
		t.Fatalf("keeping the plan started a run: turns %d -> %d, requests %d", before, len(a.turns.Peek()), fm.requests())
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && !tt.HasText("Plan kept") {
		tt.Frame()
		time.Sleep(10 * time.Millisecond)
	}
	if !tt.HasText("Plan kept") {
		t.Fatalf("no toast that the plan was kept: %q", tt.Texts())
	}
}
