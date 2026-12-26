package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"yy/internal/approval"
)

// TestApprovalDialogShowsImpactAndScopes checks the approval dialog leads
// with what the call will do — create or overwrite, the file and where it
// lands — then the authorization choices, with the allow button naming the
// reach of the chosen one.
func TestApprovalDialogShowsImpactAndScopes(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	args, _ := json.Marshal(map[string]string{"path": "guide.md", "content": "hello"})
	_, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call-1", name: "write_file", args: string(args)}},
		modelTurn{text: "done"},
	)
	a, tt := appInProject(t, dir, baseURL, boolPtr(true), func(c *config) { c.Approval = "ask" })
	sendPrompt(t, tt, "write the guide")
	waitDialog(t, tt, a)

	for _, want := range []string{
		"yy approval",
		"Allow this tool call?",
		"Create file: guide.md",
		"Saves to: ",
		"write_file · Mode: Ask",
		"Medium risk",
		"Confirmed first; matching calls can skip this session.",
		"Approval mode asks before this kind of call.",
		"Authorization",
		"Only this once",
		"Runs this one call only.",
		"Don't ask again (this session)",
		"Matching calls run without asking again for the rest of this session.",
		"Remembers: write_file guide.md",
		"Recommended",
		"More options",
	} {
		if !tt.HasText(want) {
			t.Errorf("the dialog does not show %q: %q", want, tt.Texts())
		}
	}
	if !tt.HasText(dir) {
		t.Errorf("the dialog does not show the folder %q: %q", dir, tt.Texts())
	}
	// The operation headline comes before the tool name, not the other way.
	head, ok := tt.Find("Create file: guide.md")
	if !ok {
		t.Fatal("no operation headline")
	}
	meta, ok := tt.Find("write_file · Mode: Ask")
	if !ok {
		t.Fatal("no tool/mode line")
	}
	if head.Y >= meta.Y {
		t.Fatalf("the operation at %v is not above the tool line at %v", head.Y, meta.Y)
	}

	// A medium-risk call opens with "don't ask again" already checked, so the
	// primary button allows and remembers the call for the session, and the
	// Recommended badge marks that suggested answer.
	if !tt.Checked("Don't ask again (this session)") {
		t.Fatal("a medium-risk call did not check \"don't ask again\" by default")
	}
	if !recommendedOn(tt, "Don't ask again (this session)") {
		t.Fatalf("the suggested session scope carries no Recommended badge: %q", tt.Texts())
	}
	if _, ok := tt.Find("Allow and remember"); !ok {
		t.Fatalf("the medium-risk default did not offer Allow and remember: %q", tt.Texts())
	}
	// The persistent choice is not a radio or the primary button: it lives
	// in the options menu drawn in the window, with the rule it would add.
	if err := tt.Click("More approval options"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("Always allow calls like this") {
		t.Fatalf("the options menu lacks the always-allow item: %q", tt.Texts())
	}
	if !tt.HasText("Adds a path rule for writing") || !tt.HasText("in Settings > Security.") {
		t.Fatalf("the always-allow item does not name the rule it adds: %q", tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if tt.HasText("Always allow calls like this") {
		t.Fatalf("Escape did not close the options menu: %q", tt.Texts())
	}
	// The primary button follows the chosen authorization. The Recommended
	// badge marks the suggested answer, which stays where the dialog put it
	// when the person picks the other choice.
	if err := tt.Click("Only this once"); err != nil {
		t.Fatal(err)
	}
	if _, ok := tt.Find("Allow"); !ok {
		t.Fatalf("choosing once did not offer Allow: %q", tt.Texts())
	}
	if !tt.Checked("Only this once") {
		t.Fatal("the once choice did not check")
	}
	if !recommendedOn(tt, "Don't ask again (this session)") || recommendedOn(tt, "Only this once") {
		t.Fatalf("the Recommended badge did not stay on the suggested scope: %q", tt.Texts())
	}
	if err := tt.Click("Don't ask again (this session)"); err != nil {
		t.Fatal(err)
	}
	if !tt.Checked("Don't ask again (this session)") {
		t.Fatal("the remember choice did not check")
	}
	if _, ok := tt.Find("Allow and remember"); !ok {
		t.Fatalf("choosing the session scope left the button as Allow: %q", tt.Texts())
	}
	if err := tt.Click("Only this once"); err != nil {
		t.Fatal(err)
	}
	if _, ok := tt.Find("Allow"); !ok {
		t.Fatalf("choosing once did not offer Allow: %q", tt.Texts())
	}
	if err := tt.Click("Deny"); err != nil {
		t.Fatal(err)
	}
	waitTurnDone(t, tt, a, 2)
}

// recommendedOn reports whether the Recommended badge sits inside the option
// row named label.
func recommendedOn(tt *ui.Tester, label string) bool {
	badge, ok := tt.Find("Recommended")
	if !ok {
		return false
	}
	opt, ok := tt.Find(label)
	if !ok {
		return false
	}
	return badge.Y >= opt.Y-1 && badge.Y <= opt.Y+opt.H+1 && badge.X >= opt.X-1
}

// TestApprovalDialogShowsOverwrite checks a write to an existing file is
// named an overwrite and shows the path it replaces, not a create.
func TestApprovalDialogShowsOverwrite(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	existing := filepath.Join(dir, "old.txt")
	if err := os.WriteFile(existing, []byte("keep me"), 0o600); err != nil {
		t.Fatal(err)
	}
	args, _ := json.Marshal(map[string]string{"path": "old.txt", "content": "new"})
	_, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call-1", name: "write_file", args: string(args)}},
		modelTurn{text: "done"},
	)
	a, tt := appInProject(t, dir, baseURL, boolPtr(true), func(c *config) { c.Approval = "ask" })
	sendPrompt(t, tt, "overwrite old.txt")
	waitDialog(t, tt, a)

	if !tt.HasText("Overwrite file: old.txt") {
		t.Fatalf("the dialog does not say the write overwrites: %q", tt.Texts())
	}
	if tt.HasText("Create file:") {
		t.Fatalf("an overwrite is shown as a create: %q", tt.Texts())
	}
	if !tt.HasText("Replaces the existing file at ") || !tt.HasText(existing) {
		t.Fatalf("the dialog does not show the replaced path %q: %q", existing, tt.Texts())
	}
	if err := tt.Click("Deny"); err != nil {
		t.Fatal(err)
	}
	waitTurnDone(t, tt, a, 2)
	if data, _ := os.ReadFile(existing); !strings.Contains(string(data), "keep me") {
		t.Fatalf("a denied overwrite changed the file: %q", data)
	}
}

// TestApprovalDialogShowsCommand checks a shell call leads with the command
// and its working folder, and offers no file wording.
func TestApprovalDialogShowsCommand(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	args, _ := json.Marshal(map[string]string{"command": "echo hello"})
	_, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call-1", name: "bash", args: string(args)}},
		modelTurn{text: "done"},
	)
	a, tt := appInProject(t, dir, baseURL, boolPtr(true), func(c *config) { c.Approval = "ask" })
	sendPrompt(t, tt, "run echo")
	waitDialog(t, tt, a)

	if !tt.HasText("Run command") || !tt.HasText("echo hello") {
		t.Fatalf("the dialog does not lead with the command: %q", tt.Texts())
	}
	if !tt.HasText("Working folder: ") || !tt.HasText(dir) {
		t.Fatalf("the dialog does not show the working folder: %q", tt.Texts())
	}
	if err := tt.Click("Deny"); err != nil {
		t.Fatal(err)
	}
	waitTurnDone(t, tt, a, 2)
}

