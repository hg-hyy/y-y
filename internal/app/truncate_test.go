package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"yy/internal/runtime"
)

// chatLedger returns the chat's side-effect ledger text, "" when no file was
// written yet.
func chatLedger(t *testing.T, a *app) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(a.cur.store.Dir(), "sideeffects.jsonl"))
	if err != nil {
		if os.IsNotExist(err) {
			return ""
		}
		t.Fatalf("ledger: %v", err)
	}
	return string(raw)
}

// noContinuationNote fails when any request carried the truncation
// continuation note.
func noContinuationNote(t *testing.T, fm *fakeModel) {
	t.Helper()
	for i := 0; i < fm.requests(); i++ {
		text := strings.Join(userTextsOf(fm.bodyAt(i)), "\n")
		if strings.Contains(text, "cut off by the output token limit") {
			t.Fatalf("request %d carried the continuation note: %q", i, text)
		}
	}
}

// truncatedReceipts returns the tool results of the last request that start
// with the fixed truncation receipt.
func truncatedReceipts(fm *fakeModel) int {
	n := 0
	for _, res := range fm.lastToolResults() {
		if strings.HasPrefix(res, "[truncated] code=OutputTruncated retryable=yes") {
			n++
		}
	}
	return n
}

// TestTruncatedToolCallNotExecuted runs the real agent: probe A, a tool call
// from a response cut off by the output token limit (its arguments missing a
// required field) is not run, leaves no side-effect intent, and answers with
// the fixed receipt instead of being continued.
func TestTruncatedToolCallNotExecuted(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	fm, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "cut-1", name: "write_file", args: `{"path":"cut.txt"}`}, finish: "length"},
		modelTurn{text: "I will split the write"},
	)
	yes := true
	a, tt := appInProject(t, dir, baseURL, &yes, nil)
	sendPrompt(t, tt, "write cut.txt")
	waitTurnDone(t, tt, a, 2)
	if got := fm.requests(); got != 2 {
		t.Fatalf("model requests = %d, want 2 (the receipt goes back to the model)", got)
	}
	if _, err := os.Stat(filepath.Join(dir, "cut.txt")); !os.IsNotExist(err) {
		t.Fatalf("cut.txt was written: %v", err)
	}
	if led := chatLedger(t, a); strings.Contains(led, "cut-1") || strings.Contains(led, "write_file") {
		t.Fatalf("ledger = %q, want no intent for the refused call", led)
	}
	if got := truncatedReceipts(fm); got != 1 {
		t.Fatalf("last request tool results = %q, want one truncation receipt", fm.lastToolResults())
	}
	noContinuationNote(t, fm)
	if got := lastTurnEnd(t, a.cur.store.Dir()); got != string(outcomeDone) {
		t.Fatalf("turn_end = %q, want %q", got, outcomeDone)
	}
}

// TestTruncatedValidArgsStillRefused runs the real agent: probe B, arguments
// that are valid JSON (optional fields omitted) are still refused when the
// response ended with finish=length.
func TestTruncatedValidArgsStillRefused(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	fm, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "cut-2", name: "write_file", args: `{"path":"valid.txt","content":"should not land"}`}, finish: "length"},
		modelTurn{text: "split it"},
	)
	yes := true
	a, tt := appInProject(t, dir, baseURL, &yes, nil)
	sendPrompt(t, tt, "write valid.txt")
	waitTurnDone(t, tt, a, 2)
	if _, err := os.Stat(filepath.Join(dir, "valid.txt")); !os.IsNotExist(err) {
		t.Fatalf("valid.txt was written: %v", err)
	}
	if led := chatLedger(t, a); strings.Contains(led, "cut-2") {
		t.Fatalf("ledger = %q, want no intent for the refused call", led)
	}
	if got := truncatedReceipts(fm); got != 1 {
		t.Fatalf("last request tool results = %q, want one truncation receipt", fm.lastToolResults())
	}
}

// TestTruncatedResponseRefusesEveryCall checks that every call of a cut-off
// response gets its own receipt and none of them runs.
func TestTruncatedResponseRefusesEveryCall(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	fm, baseURL := newFakeModel(t,
		modelTurn{
			call:   &modelCall{id: "cut-a", name: "write_file", args: `{"path":"a.txt","content":"x"}`},
			calls:  []modelCall{{id: "cut-b", name: "write_file", args: `{"path":"b.txt","content":"y"}`}},
			finish: "length",
		},
		modelTurn{text: "split"},
	)
	yes := true
	a, tt := appInProject(t, dir, baseURL, &yes, nil)
	sendPrompt(t, tt, "write both")
	waitTurnDone(t, tt, a, 2)
	for _, name := range []string{"a.txt", "b.txt"} {
		if _, err := os.Stat(filepath.Join(dir, name)); !os.IsNotExist(err) {
			t.Fatalf("%s was written: %v", name, err)
		}
	}
	if led := chatLedger(t, a); strings.Contains(led, "cut-a") || strings.Contains(led, "cut-b") {
		t.Fatalf("ledger = %q, want no intent for either call", led)
	}
	if got := truncatedReceipts(fm); got != 2 {
		t.Fatalf("last request tool results = %q, want two truncation receipts", fm.lastToolResults())
	}
}

