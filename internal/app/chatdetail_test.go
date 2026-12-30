package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"yy/internal/transcript"
)

// shortReply makes the seeded conversation's reply a short one with a thinking
// fold, so the whole turn fits the test window.
func shortReply(a *app) *turn {
	reply := a.turns.Peek()[1]
	reply.text.Set("Short answer.")
	reply.think = ui.NewSignal("Weighing the funnel numbers step by step.")
	reply.thinkOpen = ui.NewSignal(false)
	return reply
}

// TestThinkingFoldOpensAndCloses checks the reasoning fold starts closed with
// its title and a preview of the reasoning's first line showing, opens onto
// the whole reasoning text on a press, and closes again on the next.
func TestThinkingFoldOpensAndCloses(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	seedConversation(a, false)
	reply := shortReply(a)
	reply.think.Set("Weighing the funnel numbers first.\nThen the second line of reasoning.")
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()

	if !tt.HasText("Thinking") {
		t.Fatalf("no thinking fold: %q", tt.Texts())
	}
	if !tt.HasText("Weighing the funnel numbers first.") {
		t.Fatalf("the closed fold does not preview the first line: %q", tt.Texts())
	}
	if tt.HasText("Then the second line") {
		t.Fatal("the closed fold shows past its first-line preview")
	}
	if err := tt.Click("Thinking"); err != nil {
		t.Fatalf("open the thinking fold: %v", err)
	}
	tt.Frame()
	if !tt.HasText("Then the second line of reasoning.") {
		t.Fatalf("the reasoning text did not show: %q", tt.Texts())
	}
	if err := tt.Click("Thinking"); err != nil {
		t.Fatalf("close the thinking fold: %v", err)
	}
	tt.Frame()
	if tt.HasText("Then the second line") {
		t.Fatal("the reasoning text still shows after closing the fold")
	}
	if !tt.HasText("Weighing the funnel numbers first.") {
		t.Fatalf("the closed fold lost its preview: %q", tt.Texts())
	}
}

// TestStepDetailsOpenAndClose checks a tool call's line opens onto its
// arguments and result on a press and closes again on the next.
func TestStepDetailsOpenAndClose(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	seedConversation(a, false)
	reply := shortReply(a)
	a.addStep(reply, "call-1", "Ran ", "ls", "")
	a.setStepCall(reply, "call-1", "bash", `{"command":"ls -la"}`)
	a.setStepResult(reply, "call-1", "file1.txt\nfile2.txt")
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()

	if tt.HasText("Ran ls") {
		t.Fatal("a finished run's steps show before the summary line is pressed")
	}
	if err := tt.Click(workedFor(reply, a.now.Get())); err != nil {
		t.Fatalf("open the steps: %v", err)
	}
	tt.Frame()
	if !tt.HasText("Ran ls") {
		t.Fatalf("no step row: %q", tt.Texts())
	}
	if tt.HasText("ls -la") || tt.HasText("file1.txt") {
		t.Fatal("the step's details show while it is closed")
	}
	if err := tt.Click("Ran ls"); err != nil {
		t.Fatalf("open the step: %v", err)
	}
	tt.Frame()
	if !tt.HasText("ls -la") || !tt.HasText("file1.txt") {
		t.Fatalf("the step's arguments or result did not show: %q", tt.Texts())
	}
	if err := tt.Click("Ran ls"); err != nil {
		t.Fatalf("close the step: %v", err)
	}
	tt.Frame()
	if tt.HasText("ls -la") || tt.HasText("file1.txt") {
		t.Fatal("the step's details still show after closing")
	}
}

