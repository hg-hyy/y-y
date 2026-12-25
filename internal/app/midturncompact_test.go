package app

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

// TestMidTurnCompactionShrinksLongTurn checks that a turn whose tool results
// outgrow the context window is compacted before the next model call instead
// of sending the whole growth on every remaining call: the summary runs
// inside the turn, the request after it carries the summary and the newest
// tool result rather than the older one, and the chat says so.
func TestMidTurnCompactionShrinksLongTurn(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, "big1.txt"), strings.Repeat("FILLERONE line of text to fill the context window.\n", 150))
	writeTestFile(t, filepath.Join(dir, "big2.txt"), strings.Repeat("FILLERTWO line of text to fill the context window.\n", 150))
	fm, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "c1", name: "read_file", args: `{"path":"big1.txt"}`}},
		modelTurn{call: &modelCall{id: "c2", name: "read_file", args: `{"path":"big2.txt"}`}},
		modelTurn{text: testSummary},
		modelTurn{text: "done reading"},
	)
	yes := true
	a, tt := appInProject(t, dir, baseURL, &yes, func(cfg *config) {
		cfg.Compaction = compactionConfig{
			Enabled:          boolPtr(true),
			Window:           3000,
			ReserveTokens:    1000,
			KeepRecentTokens: 400,
			Tiers:            boolPtr(false),
		}
	})
	sendPrompt(t, tt, "read both files")
	waitTurnDone(t, tt, a, 2)
	if n := summaryRequests(fm); n != 1 {
		t.Fatalf("summarizer requests = %d, want 1 (mid-turn)", n)
	}
	if got := fm.requests(); got != 4 {
		t.Fatalf("model requests = %d, want 4 (two tool calls, one summary, one answer)", got)
	}
	// The second call still carried the first file whole; the call after the
	// mid-turn summary carries the summary and the second file instead.
	before, _ := json.Marshal(fm.bodyAt(1))
	if !strings.Contains(string(before), "FILLERONE") {
		t.Fatalf("the second request lacks the first file: %s", before)
	}
	after, _ := json.Marshal(fm.bodyAt(3))
	if !strings.Contains(string(after), "## Goal") || !strings.Contains(string(after), "FILLERTWO") {
		t.Fatalf("the request after the mid-turn summary lacks the summary or the newest tool result: %s", after)
	}
	if strings.Contains(string(after), "FILLERONE") {
		t.Fatalf("the request after the mid-turn summary still carries the summarized tool result: %s", after)
	}
	note := ""
	for _, s := range tt.Texts() {
		if strings.Contains(s, "Context compacted") {
			note = s
		}
	}
	if !strings.Contains(note, "older history was summarized") {
		t.Fatalf("the chat does not say the history was compacted mid-turn: %q", note)
	}
	saved := savedTexts(t, a.cur.store.Path())
	if len(saved) == 0 || !strings.HasPrefix(saved[0], "assistant:[Summary]\n## Goal") {
		t.Fatalf("the transcript does not start with the mid-turn summary: %q", saved)
	}
}