// TestToolCallWithoutLengthStillRuns is the regression probe: a normal
// finish=tool_calls call still runs and writes its ledger entries.
func TestToolCallWithoutLengthStillRuns(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	fm, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "ok-1", name: "write_file", args: `{"path":"ok.txt","content":"landed"}`}},
		modelTurn{text: "wrote ok.txt"},
	)
	yes := true
	a, tt := appInProject(t, dir, baseURL, &yes, nil)
	sendPrompt(t, tt, "write ok.txt")
	waitTurnDone(t, tt, a, 2)
	raw, err := os.ReadFile(filepath.Join(dir, "ok.txt"))
	if err != nil || string(raw) != "landed" {
		t.Fatalf("ok.txt = %q, err %v, want the written content", raw, err)
	}
	if led := chatLedger(t, a); !strings.Contains(led, `"call_id":"ok-1"`) || !strings.Contains(led, `"phase":"outcome"`) {
		t.Fatalf("ledger = %q, want intent and outcome for ok-1", led)
	}
	if got := truncatedReceipts(fm); got != 0 {
		t.Fatalf("last request tool results = %q, want no truncation receipt", fm.lastToolResults())
	}
}

// TestTruncatedAfterToolRunDoesNotContinue runs the real agent: after a tool
// really ran in the turn, a later cut-off call is refused with the receipt
// and the turn is not continued with the continuation note.
func TestTruncatedAfterToolRunDoesNotContinue(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	fm, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "ok-1", name: "write_file", args: `{"path":"a.txt","content":"first"}`}},
		modelTurn{call: &modelCall{id: "cut-2", name: "write_file", args: `{"path":"b.txt","content":"second"}`}, finish: "length"},
		modelTurn{text: "I will send the second write in smaller pieces"},
	)
	yes := true
	a, tt := appInProject(t, dir, baseURL, &yes, nil)
	sendPrompt(t, tt, "write two files")
	waitTurnDone(t, tt, a, 2)
	if got := fm.requests(); got != 3 {
		t.Fatalf("model requests = %d, want 3 (two tool rounds and the answer)", got)
	}
	if raw, err := os.ReadFile(filepath.Join(dir, "a.txt")); err != nil || string(raw) != "first" {
		t.Fatalf("a.txt = %q, err %v, want the first write", raw, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "b.txt")); !os.IsNotExist(err) {
		t.Fatalf("b.txt was written: %v", err)
	}
	if got := truncatedReceipts(fm); got != 1 {
		t.Fatalf("last request tool results = %q, want one truncation receipt", fm.lastToolResults())
	}
	noContinuationNote(t, fm)
}

// TestTruncatedAfterToolRunEndsWithoutContinuation runs the real agent: a
// tool ran earlier in the turn and the tool loop then ends on a cut-off
// response, so the turn is not continued with the continuation note.
func TestTruncatedAfterToolRunEndsWithoutContinuation(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	cut := func(id, name string) modelTurn {
		return modelTurn{call: &modelCall{id: id, name: "write_file", args: `{"path":"` + name + `","content":"x"}`}, finish: "length"}
	}
	fm, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "ok-1", name: "write_file", args: `{"path":"a.txt","content":"first"}`}},
		cut("cut-2", "b.txt"),
		cut("cut-3", "c.txt"),
		cut("cut-4", "d.txt"),
		modelTurn{text: "never asked"},
	)
	yes := true
	a, tt := appInProject(t, dir, baseURL, &yes, nil)
	sendPrompt(t, tt, "write several files")
	waitTurnDone(t, tt, a, 2)
	if got := fm.requests(); got != 4 {
		t.Fatalf("model requests = %d, want 4 (one normal round and three cut-off rounds, no continuation)", got)
	}
	if raw, err := os.ReadFile(filepath.Join(dir, "a.txt")); err != nil || string(raw) != "first" {
		t.Fatalf("a.txt = %q, err %v, want the first write", raw, err)
	}
	for _, name := range []string{"b.txt", "c.txt", "d.txt"} {
		if _, err := os.Stat(filepath.Join(dir, name)); !os.IsNotExist(err) {
			t.Fatalf("%s was written: %v", name, err)
		}
	}
	noContinuationNote(t, fm)
	if got := lastTurnEnd(t, a.cur.store.Dir()); got != string(outcomeTruncated) {
		t.Fatalf("turn_end = %q, want %q", got, outcomeTruncated)
	}
}