// TestApprovalDialogShowsWholeCommand checks a long or multi-line shell call
// shows its whole command in the dialog instead of a clipped excerpt, and a
// PowerShell variable or closing brace is not previewed as a delete target.
func TestApprovalDialogShowsWholeCommand(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	script := "cd /work/dl; Add-Type -AssemblyName System.IO.Compression.FileSystem\n" +
		"$dest = Join-Path (Get-Location) \"minitool-zip-builder\"\n" +
		"if (Test-Path $dest) { Remove-Item -Recurse -Force $dest }\n" +
		"Write-Output \"zip the downloaded folder and keep every part of the command visible in the card, " +
		"including the tail that a clipped one-line excerpt would cut off\"\n"
	if len(script) <= 300 {
		t.Fatalf("test script is %d bytes, want longer than the impact summary keeps", len(script))
	}
	args, _ := json.Marshal(map[string]string{"command": script})
	_, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call-1", name: "bash", args: string(args)}},
		modelTurn{text: "done"},
	)
	a, tt := appInProject(t, dir, baseURL, boolPtr(true), func(c *config) { c.Approval = "ask" })
	sendPrompt(t, tt, "run the script")
	waitDialog(t, tt, a)

	if want := approvalCommand("bash", string(args)); !tt.HasExactText(want) {
		t.Fatalf("the dialog does not show the whole command %q: %q", want, tt.Texts())
	}
	for _, unwanted := range []string{"- $dest", "- }", "…"} {
		if tt.HasText(unwanted) {
			t.Errorf("the dialog shows %q: %q", unwanted, tt.Texts())
		}
	}
	if err := tt.Click("Deny"); err != nil {
		t.Fatal(err)
	}
	waitTurnDone(t, tt, a, 2)
}

