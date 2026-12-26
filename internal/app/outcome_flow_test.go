package app

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	evalpkg "yy/internal/eval"
	"yy/internal/session"
)

// lastTurnStatOutcome reads the outcome of the last turn_stats event of a
// transcript folder, the record the session metrics count tasks from.
func lastTurnStatOutcome(t *testing.T, dir string) string {
	t.Helper()
	events, err := session.Events(dir)
	if err != nil {
		t.Fatal(err)
	}
	out := ""
	for _, ev := range events {
		if ev.Type != eventTurnStats {
			continue
		}
		var st turnStat
		if json.Unmarshal([]byte(ev.Text), &st) != nil {
			t.Fatalf("turn_stats event %q is not a turnStat", ev.Text)
		}
		out = st.Outcome
	}
	return out
}

// TestToolCallWithoutTextAsksOnceForConclusion runs the real agent: the model
// calls a tool and then stops without writing an answer. The turn asks once,
// in Chinese, for the result and next step; the model answers, the reply is
// that text, and the turn ends done.
func TestToolCallWithoutTextAsksOnceForConclusion(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	fm, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "w-1", name: "write_file", args: `{"path":"note.txt","content":"hi"}`}},
		modelTurn{text: ""},
		modelTurn{text: "已写入 note.txt，下一步可以检查内容。"},
		modelTurn{text: "never asked"},
	)
	yes := true
	a, tt := appInProject(t, dir, baseURL, &yes, nil)
	sendPrompt(t, tt, "write note.txt")
	waitTurnDone(t, tt, a, 2)
	if got := fm.requests(); got != 3 {
		t.Fatalf("model requests = %d, want 3 (tool round, answerless reply, one continuation)", got)
	}
	cont := strings.Join(userTextsOf(fm.bodyAt(2)), "\n")
	if !strings.Contains(cont, "请用中文简短说明") {
		t.Fatalf("continuation request = %q, want the Chinese no-final-answer note", cont)
	}
	if got := lastReplyText(a); got != "已写入 note.txt，下一步可以检查内容。" {
		t.Fatalf("reply = %q, want the model's conclusion", got)
	}
	if got := lastTurnEnd(t, a.cur.store.Dir()); got != string(outcomeDone) {
		t.Fatalf("turn_end = %q, want %q", got, outcomeDone)
	}
}

// TestToolCallWithoutTextTwiceWritesFallbackSummary runs the real agent: the
// model calls a tool and never writes an answer, even after the one
// continuation. The turn ends no_final_answer (never done), the reply shows
// the deterministic summary with the tool count and changed files, the
// summary sits in the transcript tail and is queued for the model's next
// request, and the chat offers Continue.
func TestToolCallWithoutTextTwiceWritesFallbackSummary(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	fm, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "w-1", name: "write_file", args: `{"path":"sub/out.txt","content":"hi"}`}},
		modelTurn{text: ""},
		modelTurn{text: ""},
		modelTurn{text: "summary follow-up answer"},
	)
	yes := true
	a, tt := appInProject(t, dir, baseURL, &yes, nil)
	sendPrompt(t, tt, "write sub/out.txt")
	waitTurnDone(t, tt, a, 2)
	tt.Frame()
	if got := fm.requests(); got != 3 {
		t.Fatalf("model requests = %d, want 3 (tool round, answerless reply, one continuation; no loop)", got)
	}
	if got := lastTurnEnd(t, a.cur.store.Dir()); got != string(outcomeNoFinalAnswer) {
		t.Fatalf("turn_end = %q, want %q", got, outcomeNoFinalAnswer)
	}
	summary := "本轮调用了 1 次工具（成功 1，失败 0），写入/编辑的文件：sub/out.txt"
	if got := lastReplyText(a); !strings.Contains(got, summary) {
		t.Fatalf("reply = %q, want the fallback summary", got)
	}
	found := false
	for _, it := range a.cur.store.ItemsCopy() {
		if strings.Contains(it.Contents.Text(), summary) {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("transcript lacks the fallback summary")
	}
	reply := a.turns.Peek()[1]
	if note := reply.note.Peek(); !strings.Contains(note, "fallback summary") {
		t.Fatalf("turn note = %q, want the no-final-answer notice", note)
	}
	if reply.outcome.Peek() != string(outcomeNoFinalAnswer) {
		t.Fatalf("turn outcome = %q, want %q", reply.outcome.Peek(), outcomeNoFinalAnswer)
	}
	if err := tt.Click("Continue"); err != nil {
		t.Fatalf("Continue button: %v", err)
	}
	tt.Frame()
	waitTurnDone(t, tt, a, 4)
	if got := fm.requests(); got != 4 {
		t.Fatalf("model requests = %d, want 4 (the Continue follow-up)", got)
	}
	next := strings.Join(userTextsOf(fm.bodyAt(3)), "\n")
	if !strings.Contains(next, summary) {
		t.Fatalf("next request = %q, want the queued fallback summary", next)
	}
	if got := lastReplyText(a); got != "summary follow-up answer" {
		t.Fatalf("reply after Continue = %q, want the model's answer", got)
	}
}

