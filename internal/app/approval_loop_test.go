package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"yy/internal/approval"
)

// TestApprovalReceiptSaysWhatWasDecided checks the one-line receipt left
// under a tool call: what was decided, how far an allow reaches, how long
// the dialog waited once that is a whole second, and the person's words for
// a denial with a reason. A dismissed or expired dialog leaves no line.
func TestApprovalReceiptSaysWhatWasDecided(t *testing.T) {
	long := strings.Repeat("长", 250)
	cases := []struct {
		name  string
		reply approval.Reply
		want  string
	}{
		{"allow once", approval.Reply{Answer: approval.AnswerAllow, Scope: approval.ScopeOnce}, "✓ Approved · only this once"},
		{"allow session", approval.Reply{Answer: approval.AnswerAllow, Scope: approval.ScopeSession, Waited: 3 * time.Second}, "✓ Approved · waited 3s · remembered for this session"},
		{"allow always", approval.Reply{Answer: approval.AnswerAllow, Scope: approval.ScopeAlways}, "✓ Approved · always allowed"},
		{"allow remote", approval.Reply{Answer: approval.AnswerAllow, Scope: approval.ScopeRemote}, "✓ Approved · answered on the phone"},
		{"sub-second wait is omitted", approval.Reply{Answer: approval.AnswerAllow, Scope: approval.ScopeOnce, Waited: 900 * time.Millisecond}, "✓ Approved · only this once"},
		{"deny", approval.Reply{Answer: approval.AnswerDeny}, "⊘ Denied"},
		{"deny with reason", approval.Reply{Answer: approval.AnswerDenyWithReason, Reason: "use the file tool\ninstead"}, "⊘ Denied · use the file tool instead"},
		{"deny with blank reason", approval.Reply{Answer: approval.AnswerDenyWithReason, Reason: "  "}, "⊘ Denied"},
		{"deny with a long reason", approval.Reply{Answer: approval.AnswerDenyWithReason, Reason: long}, "⊘ Denied · " + strings.Repeat("长", 200) + "…"},
		{"cancel", approval.Reply{Answer: approval.AnswerCancel}, ""},
		{"expire", approval.Reply{Answer: approval.AnswerExpire}, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := approvalReceipt(tc.reply); got != tc.want {
				t.Fatalf("approvalReceipt(%+v) = %q, want %q", tc.reply, got, tc.want)
			}
		})
	}
}

// TestBasisLineNamesTheThreeSources checks the line under the risk pill:
// a rule (with its own words when it has them), the approval mode, or the
// fallback for a call no rule recognized.
func TestBasisLineNamesTheThreeSources(t *testing.T) {
	cases := []struct {
		basis approval.Basis
		why   string
		want  string
	}{
		{approval.BasisRule, "  this command writes outside the workspace: C:\\w  ", "Flagged by a rule: this command writes outside the workspace: C:\\w"},
		{approval.BasisRule, "   ", "Flagged by a rule."},
		{approval.BasisMode, "ignored when the mode asks", "Approval mode asks before this kind of call."},
		{approval.BasisUnchecked, "", "No rule recognized this call, so yy asks first."},
	}
	for _, tc := range cases {
		if got := basisLine(tc.basis, tc.why); got != tc.want {
			t.Errorf("basisLine(%v, %q) = %q, want %q", tc.basis, tc.why, got, tc.want)
		}
	}
}

// approvalRun is one scripted tool call taken through the approval dialog:
// the app, the fake model, the project folder and the receipt left under
// the call's step.
type approvalRun struct {
	app  *app
	fm   *fakeModel
	dir  string
	note string
}

// runApprovalCall sends one scripted call through the real agent and the
// approval dialog, lets answer press the buttons, and waits for the turn
// to finish.
func runApprovalCall(t *testing.T, call modelCall, cfg func(*config), answer func(tt *ui.Tester, a *app)) approvalRun {
	t.Helper()
	isolateProfile(t)
	dir := t.TempDir()
	fm, baseURL := newFakeModel(t,
		modelTurn{call: &call},
		modelTurn{text: "all done"},
	)
	a, tt := appInProject(t, dir, baseURL, boolPtr(true), func(c *config) {
		c.Approval = "ask"
		if cfg != nil {
			cfg(c)
		}
	})
	sendPrompt(t, tt, "go ahead")
	waitDialog(t, tt, a)
	answer(tt, a)
	waitTurnDone(t, tt, a, 2)
	return approvalRun{app: a, fm: fm, dir: dir, note: lastStepNote(a)}
}

