package app

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/microsoft/agent-framework-go/tool"

	"yy/internal/transcript"
)

// writeChatArchive puts archived entries for a chat on disk as the
// compaction archive leaves them.
func writeChatArchive(t *testing.T, sid string, lines ...string) {
	t.Helper()
	dir := sessionDirOf(t, sid)
	body := strings.Join(lines, "\n") + "\n"
	writeTestFile(t, filepath.Join(dir, transcript.ArchiveFile), body)
}

// chatReadSession writes the chat the read tests use: turn 1 is archived,
// turn 2 starts with a <context> block, turn 3 has a tool call and result.
func chatReadSession(t *testing.T) {
	t.Helper()
	now := time.Now()
	writeSearchSession(t, "s-read", "Read chat", false, now, 3,
		`{"role":"user","contents":[{"type":"text","text":"<context>huge context block</context>\nfirst zebra question"}]},`+
			`{"role":"assistant","id":"1","contents":[{"type":"text","text":"first zebra answer"}]},`+
			`{"role":"user","contents":[{"type":"text","text":"second question"}]},`+
			`{"role":"assistant","id":"2","contents":[{"type":"text","text":"second answer"},`+
			`{"type":"functionCall","callID":"c1","name":"read_file","arguments":"{\"path\":\"a.txt\"}"}]},`+
			`{"role":"tool","contents":[{"type":"functionResult","callID":"c1","result":"tool body text"}]}`)
	writeChatArchive(t, "s-read",
		`{"turn":1,"hash":"h1","message":{"role":"user","contents":[{"type":"text","text":"archived first question"}]}}`,
		`{"turn":1,"hash":"h2","message":{"role":"assistant","id":"0","contents":[{"type":"text","text":"archived first answer"}]}}`)
}

// TestSearchChatsReadTurns checks search_chats' chat_id mode: a search hit's
// chat id and turn read the full turns back, from transcript.json and the
// compaction archive, stripping <context> unless asked and summarizing tool
// calls only with include_tools.
func TestSearchChatsReadTurns(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	chatReadSession(t)

	// A search hit names the chat and turn; the read mode then returns the
	// whole turn, not a 160-rune snippet.
	hit := callSearchChats(t, a, `{"query":"zebra"}`)
	if !strings.Contains(hit, "chat s-read, turn 2") {
		t.Fatalf("search hit = %q, want chat s-read, turn 2", hit)
	}
	out := callSearchChats(t, a, `{"chat_id":"s-read","from_turn":2,"to_turn":2}`)
	for _, want := range []string{
		"Chat s-read (Read chat), turns 2-2 of 3:",
		"--- turn 2 (transcript) ---",
		"user: first zebra question",
		"assistant: first zebra answer",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("read turn 2 = %q, want %q", out, want)
		}
	}
	if strings.Contains(out, "huge context block") {
		t.Fatalf("read turn 2 kept the <context> block by default: %q", out)
	}
	if strings.Contains(out, "archived first") {
		t.Fatalf("read turn 2 included archived turn 1: %q", out)
	}

	if out := callSearchChats(t, a, `{"chat_id":"s-read","from_turn":2,"to_turn":2,"include_context":true}`); !strings.Contains(out, "huge context block") || !strings.Contains(out, "user: <context>huge context block</context>\nfirst zebra question") {
		t.Fatalf("include_context did not keep the block: %q", out)
	}

	// Archived turns are merged in and marked.
	out = callSearchChats(t, a, `{"chat_id":"s-read","from_turn":1,"to_turn":1}`)
	for _, want := range []string{"--- turn 1 (archived) ---", "user: archived first question", "assistant: archived first answer"} {
		if !strings.Contains(out, want) {
			t.Fatalf("read archived turn 1 = %q, want %q", out, want)
		}
	}

	// Default range: from turn 1, three turns.
	out = callSearchChats(t, a, `{"chat_id":"s-read"}`)
	if !strings.Contains(out, "turns 1-3 of 3:") || !strings.Contains(out, "--- turn 3 (transcript) ---") {
		t.Fatalf("default read = %q, want turns 1-3", out)
	}
	if strings.Contains(out, "tool call:") || strings.Contains(out, "tool result:") {
		t.Fatalf("tool data showed without include_tools: %q", out)
	}
	out = callSearchChats(t, a, `{"chat_id":"s-read","from_turn":3,"to_turn":3,"include_tools":true}`)
	for _, want := range []string{"assistant: second answer", "tool call: read_file", `{"path":"a.txt"}`, "tool result: tool body text"} {
		if !strings.Contains(out, want) {
			t.Fatalf("include_tools read turn 3 = %q, want %q", out, want)
		}
	}
}

