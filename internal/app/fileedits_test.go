package app

import (
	"fmt"
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestFileChangeStepsHiddenWhenOff checks the file-change switch: on by
// default every step counts and shows; off drops write_file and edit_file
// steps from the list and the step count while other steps stay.
func TestFileChangeStepsHiddenWhenOff(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	seedConversation(a, false)
	reply := shortReply(a)
	reply.steps.Set(nil)
	reply.done.Set(true)
	a.addStep(reply, "call-1", "Wrote ", "notes.txt", "")
	a.setStepCall(reply, "call-1", "write_file", `{"path":"notes.txt","content":"a\nb\n"}`)
	a.addStep(reply, "call-2", "Ran ", "ls", "")
	a.setStepCall(reply, "call-2", "bash", `{"command":"ls"}`)
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()
	fileStep, other := reply.steps.Peek()[0], reply.steps.Peek()[1]
	if !a.showFileEdits() || !fileStep.detail.Peek().HasFile {
		t.Fatalf("default state: show=%v hasFile=%v", a.showFileEdits(), fileStep.detail.Peek().HasFile)
	}
	if got := len(a.visibleSteps(reply)); got != 2 {
		t.Fatalf("default visible steps = %d, want 2", got)
	}
	if got := a.foldableSteps(reply); got != 2 {
		t.Fatalf("default foldable steps = %d, want 2", got)
	}
	if err := tt.Click(a.workedFor(reply, a.now.Get())); err != nil {
		t.Fatalf("open the steps: %v", err)
	}
	tt.Frame()
	if _, ok := tt.Find("Wrote notes.txt"); !ok {
		t.Fatalf("the default step list lacks the file step: %q", tt.Texts())
	}
	if _, ok := tt.Find("Ran ls"); !ok {
		t.Fatalf("the default step list lacks the bash step: %q", tt.Texts())
	}
	a.prefsUI().showFileEdits.Set(false)
	tt.Frame()
	if got := len(a.visibleSteps(reply)); got != 1 || a.visibleSteps(reply)[0] != other {
		t.Fatalf("the switch left %d visible steps, want only the non-file step", got)
	}
	if got := a.foldableSteps(reply); got != 1 {
		t.Fatalf("foldable steps with file changes off = %d, want 1", got)
	}
	if !a.stepHidden(fileStep) || a.stepHidden(other) {
		t.Fatalf("step hidden state: file=%v other=%v", a.stepHidden(fileStep), a.stepHidden(other))
	}
	if a.stepFolded(fileStep, true, false) {
		t.Fatal("a hidden step was counted as folded")
	}
	if got, want := a.workedFor(reply, a.now.Get()), fmt.Sprintf(tr("Completed in %s · %d steps", "已完成 %s · %d 步"), formatSpan(reply.finishedAt.Sub(reply.began)), 1); got != want {
		t.Fatalf("workedFor with file changes off = %q, want %q", got, want)
	}
	if _, ok := tt.Find("Wrote notes.txt"); ok {
		t.Fatalf("the hidden file step still shows: %q", tt.Texts())
	}
	if _, ok := tt.Find("Ran ls"); !ok {
		t.Fatalf("the other step disappeared too: %q", tt.Texts())
	}
}

// TestPreferenceSwitchesSave checks the follow-up and file-change switches
// of the General page write their fields to config.json on Save.
func TestPreferenceSwitchesSave(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()
	if err := tt.Click("Settings"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	clickInSettings(t, tt, "Suggest follow-ups")
	clickInSettings(t, tt, "Show file changes in steps")
	tt.Frame()
	if err := tt.Click("Save"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.cfg.FollowUps == nil || !*a.cfg.FollowUps {
		t.Fatalf("saved follow-ups = %v, want on", a.cfg.FollowUps)
	}
	if a.cfg.ShowFileEdits == nil || *a.cfg.ShowFileEdits {
		t.Fatalf("saved show file edits = %v, want off", a.cfg.ShowFileEdits)
	}
	cfg := loadConfig()
	if !cfg.followUpsOn() {
		t.Fatal("config.json follow-ups = off, want on")
	}
	if cfg.showFileEdits() {
		t.Fatal("config.json show file edits = on, want off")
	}
}