// TestEditStepOpensFileInPanel checks a write or edit step shows its line
// counts and opens the changed file in the panel beside the chat.
func TestEditStepOpensFileInPanel(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	seedConversation(a, false)
	reply := shortReply(a)
	dir := t.TempDir()
	file := filepath.Join(dir, "main.go")
	if err := os.WriteFile(file, []byte("package main\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	a.addStep(reply, "call-2", "Edited ", file, "")
	a.setStepCall(reply, "call-2", "edit_file",
		fmt.Sprintf(`{"path":%q,"old_text":"a\nb\nc","new_text":"a\nB\nc\nd"}`, file))
	a.setStepResult(reply, "call-2", "Edited main.go")
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()
	if err := tt.Click(workedFor(reply, a.now.Get())); err != nil {
		t.Fatalf("open the steps: %v", err)
	}
	tt.Frame()

	if !tt.HasText("+2") || !tt.HasText("-1") {
		t.Fatalf("the edit's line counts do not show: %q", tt.Texts())
	}
	if err := tt.Click("Edited " + file); err != nil {
		t.Fatalf("open the edited file: %v", err)
	}
	deadline := time.Now().Add(3 * time.Second)
	for (!a.panel.Get() || a.docPath.Peek() != file) && time.Now().Before(deadline) {
		tt.Frame()
		time.Sleep(time.Millisecond)
	}
	if !a.panel.Get() {
		t.Fatal("the panel did not open")
	}
	if a.panelTab.Peek() != tabDoc || a.docPath.Peek() != file {
		t.Fatalf("panel shows tab %v file %q, want the edited file in the editor", a.panelTab.Peek(), a.docPath.Peek())
	}
}

// TestSelectDiffForFile checks a kept change of the same file is selected and
// the panel switches to the Changes tab; another file's change is not.
func TestSelectDiffForFile(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	dir := t.TempDir()
	file := filepath.Join(dir, "main.go")
	other := filepath.Join(dir, "other.go")
	a.diffChanges.Set([]diffChange{{ID: "c1", Path: other}, {ID: "c2", Path: file}})
	if a.selectDiffForFile(filepath.Join(dir, "missing.go")) {
		t.Fatal("selectDiffForFile matched an unrelated file")
	}
	if !a.selectDiffForFile(file) {
		t.Fatal("selectDiffForFile did not find the file's change")
	}
	if a.diffSel.Peek() != "c2" || a.panelTab.Peek() != tabDiff || !a.panel.Get() {
		t.Fatalf("selected %q tab %v panel %v, want c2 in the Changes tab", a.diffSel.Peek(), a.panelTab.Peek(), a.panel.Get())
	}
}

// TestLineDelta checks the edit line counts keep the common prefix and
// suffix out of the totals.
func TestLineDelta(t *testing.T) {
	added, removed := lineDelta("a\nb\nc", "a\nB\nc\nd")
	if added != 2 || removed != 1 {
		t.Errorf("lineDelta = +%d -%d, want +2 -1", added, removed)
	}
	added, removed = lineDelta("same\ntext", "same\ntext")
	if added != 0 || removed != 0 {
		t.Errorf("identical text = +%d -%d, want +0 -0", added, removed)
	}
	added, removed = lineDelta("", "one\ntwo\n")
	if added != 2 || removed != 0 {
		t.Errorf("new file = +%d -%d, want +2 -0", added, removed)
	}
}

// TestThinkingFromChatReasoningStream checks reasoning a Chat Completions
// provider sends in reasoning_content reaches the thinking fold, is kept
// beside the transcript, and comes back when the chat is rebuilt.
func TestThinkingFromChatReasoningStream(t *testing.T) {
	isolateProfile(t)
	const reasoning = "Weigh the funnel numbers first.\nThen check the edges."
	_, baseURL := newFakeModel(t, modelTurn{reasoning: reasoning, text: "42"})
	a := newTestApp(t, config{BaseURL: baseURL, APIKey: "test", Model: "gpt-4.1-mini", Theme: "dark", Approval: "auto"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()
	sendPrompt(t, tt, "hello")
	waitTurnDone(t, tt, a, 2)
	tt.Frame()

	reply := a.turns.Peek()[1]
	if got := reply.think.Peek(); got != reasoning {
		t.Fatalf("reply thinking = %q, want %q", got, reasoning)
	}
	if !tt.HasText("Thinking") {
		t.Fatalf("no thinking fold: %q", tt.Texts())
	}
	if tt.HasText("Then check the edges") {
		t.Fatal("the closed fold shows past its first-line preview")
	}
	if err := tt.Click("Thinking"); err != nil {
		t.Fatalf("open the thinking fold: %v", err)
	}
	tt.Frame()
	if !tt.HasText(reasoning) {
		t.Fatalf("the reasoning text did not show: %q", tt.Texts())
	}

	store := a.cur.store
	if store == nil {
		t.Fatal("the chat has no transcript store")
	}
	if got := store.Thinking(1); got != reasoning {
		t.Fatalf("saved thinking = %q, want %q", got, reasoning)
	}
	rebuilt := a.turnsFromStore(a.cur, store)
	if len(rebuilt) < 2 {
		t.Fatalf("rebuilt %d turns, want 2", len(rebuilt))
	}
	if got := rebuilt[1].think.Peek(); got != reasoning {
		t.Fatalf("rebuilt thinking = %q, want %q", got, reasoning)
	}
}

// TestReplyStartsWithAgentHeader checks every agent reply opens with the yy
// logo and name, above the thinking fold and steps.
func TestReplyStartsWithAgentHeader(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	seedConversation(a, false)
	shortReply(a)
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()
	hdr, ok := tt.Find("yy")
	if !ok {
		t.Fatalf("no yy header on the reply: %q", tt.Texts())
	}
	think, ok := tt.Find("Thinking")
	if !ok {
		t.Fatal("no thinking fold")
	}
	if hdr.Y >= think.Y {
		t.Fatalf("the yy header at %v is not above the reply at %v", hdr.Y, think.Y)
	}
}

// TestTurnsFromStoreShowsRecoveredTranscriptNote checks a transcript that
// could not be read at startup leaves a visible note in the rebuilt chat
// instead of silently opening empty.
func TestTurnsFromStoreShowsRecoveredTranscriptNote(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	seedConversation(a, false)
	shortReply(a)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "transcript.json"), []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	st, err := transcript.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if st.Recovered() == "" {
		t.Fatal("a corrupt transcript reported no recovery note")
	}
	turns := a.turnsFromStore(a.cur, st)
	if len(turns) == 0 {
		t.Fatal("no turns rebuilt for a recovered chat")
	}
	last := turns[len(turns)-1].text.Peek()
	if !strings.Contains(last, "transcript.corrupt.json") {
		t.Fatalf("the rebuilt chat does not show the recovery note: %q", last)
	}
}