// TestAnnouncedStepAsksOnceToAct runs the real agent: the model writes a file
// and then only announces what it will do next, with no tool call. The turn
// asks once, in the same turn, to take that step; the model calls the tool and
// answers, and the turn ends done.
func TestAnnouncedStepAsksOnceToAct(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	fm, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "w-1", name: "write_file", args: `{"path":"a.txt","content":"x"}`}},
		modelTurn{text: "已写入 a.txt。现在真实玩一局：先点错一格，再按顺序点完。"},
		modelTurn{call: &modelCall{id: "r-1", name: "read_file", args: `{"path":"a.txt"}`}},
		modelTurn{text: "读回 a.txt 确认内容是 x，任务完成。"},
		modelTurn{text: "never asked"},
	)
	yes := true
	a, tt := appInProject(t, dir, baseURL, &yes, nil)
	sendPrompt(t, tt, "write a.txt and check it")
	waitTurnDone(t, tt, a, 2)
	if got := fm.requests(); got != 4 {
		t.Fatalf("model requests = %d, want 4 (write, announcement, the nudge's tool call, final answer)", got)
	}
	nudge := strings.Join(userTextsOf(fm.bodyAt(2)), "\n")
	if !strings.Contains(nudge, announceNote) {
		t.Fatalf("continuation request = %q, want the announcement note", nudge)
	}
	if got := lastTurnEnd(t, a.cur.store.Dir()); got != string(outcomeDone) {
		t.Fatalf("turn_end = %q, want %q", got, outcomeDone)
	}
	if got := lastReplyText(a); !strings.Contains(got, "任务完成") {
		t.Fatalf("reply = %q, want the final answer", got)
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "Continue"); ok {
		t.Fatalf("a turn that finished after the nudge offers Continue: %q", tt.Texts())
	}
}