// TestTruncatedCallSpendsNoBudget checks a refused call does not use the
// turn's tool budget: with a budget of one, the next normal call still runs.
func TestTruncatedCallSpendsNoBudget(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	fm, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "cut-1", name: "write_file", args: `{"path":"cut.txt","content":"x"}`}, finish: "length"},
		modelTurn{call: &modelCall{id: "ok-2", name: "write_file", args: `{"path":"ok.txt","content":"landed"}`}},
		modelTurn{text: "done"},
	)
	yes := true
	a, tt := appInProject(t, dir, baseURL, &yes, func(cfg *config) {
		cfg.Tools.MaxCallsPerTurn = 1
	})
	sendPrompt(t, tt, "write two files")
	waitTurnDone(t, tt, a, 2)
	if got := fm.requests(); got != 3 {
		t.Fatalf("model requests = %d, want 3 (cut-off round, normal round, answer)", got)
	}
	if raw, err := os.ReadFile(filepath.Join(dir, "ok.txt")); err != nil || string(raw) != "landed" {
		t.Fatalf("ok.txt = %q, err %v, want the call to run with the budget still at one", raw, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "cut.txt")); !os.IsNotExist(err) {
		t.Fatalf("cut.txt was written: %v", err)
	}
	if led := chatLedger(t, a); strings.Contains(led, "cut-1") || !strings.Contains(led, `"call_id":"ok-2"`) {
		t.Fatalf("ledger = %q, want only the normal call", led)
	}
}

// TestRepeatedTruncatedCallsStopTheLoop checks the per-turn cap: after
// maxTruncatedResponses cut-off responses the refused calls end the tool
// loop, the turn is continued at most once, and the turn ends truncated.
func TestRepeatedTruncatedCallsStopTheLoop(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	cut := func(id, name string) modelTurn {
		return modelTurn{call: &modelCall{id: id, name: "write_file", args: `{"path":"` + name + `","content":"x"}`}, finish: "length"}
	}
	fm, baseURL := newFakeModel(t,
		cut("cut-1", "a.txt"),
		cut("cut-2", "b.txt"),
		cut("cut-3", "c.txt"),
		cut("cut-4", "d.txt"),
		modelTurn{text: "never asked"},
	)
	yes := true
	a, tt := appInProject(t, dir, baseURL, &yes, nil)
	sendPrompt(t, tt, "keep truncating")
	waitTurnDone(t, tt, a, 2)
	if got := fm.requests(); got != 4 {
		t.Fatalf("model requests = %d, want 4 (three cut-off rounds and one continuation)", got)
	}
	for _, name := range []string{"a.txt", "b.txt", "c.txt", "d.txt"} {
		if _, err := os.Stat(filepath.Join(dir, name)); !os.IsNotExist(err) {
			t.Fatalf("%s was written: %v", name, err)
		}
	}
	if led := chatLedger(t, a); strings.Contains(led, "write_file") {
		t.Fatalf("ledger = %q, want no intent for any refused call", led)
	}
	if got := lastTurnEnd(t, a.cur.store.Dir()); got != string(outcomeTruncated) {
		t.Fatalf("turn_end = %q, want %q", got, outcomeTruncated)
	}
}

// TestTruncatedCallAskModeSkipsDialog checks a cut-off call is auto-approved
// past the ask dialog: it will not run, so the person is not asked about it.
func TestTruncatedCallAskModeSkipsDialog(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	fm, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "cut-1", name: "write_file", args: `{"path":"cut.txt","content":"x"}`}, finish: "length"},
		modelTurn{text: "split"},
	)
	yes := true
	a, tt := appInProject(t, dir, baseURL, &yes, func(cfg *config) {
		cfg.Approval = "ask"
	})
	sendPrompt(t, tt, "write cut.txt")
	waitTurnDone(t, tt, a, 2)
	if a.askOpen.Peek() {
		t.Fatal("the approval dialog opened for a call that will not run")
	}
	if _, err := os.Stat(filepath.Join(dir, "cut.txt")); !os.IsNotExist(err) {
		t.Fatalf("cut.txt was written: %v", err)
	}
	if got := truncatedReceipts(fm); got != 1 {
		t.Fatalf("last request tool results = %q, want one truncation receipt", fm.lastToolResults())
	}
}

// TestTruncationReceiptIsFixed pins the receipt the model reads.
func TestTruncationReceiptIsFixed(t *testing.T) {
	if !strings.HasPrefix(runtime.TruncatedToolReceipt, "[truncated] code=OutputTruncated retryable=yes") {
		t.Fatalf("receipt = %q, want the fixed code prefix", runtime.TruncatedToolReceipt)
	}
}
