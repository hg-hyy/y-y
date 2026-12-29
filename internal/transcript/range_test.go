package transcript

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/microsoft/agent-framework-go/message"

	"yy/internal/shown"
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

// TestUserTextStripsExpandedFiles checks the search and display view of a
// user message: file blocks expanded from @mentions and attachments are
// dropped, typed text is kept, and text that only looks like a block stays.
func TestUserTextStripsExpandedFiles(t *testing.T) {
	block := "File `notes.md`:\n```md\n# notes\n```"
	multi := "File `a.go`:\n```go\npackage a\n```\n\nFile `b.go`:\n```go\npackage b\n```"
	cases := []struct {
		name, in, want string
	}{
		{"typed with one block", "summarize this\n" + block, "summarize this"},
		{"typed with two blocks", "compare these\n" + multi, "compare these"},
		{"blocks only", block, ""},
		{"plain text", "just a question", "just a question"},
		{"inline fence", "explain this ```x``` please", "explain this ```x``` please"},
		{"block then typed text", block + "\nwhat does it do", block + "\nwhat does it do"},
		{"fence inside file", "read it\nFile `doc.md`:\n```md\nbefore\n```md\ninside\n```\nafter\n```", "read it"},
		{"handover mention with ask-first note", "@handover.md\n" + block + "\n\n" + shown.NotePrefix + "Ask the person first.", "@handover.md"},
		{"note inside file content", "read it\nFile `doc.md`:\n```md\nbefore\n\n" + shown.NotePrefix + "inside\n```", "read it"},
		{"note without a file block", "@handover.md\n\n" + shown.NotePrefix + "just a note", "@handover.md\n\n" + shown.NotePrefix + "just a note"},
	}
	for _, c := range cases {
		if got := StripExpandedFiles(c.in); got != c.want {
			t.Errorf("%s: StripExpandedFiles = %q, want %q", c.name, got, c.want)
		}
	}
	user := message.NewText("<context>ctx</context>\ncheck this\n" + block)
	if got := UserText(user); got != "check this" {
		t.Errorf("UserText = %q, want the typed text without the block", got)
	}
	handover := message.NewText("<context>ctx</context>\n@handover.md\n" + block + "\n\n" + shown.NotePrefix + "Ask the person first.")
	if got := UserText(handover); got != "@handover.md" {
		t.Errorf("UserText(handover) = %q, want the typed mention only", got)
	}
	attachOnly := message.NewText(block)
	if got := UserText(attachOnly); got != "" {
		t.Errorf("UserText(attachment only) = %q, want empty", got)
	}
	reply := message.NewText("answer")
	reply.Role = message.RoleAssistant
	note := message.NewText("[harness] turn 1 | context 1 tokens")
	if got := ShownUserCount([]*message.Message{user, attachOnly, reply, note, nil}); got != 2 {
		t.Errorf("ShownUserCount = %d, want 2 (typed and attachment-only prompts count, replies and notes do not)", got)
	}
}