// TestApprovalDialogNoChoicesWhenNotRememberable checks a call that can be
// neither remembered nor always allowed shows no authorization section.
func TestApprovalDialogNoChoicesWhenNotRememberable(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	args, _ := json.Marshal(map[string]string{
		"command": `powershell -Command "[System.Windows.Forms.SendKeys]::SendWait('hello')"`,
	})
	_, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call-1", name: "bash", args: string(args)}},
		modelTurn{text: "done"},
	)
	a, tt := appInProject(t, dir, baseURL, boolPtr(true), func(c *config) { c.Approval = "auto" })
	sendPrompt(t, tt, "type hello")
	waitDialog(t, tt, a)

	for _, unwanted := range []string{"Authorization", "Remember for this session", "More approval options", "Always allow calls like this"} {
		if tt.HasText(unwanted) {
			t.Errorf("a call with no choices shows %q: %q", unwanted, tt.Texts())
		}
	}
	if err := tt.Click("Deny"); err != nil {
		t.Fatal(err)
	}
	waitTurnDone(t, tt, a, 2)
}

// TestApprovalDialogSurvivesOutsideClick checks a click on the window outside
// the approval dialog does not cancel or deny the call: the dialog stays as
// it was until Deny, Allow or Escape answers it.
func TestApprovalDialogSurvivesOutsideClick(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	args, _ := json.Marshal(map[string]string{"path": "a.txt", "content": "hi"})
	_, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call-1", name: "write_file", args: string(args)}},
		modelTurn{text: "done"},
	)
	a, tt := appInProject(t, dir, baseURL, boolPtr(true), func(c *config) { c.Approval = "ask" })
	sendPrompt(t, tt, "write a.txt")
	waitDialog(t, tt, a)

	tt.ClickAt(ui.Point{X: 20, Y: 20})
	tt.Frame()
	if !a.askOpen.Peek() {
		t.Fatalf("a click outside closed the approval dialog: %q", tt.Texts())
	}
	if recs := a.approvals.Peek(); len(recs) != 0 {
		t.Fatalf("a click outside recorded an answer: %+v", recs)
	}
	if _, err := os.Stat(filepath.Join(dir, "a.txt")); err == nil {
		t.Fatal("the write ran without an answer")
	}

	// Escape dismisses the dialog without a denial. Wait out the quiet
	// window first: a stray Escape right after opening is ignored on purpose.
	waitQuiet(t, tt, a)
	tt.Key(0, ui.KeyEscape)
	waitTurnDone(t, tt, a, 2)
	if a.askOpen.Peek() {
		t.Fatal("Escape did not close the approval dialog")
	}
	recs := a.approvals.Peek()
	if len(recs) != 1 || recs[0].Decision != approvalDecisionCancelled {
		t.Fatalf("approval log = %+v, want one cancelled record", recs)
	}
	if _, err := os.Stat(filepath.Join(dir, "a.txt")); err == nil {
		t.Fatal("the dismissed write ran")
	}
}

