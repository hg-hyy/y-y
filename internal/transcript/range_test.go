package transcript

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/microsoft/agent-framework-go/message"
)

// rangeTestDir writes a chat folder with meta, transcript.json and an
// archive holding turns 1 and 2; the transcript holds turns 2 and 3 with a
// context block on turn 2's prompt and a harness meter line after it.
func rangeTestDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := WriteMeta(dir, Meta{Title: "Range chat", Turn: 3}); err != nil {
		t.Fatal(err)
	}
	transcript := `{"items":[` +
		`{"role":"user","contents":[{"type":"text","text":"<context>big context block</context>\nsecond question"}]},` +
		`{"role":"assistant","id":"1","contents":[{"type":"text","text":"second answer"}]},` +
		`{"role":"user","contents":[{"type":"text","text":"[harness] turn 2 | context 10 tokens"}]},` +
		`{"role":"user","contents":[{"type":"text","text":"third question"}]},` +
		`{"role":"assistant","id":"2","contents":[{"type":"text","text":"third answer"}]}` +
		`]}`
	if err := os.WriteFile(filepath.Join(dir, transcriptFile), []byte(transcript), 0o600); err != nil {
		t.Fatal(err)
	}
	archived := []*message.Message{
		message.NewText("first question"),
		message.NewText("first answer"),
		message.NewText("early second answer"),
	}
	archived[1].Role = message.RoleAssistant
	archived[2].Role = message.RoleAssistant
	if added, err := ArchiveItems(dir, archived, []int{1, 1, 2}); err != nil || added != 3 {
		t.Fatalf("ArchiveItems = %d, %v, want 3", added, err)
	}
	return dir
}

// TestReadTurnRangeMergesTranscriptAndArchive checks the read-only turn
// range API: current transcript messages first, archived ones after, each
// with its turn and archive flag, and the highest turn seen.
func TestReadTurnRangeMergesTranscriptAndArchive(t *testing.T) {
	dir := rangeTestDir(t)
	entries, maxTurn, err := ReadTurnRange(dir, 1, 3)
	if err != nil {
		t.Fatalf("ReadTurnRange: %v", err)
	}
	if maxTurn != 3 {
		t.Fatalf("maxTurn = %d, want 3", maxTurn)
	}
	if len(entries) != 8 {
		t.Fatalf("entries = %d, want 5 transcript + 3 archived", len(entries))
	}
	wantTurns := []int{2, 2, 2, 3, 3, 1, 1, 2}
	wantArchived := []bool{false, false, false, false, false, true, true, true}
	for i, e := range entries {
		if e.Turn != wantTurns[i] || e.Archived != wantArchived[i] {
			t.Errorf("entry %d = turn %d archived %v, want turn %d archived %v", i, e.Turn, e.Archived, wantTurns[i], wantArchived[i])
		}
	}
	only2, _, err := ReadTurnRange(dir, 2, 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(only2) != 4 {
		t.Fatalf("turn 2 entries = %d, want 3 transcript + 1 archived", len(only2))
	}
	for _, e := range only2 {
		if e.Turn != 2 {
			t.Errorf("turn 2 read returned turn %d", e.Turn)
		}
	}
}

// TestReadTurnRangeMissingAndBroken checks a chat with no transcript yet, a
// missing archive and an unreadable transcript.
func TestReadTurnRangeMissingAndBroken(t *testing.T) {
	dir := t.TempDir()
	if err := WriteMeta(dir, Meta{Turn: 2}); err != nil {
		t.Fatal(err)
	}
	entries, maxTurn, err := ReadTurnRange(dir, 1, 2)
	if err != nil || len(entries) != 0 || maxTurn != 2 {
		t.Fatalf("empty chat read = %d entries, max %d, err %v; want 0, 2, nil", len(entries), maxTurn, err)
	}
	if err := os.WriteFile(filepath.Join(dir, transcriptFile), []byte("not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := ReadTurnRange(dir, 1, 2); err == nil {
		t.Fatal("a corrupt transcript read returned no error")
	}
}

// TestTurnNumbersAndShownPrompt checks the shared turn numbering and prompt
// view: a context block is dropped, a context-only or harness message does
// not open a turn, and numbering counts back from the store's last turn.
func TestTurnNumbersAndShownPrompt(t *testing.T) {
	ctx := message.NewText("<context>big</context>\nhello there")
	onlyCtx := message.NewText("<context>only</context>")
	note := message.NewText("[harness] turn 1 | context 1 tokens")
	reply := message.NewText("hi")
	reply.Role = message.RoleAssistant
	items := []*message.Message{ctx, reply, note, onlyCtx}
	turns := TurnNumbers(items, 5)
	want := []int{5, 5, 5, 5}
	for i, got := range turns {
		if got != want[i] {
			t.Errorf("turn %d = %d, want %d", i, got, want[i])
		}
	}
	if got := ShownPrompt(ctx); got != "hello there" {
		t.Errorf("ShownPrompt(context prompt) = %q", got)
	}
	if got := ShownPrompt(onlyCtx); got != "" {
		t.Errorf("ShownPrompt(context only) = %q, want empty", got)
	}
	if got := ShownPrompt(note); got != "" {
		t.Errorf("ShownPrompt(harness note) = %q, want empty", got)
	}
	if got := StripContextBlock("<context>x</context>\nkept"); got != "kept" {
		t.Errorf("StripContextBlock = %q", got)
	}
	if got := StripContextBlock("plain"); got != "plain" {
		t.Errorf("StripContextBlock(plain) = %q", got)
	}
}