// lastStepNote is the second line under the last turn's first step.
func lastStepNote(a *app) string {
	turns := a.turns.Peek()
	if len(turns) == 0 {
		return ""
	}
	steps := turns[len(turns)-1].steps.Peek()
	if len(steps) == 0 {
		return ""
	}
	return steps[0].note.Peek()
}

// TestApprovalReceiptUnderStep checks the decision reaches the step under
// the tool call: an allow names how far it reaches, a denial names the
// person's words, and a dismissed dialog leaves no line.
func TestApprovalReceiptUnderStep(t *testing.T) {
	writeNote := func() modelCall {
		args, _ := json.Marshal(map[string]string{"path": "note.txt", "content": "hi"})
		return modelCall{id: "call-1", name: "write_file", args: string(args)}
	}

	t.Run("allow once", func(t *testing.T) {
		run := runApprovalCall(t, writeNote(), nil, func(tt *ui.Tester, _ *app) {
			if err := tt.Click("Only this once"); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			if err := tt.Click("Allow"); err != nil {
				t.Fatal(err)
			}
		})
		if !strings.Contains(run.note, "✓ Approved") || !strings.Contains(run.note, "only this once") {
			t.Fatalf("receipt under the step = %q, want an allow for this call only", run.note)
		}
	})

	t.Run("allow for the session", func(t *testing.T) {
		run := runApprovalCall(t, writeNote(), nil, func(tt *ui.Tester, _ *app) {
			if err := tt.Click("Allow and remember"); err != nil {
				t.Fatal(err)
			}
		})
		if !strings.Contains(run.note, "✓ Approved") || !strings.Contains(run.note, "remembered for this session") {
			t.Fatalf("receipt under the step = %q, want an allow remembered for the session", run.note)
		}
	})

	t.Run("always allowed", func(t *testing.T) {
		run := runApprovalCall(t, writeNote(), nil, func(tt *ui.Tester, _ *app) {
			if err := tt.Click("More approval options"); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			if err := tt.Click("Always allow calls like this"); err != nil {
				t.Fatal(err)
			}
		})
		if !strings.Contains(run.note, "✓ Approved") || !strings.Contains(run.note, "always allowed") {
			t.Fatalf("receipt under the step = %q, want an allow for later sessions", run.note)
		}
	})

	t.Run("deny", func(t *testing.T) {
		run := runApprovalCall(t, writeNote(), nil, func(tt *ui.Tester, _ *app) {
			if err := tt.Click("Deny"); err != nil {
				t.Fatal(err)
			}
		})
		if run.note != "⊘ Denied" {
			t.Fatalf("receipt under the step = %q, want a plain denial", run.note)
		}
	})

	t.Run("deny with a reason", func(t *testing.T) {
		call := writeNote()
		raw, _ := json.Marshal(map[string]string{"path": "keep.txt", "content": "hi"})
		call.args = string(raw)
		run := runApprovalCall(t, call, nil, func(tt *ui.Tester, _ *app) {
			if err := tt.Click("Deny with reason"); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			if !tt.HasText("Why deny?") {
				t.Fatalf("the reason box did not open: %q", tt.Texts())
			}
			if err := tt.Focus("Reason for denying"); err != nil {
				t.Fatal(err)
			}
			tt.Type("use the file tool instead")
			tt.Frame()
			if err := tt.Click("Submit deny reason"); err != nil {
				t.Fatal(err)
			}
		})
		if run.note != "⊘ Denied · use the file tool instead" {
			t.Fatalf("receipt under the step = %q, want the person's reason", run.note)
		}
		// The reason reaches the model with the refusal, the approval log,
		// and the file was not written.
		joined := strings.Join(run.fm.lastToolResults(), "\n")
		if want := approval.ReasonDenied + ": use the file tool instead"; !strings.Contains(joined, want) {
			t.Fatalf("tool result %q does not carry the reason %q", joined, want)
		}
		recs := run.app.approvals.Peek()
		if len(recs) != 1 || recs[0].Decision != approvalDecisionDenied || recs[0].Reason != "use the file tool instead" {
			t.Fatalf("approval log = %+v, want one denial with the reason", recs)
		}
		if _, err := os.Stat(filepath.Join(run.dir, "keep.txt")); err == nil {
			t.Fatal("the denied write ran")
		}
	})

	t.Run("deny with an empty reason is a plain denial", func(t *testing.T) {
		run := runApprovalCall(t, writeNote(), nil, func(tt *ui.Tester, _ *app) {
			if err := tt.Click("Deny with reason"); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			if err := tt.Click("Submit deny reason"); err != nil {
				t.Fatal(err)
			}
		})
		if run.note != "⊘ Denied" {
			t.Fatalf("receipt under the step = %q, want a plain denial", run.note)
		}
		recs := run.app.approvals.Peek()
		if len(recs) != 1 || recs[0].Decision != approvalDecisionDenied || recs[0].Reason != "" {
			t.Fatalf("approval log = %+v, want one plain denial", recs)
		}
	})

	t.Run("dismissed leaves no receipt", func(t *testing.T) {
		call := modelCall{id: "call-1", name: "fetch_url", args: `{"url":"http://127.0.0.1:1/x"}`}
		run := runApprovalCall(t, call, nil, func(tt *ui.Tester, a *app) {
			waitQuiet(t, tt, a)
			tt.Key(0, ui.KeyEscape)
		})
		if run.note != "" {
			t.Fatalf("a dismissed dialog left a receipt: %q", run.note)
		}
		recs := run.app.approvals.Peek()
		if len(recs) != 1 || recs[0].Decision != approvalDecisionCancelled {
			t.Fatalf("approval log = %+v, want one cancelled record", recs)
		}
	})
}