// TestAnnouncementTwiceOffersContinue runs the real agent: the model announces
// a step, is asked once to take it, and only announces again. The turn ends
// announced (never done), the reply carries the notice and offers Continue,
// and pressing it sends the carry-on prompt in a fresh turn.
func TestAnnouncementTwiceOffersContinue(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	fm, baseURL := newFakeModel(t,
		modelTurn{text: "我来处理：先读配置，再改代码。"},
		modelTurn{text: "现在开始：先读配置，再改代码。"},
		modelTurn{text: "config fixed"},
		modelTurn{text: "never asked"},
	)
	yes := true
	a, tt := appInProject(t, dir, baseURL, &yes, nil)
	sendPrompt(t, tt, "fix the config")
	waitTurnDone(t, tt, a, 2)
	if got := fm.requests(); got != 2 {
		t.Fatalf("model requests = %d, want 2 (the announcement and one nudge; no loop)", got)
	}
	if got := lastTurnEnd(t, a.cur.store.Dir()); got != string(outcomeAnnounced) {
		t.Fatalf("turn_end = %q, want %q", got, outcomeAnnounced)
	}
	reply := a.turns.Peek()[1]
	if note := reply.note.Peek(); !strings.Contains(note, "did not take it") {
		t.Fatalf("turn note = %q, want the announcement notice", note)
	}
	if reply.outcome.Peek() != string(outcomeAnnounced) {
		t.Fatalf("reply outcome = %q, want %q", reply.outcome.Peek(), outcomeAnnounced)
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "Continue"); !ok {
		t.Fatalf("an announced reply offers no Continue button: %q", tt.Texts())
	}
	if err := tt.Click("Continue"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	waitTurnDone(t, tt, a, 4)
	if got := fm.requests(); got != 3 {
		t.Fatalf("model requests = %d, want 3 (the Continue follow-up)", got)
	}
	users := userTextsOf(fm.bodyAt(2))
	if len(users) == 0 || !strings.Contains(users[len(users)-1], "continue the task from where you stopped") {
		t.Fatalf("Continue sent %q, want the carry-on prompt", users)
	}
	if got := lastTurnEnd(t, a.cur.store.Dir()); got != string(outcomeDone) {
		t.Fatalf("second turn_end = %q, want %q", got, outcomeDone)
	}
}

// TestOutcomeAgreesAcrossEvalAndSessionMetrics runs one answerless turn
// through the real agent and checks the readers of its outcome agree: the
// eval runner's outcome (the journal's last turn_end), the eval Check
// assertion, the turn_stats record the session metrics count tasks from, and
// the collected metrics themselves (a no_final_answer turn is not a task).
func TestOutcomeAgreesAcrossEvalAndSessionMetrics(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	_, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "w-1", name: "write_file", args: `{"path":"a.txt","content":"x"}`}},
		modelTurn{text: ""},
		modelTurn{text: ""},
	)
	yes := true
	a, tt := appInProject(t, dir, baseURL, &yes, nil)
	sendPrompt(t, tt, "write a.txt")
	waitTurnDone(t, tt, a, 2)
	storeDir := a.cur.store.Dir()
	evalOutcome := lastTurnEndOutcome(storeDir)
	if evalOutcome != string(outcomeNoFinalAnswer) {
		t.Fatalf("eval outcome = %q, want %q", evalOutcome, outcomeNoFinalAnswer)
	}
	if ok, detail := evalpkg.Check(evalpkg.Case{Expect: evalpkg.Expect{Outcome: string(outcomeNoFinalAnswer)}}, evalpkg.Outcome{Outcome: evalOutcome}); !ok {
		t.Fatalf("eval Check rejected the recorded outcome: %s", detail)
	}
	if statsOutcome := lastTurnStatOutcome(t, storeDir); statsOutcome != evalOutcome {
		t.Fatalf("turn_stats outcome = %q, eval outcome = %q; want the same", statsOutcome, evalOutcome)
	}
	m := collectMetrics(a.sessionRoot(), 0)
	if m.Turns != 1 || m.Tasks != 0 {
		t.Fatalf("metrics = %d turns, %d tasks; want 1 turn and 0 tasks (no_final_answer is not a success)", m.Turns, m.Tasks)
	}
}

// TestEvalCaseRecordsOutcome runs golden-shaped cases through the eval
// runner: the outcome carries how the last turn ended, a done turn and an
// answerless turn read differently, and Check enforces the expectation.
func TestEvalCaseRecordsOutcome(t *testing.T) {
	isolateProfile(t)
	done, err := runEvalCase(evalpkg.Case{
		ID:     "outcome-done",
		Prompt: "say hi",
		Script: []evalpkg.Turn{{Text: "hi"}},
		Expect: evalpkg.Expect{Outcome: "done"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if done.Outcome != string(outcomeDone) {
		t.Fatalf("done case outcome = %q, want %q", done.Outcome, outcomeDone)
	}
	if ok, detail := evalpkg.Check(evalpkg.Case{Expect: evalpkg.Expect{Outcome: "done"}}, done); !ok {
		t.Fatalf("Check rejected a done outcome: %s", detail)
	}
	none, err := runEvalCase(evalpkg.Case{
		ID:     "outcome-no-final-answer",
		Prompt: "Create a.txt with x.",
		Script: []evalpkg.Turn{
			{Tool: "write_file", Args: `{"path":"a.txt","content":"x"}`},
			{Text: ""},
			{Text: ""},
		},
		Expect: evalpkg.Expect{Outcome: "no_final_answer", FinalContains: []string{"本轮调用了 1 次工具"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if none.Outcome != string(outcomeNoFinalAnswer) {
		t.Fatalf("answerless case outcome = %q, want %q", none.Outcome, outcomeNoFinalAnswer)
	}
	if ok, detail := evalpkg.Check(evalpkg.Case{Expect: evalpkg.Expect{Tools: []string{"write_file"}, Outcome: "no_final_answer", FinalContains: []string{"本轮调用了 1 次工具", "a.txt"}}}, none); !ok {
		t.Fatalf("Check rejected the answerless outcome: %s", detail)
	}
}
