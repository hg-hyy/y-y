package app

import (
	"encoding/json"
	"strings"
	"testing"
)

// TestReviewPromptPresets checks the review prompt names the preset's focus,
// carries any extra focus the person typed, and always asks for a read-only
// review with concrete findings.
func TestReviewPromptPresets(t *testing.T) {
	risk := reviewPrompt("risk", "")
	if !strings.Contains(risk, reviewPresetByName("risk").EN) && !strings.Contains(risk, reviewPresetByName("risk").ZH) {
		t.Fatalf("risk prompt = %q, want the risk focus", risk)
	}
	tests := reviewPrompt("tests", "concurrency")
	p := reviewPresetByName("tests")
	if !strings.Contains(tests, p.EN) && !strings.Contains(tests, p.ZH) {
		t.Fatalf("tests prompt = %q, want the tests focus", tests)
	}
	if !strings.Contains(tests, "concurrency") {
		t.Fatalf("tests prompt = %q, want the extra focus", tests)
	}
	if !strings.Contains(tests, "Do not edit") && !strings.Contains(tests, "不要改文件") {
		t.Fatalf("review prompt does not forbid edits: %q", tests)
	}
	// An unknown preset name falls back to risk.
	if got := reviewPrompt("nonsense", ""); got != risk {
		t.Fatalf("unknown preset prompt = %q, want the risk prompt", got)
	}
}

// TestReviewOpensReadOnlySideChat checks /review opens the read-only side
// chat and sends the review brief there, leaving the main chat's transcript
// untouched.
func TestReviewOpensReadOnlySideChat(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	fm, baseURL := newFakeModel(t,
		modelTurn{text: "main answer"},
		modelTurn{text: "review answer"},
	)
	yes := true
	a, tt := appInProject(t, dir, baseURL, &yes, nil)
	sendPrompt(t, tt, "fix the login bug")
	waitTurnDone(t, tt, a, 2)
	main := a.cur
	before := len(main.store.ItemsCopy())

	a.reviewCommand("/review", "tests concurrency")
	if a.cur != main {
		t.Fatalf("/review took the main chat's place in the middle: %+v", a.cur)
	}
	side := a.sideFor(main)
	if side == nil || !side.side {
		t.Fatalf("review did not open the side chat: %+v", side)
	}
	if side.sideParent != main.id {
		t.Fatalf("review chat parent = %d, want %d", side.sideParent, main.id)
	}
	if sideBound(a) != side || !a.panel.Peek() || a.panelTab.Peek() != tabSide {
		t.Fatalf("the review chat is not docked in the Chat tab: bound=%v panel=%v tab=%d", sideBound(a) == side, a.panel.Peek(), a.panelTab.Peek())
	}
	waitSideDone(t, tt, a, 2)
	if got := sideLastReply(a); got != "review answer" {
		t.Fatalf("review reply = %q, want review answer", got)
	}
	body := fm.bodyAt(1)
	raw, err := json.Marshal(body["messages"])
	if err != nil {
		t.Fatal(err)
	}
	sent := string(raw)
	p := reviewPresetByName("tests")
	if !strings.Contains(sent, p.EN) && !strings.Contains(sent, p.ZH) {
		t.Fatalf("review request does not carry the tests focus: %s", sent)
	}
	if !strings.Contains(sent, "concurrency") {
		t.Fatalf("review request does not carry the extra focus: %s", sent)
	}
	if len(main.store.ItemsCopy()) != before {
		t.Fatal("the review wrote into the main chat's transcript")
	}
}