// TestApprovalDialogIgnoresStrayKeys checks the dialog ignores keys pressed
// right after it opens: Escape does not dismiss it and Enter does not
// answer it while the quiet window lasts, and no decision is recorded.
func TestApprovalDialogIgnoresStrayKeys(t *testing.T) {
	old := approvalQuietWindow
	t.Cleanup(func() { approvalQuietWindow = old })
	approvalQuietWindow = 5 * time.Second
	isolateProfile(t)
	_, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call-1", name: "fetch_url", args: `{"url":"http://127.0.0.1:1/x"}`}},
		modelTurn{text: "all done"},
	)
	a := newTestApp(t, config{BaseURL: baseURL, APIKey: "test", Model: "m", Theme: "dark", Approval: "ask"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()
	tt.Type("read it")
	if err := tt.Click("Send"); err != nil {
		t.Fatal(err)
	}
	waitDialog(t, tt, a)

	tt.Key(0, ui.KeyEscape)
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if !a.askOpen.Peek() {
		t.Fatalf("a stray key answered the dialog: %q", tt.Texts())
	}
	if recs := a.approvals.Peek(); len(recs) != 0 {
		t.Fatalf("a stray key recorded a decision: %+v", recs)
	}

	// Once the quiet window has passed, Escape dismisses the dialog.
	approvalQuietWindow = 0
	waitQuiet(t, tt, a)
	tt.Key(0, ui.KeyEscape)
	waitTurnDone(t, tt, a, 2)
	if a.askOpen.Peek() {
		t.Fatal("Escape did not close the dialog after the quiet window")
	}
	recs := a.approvals.Peek()
	if len(recs) != 1 || recs[0].Decision != approvalDecisionCancelled {
		t.Fatalf("approval log = %+v, want one cancelled record", recs)
	}
	if note := lastStepNote(a); note != "" {
		t.Fatalf("a dismissed dialog left a receipt: %q", note)
	}
}

// TestDenyReasonBoxClosesFirstOnEscape checks Escape with the deny-with-
// reason box open closes the box and clears what was typed, leaving the
// dialog open; submitting an empty box is a plain denial.
func TestDenyReasonBoxClosesFirstOnEscape(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	args, _ := json.Marshal(map[string]string{"path": "note.txt", "content": "hi"})
	_, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call-1", name: "write_file", args: string(args)}},
		modelTurn{text: "all done"},
	)
	a, tt := appInProject(t, dir, baseURL, boolPtr(true), func(c *config) { c.Approval = "ask" })
	sendPrompt(t, tt, "write the note")
	waitDialog(t, tt, a)
	// Wait out the quiet window, so Escape would dismiss the dialog if the
	// reason box were not open.
	waitQuiet(t, tt, a)

	if err := tt.Click("Deny with reason"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("Why deny?") {
		t.Fatalf("the reason box did not open: %q", tt.Texts())
	}
	if err := tt.Focus("Reason for denying"); err != nil {
		t.Fatal(err)
	}
	tt.Type("keep the old file")
	tt.Frame()
	if got := a.askReason.Peek(); got != "keep the old file" {
		t.Fatalf("the typed reason = %q, want it in the box", got)
	}

	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if !a.askOpen.Peek() {
		t.Fatalf("Escape closed the dialog while the reason box was open: %q", tt.Texts())
	}
	if tt.HasText("Why deny?") {
		t.Fatalf("Escape did not close the reason box: %q", tt.Texts())
	}
	if got := a.askReason.Peek(); got != "" {
		t.Fatalf("closing the reason box kept the typed words: %q", got)
	}
	if recs := a.approvals.Peek(); len(recs) != 0 {
		t.Fatalf("Escape in the reason box recorded a decision: %+v", recs)
	}

	// Reopening shows an empty box; submitting it is a plain denial.
	if err := tt.Click("Deny with reason"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := a.askReason.Peek(); got != "" {
		t.Fatalf("the reason box kept the cleared words: %q", got)
	}
	if err := tt.Click("Submit deny reason"); err != nil {
		t.Fatal(err)
	}
	waitTurnDone(t, tt, a, 2)
	if note := lastStepNote(a); note != "⊘ Denied" {
		t.Fatalf("receipt under the step = %q, want a plain denial", note)
	}
	recs := a.approvals.Peek()
	if len(recs) != 1 || recs[0].Decision != approvalDecisionDenied || recs[0].Reason != "" {
		t.Fatalf("approval log = %+v, want one plain denial", recs)
	}
	if _, err := os.Stat(filepath.Join(dir, "note.txt")); err == nil {
		t.Fatal("the denied write ran")
	}
}

// TestApprovalDialogNamesWhereTheAskCameFrom checks the three sources of an
// ask in the dialog: a rule that flagged the call (with the rule's words),
// a rule with no words of its own, and the approval mode asking before a
// kind of call.
func TestApprovalDialogNamesWhereTheAskCameFrom(t *testing.T) {
	t.Run("rule with its reason", func(t *testing.T) {
		isolateProfile(t)
		dir := t.TempDir()
		outside := filepath.Join(t.TempDir(), "out.txt")
		args, _ := json.Marshal(map[string]string{"command": `echo hi > "` + outside + `"`})
		_, baseURL := newFakeModel(t,
			modelTurn{call: &modelCall{id: "call-1", name: "bash", args: string(args)}},
			modelTurn{text: "all done"},
		)
		a, tt := appInProject(t, dir, baseURL, boolPtr(true), func(c *config) {
			c.Approval = "auto"
			c.Sandbox = "danger_full_access"
		})
		sendPrompt(t, tt, "write outside")
		waitDialog(t, tt, a)
		want := "Flagged by a rule: this command writes outside the workspace: " + dir
		if !tt.HasText(want) {
			t.Fatalf("the dialog does not name the rule that flagged the call (%q): %q", want, tt.Texts())
		}
		if tt.HasText("Approval mode asks before this kind of call.") {
			t.Fatalf("a rule-flagged call reads as asked by the mode: %q", tt.Texts())
		}
		if err := tt.Click("Deny"); err != nil {
			t.Fatal(err)
		}
		waitTurnDone(t, tt, a, 2)
	})

	t.Run("rule without words of its own", func(t *testing.T) {
		isolateProfile(t)
		dir := t.TempDir()
		args, _ := json.Marshal(map[string]string{"command": "git push --force origin main"})
		_, baseURL := newFakeModel(t,
			modelTurn{call: &modelCall{id: "call-1", name: "bash", args: string(args)}},
			modelTurn{text: "all done"},
		)
		a, tt := appInProject(t, dir, baseURL, boolPtr(true), func(c *config) { c.Approval = "ask" })
		sendPrompt(t, tt, "push the branch")
		waitDialog(t, tt, a)
		if !tt.HasText("Flagged by a rule.") {
			t.Fatalf("the dialog does not say a rule flagged the call: %q", tt.Texts())
		}
		if err := tt.Click("Deny"); err != nil {
			t.Fatal(err)
		}
		waitTurnDone(t, tt, a, 2)
	})

	t.Run("mode asks before this kind of call", func(t *testing.T) {
		isolateProfile(t)
		dir := t.TempDir()
		args, _ := json.Marshal(map[string]string{"path": "note.txt", "content": "hi"})
		_, baseURL := newFakeModel(t,
			modelTurn{call: &modelCall{id: "call-1", name: "write_file", args: string(args)}},
			modelTurn{text: "all done"},
		)
		a, tt := appInProject(t, dir, baseURL, boolPtr(true), func(c *config) { c.Approval = "ask" })
		sendPrompt(t, tt, "write the note")
		waitDialog(t, tt, a)
		if !tt.HasText("Approval mode asks before this kind of call.") {
			t.Fatalf("the dialog does not say the mode asks: %q", tt.Texts())
		}
		if tt.HasText("Flagged by a rule") {
			t.Fatalf("a mode-asked call reads as rule-flagged: %q", tt.Texts())
		}
		if err := tt.Click("Deny"); err != nil {
			t.Fatal(err)
		}
		waitTurnDone(t, tt, a, 2)
	})
}