// TestApprovalDialogSwitchesMode checks the approval dialog can change the
// approval mode while a call waits: the composer menu sits behind the dialog's
// backdrop, so without this a person stuck in ask could not switch mid-chat.
// Picking another mode applies at once, keeps the dialog open for the call at
// hand, and logs the answer under the new mode.
func TestApprovalDialogSwitchesMode(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	first, _ := json.Marshal(map[string]string{"path": "a.txt", "content": "one"})
	second, _ := json.Marshal(map[string]string{"path": "b.txt", "content": "two"})
	third, _ := json.Marshal(map[string]string{"path": "c.txt", "content": "three"})
	fm, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call-1", name: "write_file", args: string(first)}},
		modelTurn{text: "done one"},
		modelTurn{call: &modelCall{id: "call-2", name: "write_file", args: string(second)}},
		modelTurn{text: "done two"},
		modelTurn{call: &modelCall{id: "call-3", name: "write_file", args: string(third)}},
		modelTurn{text: "done three"},
	)
	a, tt := appInProject(t, dir, baseURL, boolPtr(true), func(c *config) {
		c.Approval = "ask"
		c.Sandbox = "workspace_write"
	})

	// In ask the call opens the dialog; the mode row offers all three modes.
	sendPrompt(t, tt, "one")
	waitDialog(t, tt, a)
	for _, want := range []string{"Approval mode", "Auto", "Ask", "Unsafe", "write_file · Mode: Ask"} {
		if !tt.HasText(want) {
			t.Fatalf("the dialog does not show %q: %q", want, tt.Texts())
		}
	}

	// Switching to auto inside the dialog applies at once and leaves the call
	// at hand waiting for its answer.
	if err := tt.Click("Auto"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.mode() != approval.Auto {
		t.Fatalf("mode after picking Auto in the dialog = %v, want auto", a.mode())
	}
	if !a.askOpen.Peek() {
		t.Fatal("picking a mode answered the dialog")
	}
	if !tt.HasText("write_file · Mode: Auto") {
		t.Fatalf("the dialog meta line did not follow the switch: %q", tt.Texts())
	}
	if _, err := os.Stat(filepath.Join(dir, "a.txt")); err == nil {
		t.Fatal("the pending write ran before it was answered")
	}
	if err := tt.Click("Deny"); err != nil {
		t.Fatal(err)
	}
	waitTurnDone(t, tt, a, 2)
	if _, err := os.Stat(filepath.Join(dir, "a.txt")); err == nil {
		t.Fatal("the denied write ran")
	}

	// The next call runs without a dialog under the new mode.
	sendPrompt(t, tt, "two")
	waitTurnDone(t, tt, a, 4)
	if a.askOpen.Peek() {
		t.Fatalf("auto asked again after the dialog switch: %q", tt.Texts())
	}
	if _, err := os.Stat(filepath.Join(dir, "b.txt")); err != nil {
		t.Fatalf("b.txt was not written in auto: %v (tool results %q)", err, fm.lastToolResults())
	}

	// Back to ask from the composer menu (no dialog is open), then switch to
	// unsafe inside the next dialog: the answer is logged under unsafe.
	if err := tt.Click("Approval"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("Ask"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.mode() != approval.AskAll {
		t.Fatalf("mode after the composer menu picked Ask = %v", a.mode())
	}
	sendPrompt(t, tt, "three")
	waitDialog(t, tt, a)
	if err := tt.Click("Unsafe"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.mode() != approval.Unsafe {
		t.Fatalf("mode after picking Unsafe in the dialog = %v", a.mode())
	}
	if err := tt.Click("Only this once"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("Allow"); err != nil {
		t.Fatal(err)
	}
	waitTurnDone(t, tt, a, 6)
	if _, err := os.Stat(filepath.Join(dir, "c.txt")); err != nil {
		t.Fatalf("c.txt was not written after allowing it: %v", err)
	}
	recs := a.approvals.Peek()
	if len(recs) == 0 || recs[0].Tool != "write_file" || recs[0].Decision != approvalDecisionAllowed {
		t.Fatalf("approval log = %+v, want the allowed write_file first", recs)
	}
	if recs[0].Mode != "Unsafe" {
		t.Fatalf("approval record mode = %q, want Unsafe after the switch inside the dialog", recs[0].Mode)
	}
}

// TestApprovalRiskTiers checks the two tiers the dialog shows: a medium-risk
// call opens with "don't ask again" checked for the session, while a
// high-risk call opens at "only this once" and says it is confirmed every
// time.
func TestApprovalRiskTiers(t *testing.T) {
	t.Run("medium", func(t *testing.T) {
		isolateProfile(t)
		dir := t.TempDir()
		args, _ := json.Marshal(map[string]string{"path": "note.txt", "content": "hi"})
		_, baseURL := newFakeModel(t,
			modelTurn{call: &modelCall{id: "call-1", name: "write_file", args: string(args)}},
			modelTurn{text: "done"},
		)
		a, tt := appInProject(t, dir, baseURL, boolPtr(true), func(c *config) { c.Approval = "ask" })
		sendPrompt(t, tt, "write the note")
		waitDialog(t, tt, a)
		if !tt.HasText("Medium risk") || !tt.HasText("Confirmed first; matching calls can skip this session.") {
			t.Fatalf("a medium-risk call shows no medium pill: %q", tt.Texts())
		}
		if tt.HasText("High risk") {
			t.Fatalf("a medium-risk call shows the high-risk pill: %q", tt.Texts())
		}
		if !tt.Checked("Don't ask again (this session)") {
			t.Fatal("a medium-risk call did not check \"don't ask again\" by default")
		}
		if !recommendedOn(tt, "Don't ask again (this session)") {
			t.Fatalf("a medium-risk call did not mark the session scope Recommended: %q", tt.Texts())
		}
		if _, ok := tt.Find("Allow and remember"); !ok {
			t.Fatalf("a medium-risk call did not offer Allow and remember: %q", tt.Texts())
		}
		if err := tt.Click("Deny"); err != nil {
			t.Fatal(err)
		}
		waitTurnDone(t, tt, a, 2)
	})

	t.Run("high", func(t *testing.T) {
		isolateProfile(t)
		dir := t.TempDir()
		args, _ := json.Marshal(map[string]string{"command": "git push --force origin main"})
		_, baseURL := newFakeModel(t,
			modelTurn{call: &modelCall{id: "call-1", name: "bash", args: string(args)}},
			modelTurn{text: "done"},
		)
		a, tt := appInProject(t, dir, baseURL, boolPtr(true), func(c *config) { c.Approval = "ask" })
		sendPrompt(t, tt, "push the branch")
		waitDialog(t, tt, a)
		if !tt.HasText("High risk") || !tt.HasText("Confirmed every time. Can change files or run code outside the workspace.") {
			t.Fatalf("a high-risk call shows no high-risk pill: %q", tt.Texts())
		}
		if tt.HasText("Medium risk") {
			t.Fatalf("a high-risk call shows the medium-risk pill: %q", tt.Texts())
		}
		if tt.HasText("Don't ask again (this session)") || tt.HasText("Remember for this session") {
			t.Fatalf("a high-risk call offered \"don't ask again\": %q", tt.Texts())
		}
		if tt.HasText("More approval options") || tt.HasText("Always allow calls like this") {
			t.Fatalf("a high-risk call offered a persistent rule: %q", tt.Texts())
		}
		if _, ok := tt.Find("Allow"); !ok {
			t.Fatalf("a high-risk call did not offer Allow: %q", tt.Texts())
		}
		if err := tt.Click("Deny"); err != nil {
			t.Fatal(err)
		}
		waitTurnDone(t, tt, a, 2)
	})
}