// TestSearchChatsReadTurnsBoundaries checks the read mode's edge cases: a
// missing or deleted chat, an invalid id, negative or reversed turns, out of
// range turns clamped, the 10-turn cap, side chats and a chat with no turns.
func TestSearchChatsReadTurnsBoundaries(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	now := time.Now()
	chatReadSession(t)
	writeSearchSession(t, "s-side-read", "Side read", true, now.Add(-time.Minute), 1,
		`{"role":"user","contents":[{"type":"text","text":"side only text"}]}`)
	writeSearchSession(t, "s-empty", "Empty chat", false, now.Add(-2*time.Minute), 0, ``)
	writeSearchSession(t, "s-notes", "Notes only", false, now.Add(-3*time.Minute), 1,
		`{"role":"user","contents":[{"type":"text","text":"[harness] turn 1 | context 1 tokens"}]}`)
	writeSearchSession(t, "s-many", "Many turns", false, now.Add(-4*time.Minute), 15, ``)
	var arch []string
	for turn := 1; turn <= 15; turn++ {
		arch = append(arch, `{"turn":`+strconv.Itoa(turn)+`,"hash":"h`+strconv.Itoa(turn)+`","message":{"role":"user","contents":[{"type":"text","text":"many turn `+strconv.Itoa(turn)+`"}]}}`)
	}
	writeChatArchive(t, "s-many", arch...)

	// A chat planted just outside the sessions folder: a chat_id that escapes
	// the folder must be refused as an invalid id, never read.
	root, rerr := transcript.RootDir()
	if rerr != nil {
		t.Fatal(rerr)
	}
	escapeDir := filepath.Join(filepath.Dir(root), "escape")
	writeTestFile(t, filepath.Join(escapeDir, "transcript.json"), `{"items":[{"role":"user","contents":[{"type":"text","text":"escaped chat body"}]}]}`)
	if err := transcript.WriteMeta(escapeDir, transcript.Meta{Title: "Escape chat", Turn: 1}); err != nil {
		t.Fatal(err)
	}

	ft := a.searchChatsTool().(tool.FuncTool)
	call := func(args string) (string, error) {
		out, err := ft.Call(context.Background(), args)
		s, _ := out.(string)
		return s, err
	}
	errCases := []struct {
		name string
		args string
		want string
	}{
		{"parent path chat", `{"chat_id":"../escape"}`, "invalid chat id"},
		{"windows separator", `{"chat_id":"..\\escape"}`, "invalid chat id"},
		{"drive colon", `{"chat_id":"c:escape"}`, "invalid chat id"},
		{"missing chat", `{"chat_id":"s-nope"}`, "no chat with id"},
		{"negative from", `{"chat_id":"s-read","from_turn":-1}`, "must not be negative"},
		{"negative to", `{"chat_id":"s-read","from_turn":1,"to_turn":-2}`, "must not be negative"},
		{"reversed range", `{"chat_id":"s-read","from_turn":3,"to_turn":1}`, "before from_turn"},
		{"side chat", `{"chat_id":"s-side-read"}`, "side chat"},
	}
	for _, tc := range errCases {
		if _, err := call(tc.args); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: err = %v, want %q", tc.name, err, tc.want)
		}
	}
	if out, err := call(`{"chat_id":"s-side-read","include_side":true}`); err != nil || !strings.Contains(out, "side only text") {
		t.Errorf("side chat with include_side = %q, %v", out, err)
	}

	if out, err := call(`{"chat_id":"s-read","from_turn":2,"to_turn":99}`); err != nil || !strings.Contains(out, "turns 2-3 of 3:") {
		t.Errorf("to_turn past the end = %q, %v; want it clamped to turn 3", out, err)
	}
	if out, err := call(`{"chat_id":"s-read","from_turn":10,"to_turn":12}`); err != nil || !strings.Contains(out, "has turns 1-3; nothing to read for turns 10-12") {
		t.Errorf("from_turn past the end = %q, %v", out, err)
	}
	if out, err := call(`{"chat_id":"s-many","from_turn":1,"to_turn":50}`); err != nil || !strings.Contains(out, "turns 1-10 of 15:") || strings.Contains(out, "many turn 11") {
		t.Errorf("long range = %q, %v; want it capped at 10 turns", out, err)
	}
	if out, err := call(`{"chat_id":"s-empty"}`); err != nil || !strings.Contains(out, "has no turns yet") {
		t.Errorf("empty chat = %q, %v", out, err)
	}
	if out, err := call(`{"chat_id":"s-notes","from_turn":1,"to_turn":1}`); err != nil || !strings.Contains(out, "--- turn 1 (transcript) ---\n(no text)") {
		t.Errorf("harness-only chat = %q, %v", out, err)
	}

	// A deleted chat is refused like a missing one.
	if err := os.RemoveAll(sessionDirOf(t, "s-side-read")); err != nil {
		t.Fatal(err)
	}
	if _, err := call(`{"chat_id":"s-side-read","include_side":true}`); err == nil || !strings.Contains(err.Error(), "no chat with id") {
		t.Errorf("deleted chat err = %v, want no chat with id", err)
	}
}

