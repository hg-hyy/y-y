package app

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"yy/internal/session"
)

func compactJournalTexts(t *testing.T, store interface{ Dir() string }) []string {
	t.Helper()
	events, err := session.Events(store.Dir())
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, ev := range events {
		if ev.Type == "compact" {
			out = append(out, ev.Text)
		}
	}
	return out
}

func TestCompactJournalAutoTriggerAndIdentifiersInSummaryRequest(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	fm, baseURL := newFakeModel(t,
		modelTurn{text: "first answer"},
		modelTurn{text: testSummary},
		modelTurn{text: "second answer"},
	)
	yes := true
	a, tt := appInProject(t, dir, baseURL, &yes, func(cfg *config) {
		cfg.Compaction = compactionConfig{
			Enabled:          boolPtr(true),
			Window:           2000,
			ReserveTokens:    500,
			KeepRecentTokens: 800,
			Tiers:            boolPtr(false),
		}
	})
	big := "BIGPROMPTSTART fix `/repo/src/ident-alpha.go` once " + strings.Repeat("a", 10000) + " BIGPROMPTEND"
	sendPrompt(t, tt, big)
	waitTurnDone(t, tt, a, 2)
	sendPrompt(t, tt, "second question")
	waitTurnDone(t, tt, a, 4)

	evs := compactJournalTexts(t, a.cur.store)
	if len(evs) != 1 || !strings.HasPrefix(evs[0], "auto: ") {
		t.Fatalf("auto compact journal = %v, want exactly one auto: entry", evs)
	}
	sys := systemTextOf(fm.bodyAt(1))
	if !strings.Contains(sys, "<identifiers>") || !strings.Contains(sys, "/repo/src/ident-alpha.go") {
		t.Fatalf("summary request system prompt lacks identifiers block:\n%s", sys)
	}
}

func TestCompactJournalManualDoesNotDuplicate(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	_, baseURL := newFakeModel(t,
		modelTurn{text: "first answer"},
		modelTurn{text: testSummary},
	)
	yes := true
	a, tt := appInProject(t, dir, baseURL, &yes, nil)
	big := "BIGPROMPTSTART " + strings.Repeat("a", 10000) + " BIGPROMPTEND"
	sendPrompt(t, tt, big)
	waitTurnDone(t, tt, a, 2)
	sendPrompt(t, tt, "/compact")
	waitTurnDone(t, tt, a, 4)
	// /compact runs its model call in the background: wait for the result
	// notice before reading the journal.
	waitReplyText(t, tt, a, "Compacted the history")

	evs := compactJournalTexts(t, a.cur.store)
	if len(evs) != 1 || !strings.HasPrefix(evs[0], "manual: ") {
		t.Fatalf("manual compact journal = %v, want exactly one manual: entry", evs)
	}
}

func TestCompactJournalMidTurnPrefix(t *testing.T) {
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
	if summaryRequests(fm) != 1 {
		t.Fatalf("expected 1 mid-turn summary, got %d", summaryRequests(fm))
	}
	evs := compactJournalTexts(t, a.cur.store)
	if len(evs) != 1 || !strings.HasPrefix(evs[0], "mid-turn: ") {
		t.Fatalf("mid-turn compact journal = %v, want exactly one mid-turn: entry", evs)
	}
}

func TestCompactJournalOverflowPrefixFromForceCallback(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	_, baseURL := newFakeModel(t,
		modelTurn{text: "first answer"},
		modelTurn{text: testSummary},
	)
	yes := true
	a, tt := appInProject(t, dir, baseURL, &yes, func(cfg *config) {
		cfg.Compaction = compactionConfig{
			Enabled:          boolPtr(true),
			Window:           100000,
			ReserveTokens:    500,
			KeepRecentTokens: 100,
			Tiers:            boolPtr(false),
		}
	})
	sendPrompt(t, tt, strings.Repeat("overflow-seed material ", 400))
	waitTurnDone(t, tt, a, 2)
	// force=true mirrors the runtime overflow compaction callback path.
	res, err := a.compactHistory(context.Background(), a.cur, a.cur.store, true, "overflow")
	if err != nil || !res.Compacted {
		t.Fatalf("forced overflow compaction did not run: res=%+v err=%v", res, err)
	}
	evs := compactJournalTexts(t, a.cur.store)
	if len(evs) != 1 || !strings.HasPrefix(evs[0], "overflow: ") {
		t.Fatalf("overflow compact journal = %v, want exactly one overflow: entry", evs)
	}
}