// TestSearchChatsReadTurnsLongOutputSaved checks the 8000-rune cap: a longer
// turn range comes back truncated with the omission marker, and the full
// range is saved under the current chat's outputs folder with its path in
// the result.
func TestSearchChatsReadTurnsLongOutputSaved(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	if a.cur == nil || a.cur.sid == "" {
		t.Fatal("the test app has no current chat")
	}
	long := strings.Repeat("long-prompt-", 800)
	writeSearchSession(t, "s-long", "Long chat", false, time.Now(), 1,
		`{"role":"user","contents":[{"type":"text","text":`+strconv.Quote(long)+`}]},`+
			`{"role":"assistant","id":"1","contents":[{"type":"text","text":"long answer tail-marker"}]}`)

	ft := a.searchChatsTool().(tool.FuncTool)
	ctx := context.WithValue(context.Background(), runKey{}, &runContext{sessionID: a.cur.sid, turn: 1})
	res, err := ft.Call(ctx, `{"chat_id":"s-long","from_turn":1,"to_turn":1}`)
	if err != nil {
		t.Fatalf("long read: %v", err)
	}
	out, _ := res.(string)
	if !strings.Contains(out, "characters omitted") {
		t.Fatalf("long read is not capped: %d chars", len([]rune(out)))
	}
	if !strings.Contains(out, "[full turns saved to ") {
		t.Fatalf("long read does not name the saved file: %q", out)
	}
	if n := len([]rune(out)); n > 8500 {
		t.Fatalf("long read returned %d runes, want about the 8000 cap plus the saved path", n)
	}
	files, _ := filepath.Glob(filepath.Join(sessionDirOf(t, a.cur.sid), "outputs", "search-chats-*.txt"))
	if len(files) != 1 {
		t.Fatalf("saved outputs = %v, want one search-chats-*.txt under the current chat", files)
	}
	raw, err := os.ReadFile(files[0])
	if err != nil {
		t.Fatal(err)
	}
	full := string(raw)
	if !strings.Contains(full, long) || !strings.Contains(full, "long answer tail-marker") {
		t.Fatalf("saved range lost text: %d bytes", len(full))
	}

	// Without a run context there is no chat folder to save to: the reply is
	// capped and names no saved file.
	out = callSearchChats(t, a, `{"chat_id":"s-long","from_turn":1,"to_turn":1}`)
	if !strings.Contains(out, "characters omitted") || strings.Contains(out, "[full turns saved to ") {
		t.Fatalf("long read without a chat folder = %q", out)
	}
}
