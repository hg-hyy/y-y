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

// writeSearchSession puts a chat's transcript.json and meta.json on disk, as
// a chat that ran earlier would have left them.
func writeSearchSession(t *testing.T, sid, title string, side bool, updated time.Time, turn int, items string) {
	t.Helper()
	dir := sessionDirOf(t, sid)
	writeTestFile(t, filepath.Join(dir, "transcript.json"), `{"items":[`+items+`]}`)
	if err := transcript.WriteMeta(dir, transcript.Meta{
		Title: title, Side: side, Turn: turn, CreatedAt: updated, UpdatedAt: updated,
	}); err != nil {
		t.Fatal(err)
	}
}

// waitSearchIdle frames the window until a background /search scan has
// finished and posted its result.
func waitSearchIdle(t *testing.T, tt *ui.Tester, a *app) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		if !a.searchUI().scanning.Peek() {
			tt.Frame()
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("search did not finish in 5s")
}

// searchWindow opens a window to run /search in.
func searchWindow(t *testing.T) (*app, *ui.Tester) {
	t.Helper()
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	tt := ui.NewTester(a.view, 1200, 760)
	t.Cleanup(tt.Close)
	tt.Frame()
	return a, tt
}

// searchPanelRows counts the rows of the /search results panel.
func searchPanelRows(tt *ui.Tester) int {
	n := 0
	for _, ai := range tt.AccessAll() {
		if ai.Name == "Open search result" {
			n++
		}
	}
	return n
}

// TestChatSearchGroupsHitsByChat covers /search's result lines: grouped by
// chat, each "chat title · turn N · snippet", with Up and Down picking a row
// and Escape closing the panel.
func TestChatSearchGroupsHitsByChat(t *testing.T) {
	isolateProfile(t)
	a, tt := searchWindow(t)
	now := time.Now()
	writeSearchSession(t, "s-alpha", "Alpha notes", false, now, 2,
		`{"role":"user","contents":[{"type":"text","text":"first question about widget"}]},`+
			`{"role":"assistant","id":"1","contents":[{"type":"text","text":"the widget plan is ready"}]},`+
			`{"role":"user","contents":[{"type":"text","text":"second question"}]},`+
			`{"role":"assistant","id":"2","contents":[{"type":"text","text":"nothing here"}]}`)
	writeSearchSession(t, "s-beta", "Beta log", false, now.Add(-time.Hour), 1,
		`{"role":"user","contents":[{"type":"text","text":"widget again"}]},`+
			`{"role":"assistant","id":"3","contents":[{"type":"text","text":"answer two"}]}`)
	writeSearchSession(t, "s-gamma", "Gamma notes", false, now.Add(-2*time.Hour), 1,
		`{"role":"user","contents":[{"type":"text","text":"unrelated text"}]}`)

	sendPrompt(t, tt, "/search widget")
	waitSearchIdle(t, tt, a)
	hits := a.searchUI().hits.Peek()
	if len(hits) != 3 {
		t.Fatalf("hits = %d (%+v), want 3", len(hits), hits)
	}
	want := []struct {
		title string
		turn  int
	}{
		{"Alpha notes", 1}, {"Alpha notes", 1}, {"Beta log", 1},
	}
	for i, w := range want {
		if hits[i].title != w.title || hits[i].turn != w.turn {
			t.Fatalf("hit %d = %s turn %d, want %s turn %d", i, hits[i].title, hits[i].turn, w.title, w.turn)
		}
		if !strings.Contains(strings.ToLower(hits[i].snippet), "widget") {
			t.Fatalf("hit %d snippet = %q, want the matched words", i, hits[i].snippet)
		}
	}
	line := searchHitLine(hits[0])
	if !strings.HasPrefix(line, "Alpha notes · turn 1 · ") || !strings.Contains(line, "widget") {
		t.Fatalf("hit line = %q", line)
	}
	if !tt.HasText(line) {
		t.Fatalf("the panel does not show %q", line)
	}
	if !tt.HasText(searchHitLine(hits[2])) {
		t.Fatalf("the panel does not show the second chat's hit: %v", tt.Texts())
	}
	if searchPanelRows(tt) < len(hits) {
		t.Fatalf("the panel shows %d rows, want %d", searchPanelRows(tt), len(hits))
	}

	if err := tt.Focus("Ask a follow up"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyDown)
	tt.Frame()
	if got := a.searchUI().sel.Peek(); got != 1 {
		t.Fatalf("selection after Down = %d, want 1", got)
	}
	tt.Key(0, ui.KeyUp)
	tt.Frame()
	if got := a.searchUI().sel.Peek(); got != 0 {
		t.Fatalf("selection after Up = %d, want 0", got)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.searchUI().open.Peek() {
		t.Fatal("Escape left the search panel open")
	}
	if rows := searchPanelRows(tt); rows != 0 {
		t.Fatalf("the panel still shows %d rows after Escape", rows)
	}
}

// TestChatSearchSkipsSideChatsUnlessAll checks that a side chat is left out
// of /search unless --all is given.
func TestChatSearchSkipsSideChatsUnlessAll(t *testing.T) {
	isolateProfile(t)
	a, tt := searchWindow(t)
	now := time.Now()
	writeSearchSession(t, "s-main", "Main chat", false, now, 1,
		`{"role":"user","contents":[{"type":"text","text":"the secret word is here"}]}`)
	writeSearchSession(t, "s-side", "Side chat", true, now.Add(-time.Minute), 1,
		`{"role":"user","contents":[{"type":"text","text":"the secret word is there"}]}`)

	hits, skipped, err := a.searchChats("secret", searchOptions{})
	if err != nil || skipped != 0 || len(hits) != 1 || hits[0].title != "Main chat" {
		t.Fatalf("default search = %+v skipped %d err %v, want only the main chat", hits, skipped, err)
	}
	hits, _, err = a.searchChats("secret", searchOptions{all: true})
	if err != nil || len(hits) != 2 {
		t.Fatalf("search --all = %+v err %v, want both chats", hits, err)
	}

	sendPrompt(t, tt, "/search secret")
	waitSearchIdle(t, tt, a)
	if got := len(a.searchUI().hits.Peek()); got != 1 {
		t.Fatalf("/search secret = %d hits, want 1", got)
	}
	sendPrompt(t, tt, "/search secret --all")
	waitSearchIdle(t, tt, a)
	if got := len(a.searchUI().hits.Peek()); got != 2 {
		t.Fatalf("/search secret --all = %d hits, want 2", got)
	}
	if !tt.HasText("Side chat · turn 1 · ") || !tt.HasText("Main chat · turn 1 · ") {
		t.Fatalf("the panel lacks a chat's hit: %v", tt.Texts())
	}
}

// TestChatSearchSkipsBadTranscripts checks that an unreadable transcript is
// skipped without touching it or stopping the scan, and that the result says
// how many were skipped.
func TestChatSearchSkipsBadTranscripts(t *testing.T) {
	isolateProfile(t)
	a, tt := searchWindow(t)
	now := time.Now()
	writeSearchSession(t, "s-good", "Good chat", false, now, 1,
		`{"role":"user","contents":[{"type":"text","text":"the needle is here"}]}`)
	badDir := sessionDirOf(t, "s-broken")
	badPath := filepath.Join(badDir, "transcript.json")
	writeTestFile(t, badPath, `{not json at all`)
	if err := transcript.WriteMeta(badDir, transcript.Meta{
		Title: "Broken chat", Turn: 1, CreatedAt: now.Add(-time.Minute), UpdatedAt: now.Add(-time.Minute),
	}); err != nil {
		t.Fatal(err)
	}

	hits, skipped, err := a.searchChats("needle", searchOptions{})
	if err != nil || len(hits) != 1 || skipped != 1 {
		t.Fatalf("search = %+v skipped %d err %v, want 1 hit and 1 skipped", hits, skipped, err)
	}
	if raw, rerr := os.ReadFile(badPath); rerr != nil || string(raw) != `{not json at all` {
		t.Fatalf("the bad transcript was touched: %q %v", raw, rerr)
	}

	sendPrompt(t, tt, "/search needle")
	waitSearchIdle(t, tt, a)
	if !tt.HasText("Skipped 1 unreadable chat(s).") {
		t.Fatalf("the panel does not say a chat was skipped: %v", tt.Texts())
	}
	sendPrompt(t, tt, "/search nothingmatches")
	waitSearchIdle(t, tt, a)
	if reply := lastReplyText(a); !strings.Contains(reply, "No chat matches") || !strings.Contains(reply, "Skipped 1 unreadable chat") {
		t.Fatalf("no-match reply = %q", reply)
	}
}

// TestChatSearchUsageAndNoMatch checks /search with no words and with no
// match: both answer in the chat instead of leaving an empty list.
func TestChatSearchUsageAndNoMatch(t *testing.T) {
	isolateProfile(t)
	a, tt := searchWindow(t)
	writeSearchSession(t, "s-one", "One chat", false, time.Now(), 1,
		`{"role":"user","contents":[{"type":"text","text":"hello world"}]}`)

	sendPrompt(t, tt, "/search")
	waitSearchIdle(t, tt, a)
	if reply := lastReplyText(a); !strings.Contains(reply, "Usage: /search") {
		t.Fatalf("/search with no words = %q", reply)
	}
	sendPrompt(t, tt, "/search --all")
	waitSearchIdle(t, tt, a)
	if reply := lastReplyText(a); !strings.Contains(reply, "Usage: /search") {
		t.Fatalf("/search with flags only = %q", reply)
	}
	sendPrompt(t, tt, "/search zebra")
	waitSearchIdle(t, tt, a)
	if reply := lastReplyText(a); !strings.Contains(reply, `No chat matches "zebra".`) {
		t.Fatalf("/search with no hit = %q", reply)
	}
	if a.searchUI().open.Peek() || searchPanelRows(tt) != 0 {
		t.Fatal("an empty result left the panel open")
	}
}

// TestChatSearchEnterJumpsToTurn checks that Enter on a result scrolls the
// thread to the hit's turn.
func TestChatSearchEnterJumpsToTurn(t *testing.T) {
	isolateProfile(t)
	now := time.Now()
	writeSearchSession(t, "s-jump", "Jump chat", false, now, 2,
		`{"role":"user","contents":[{"type":"text","text":"first question"}]},`+
			`{"role":"assistant","id":"1","contents":[{"type":"text","text":"first answer"}]},`+
			`{"role":"user","contents":[{"type":"text","text":"second question"}]},`+
			`{"role":"assistant","id":"2","contents":[{"type":"text","text":"the zebra answer"}]}`)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	tt := ui.NewTester(a.view, 1200, 760)
	defer tt.Close()
	tt.Frame()
	if a.cur == nil || a.cur.sid != "s-jump" {
		t.Fatalf("the restored chat is not on show: %v", a.cur)
	}

	sendPrompt(t, tt, "/search zebra")
	waitSearchIdle(t, tt, a)
	hits := a.searchUI().hits.Peek()
	if len(hits) != 1 || hits[0].turn != 2 {
		t.Fatalf("hits = %+v, want one in turn 2", hits)
	}
	if !a.pinned {
		t.Fatal("the thread should start pinned to its end")
	}
	if err := tt.Focus("Ask a follow up"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if a.searchUI().open.Peek() {
		t.Fatal("Enter left the search panel open")
	}
	if a.pinned {
		t.Fatal("Enter did not jump to the hit's turn")
	}
}

// TestChatSearchJumpOpensAnotherChat checks that a hit in another chat
// opens that chat and lands on its turn.
func TestChatSearchJumpOpensAnotherChat(t *testing.T) {
	isolateProfile(t)
	now := time.Now()
	writeSearchSession(t, "s-old", "Old chat", false, now.Add(-time.Hour), 1,
		`{"role":"user","contents":[{"type":"text","text":"old question"}]},`+
			`{"role":"assistant","id":"1","contents":[{"type":"text","text":"the zebra lives here"}]}`)
	writeSearchSession(t, "s-new", "New chat", false, now, 1,
		`{"role":"user","contents":[{"type":"text","text":"new question"}]},`+
			`{"role":"assistant","id":"2","contents":[{"type":"text","text":"plain answer"}]}`)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	tt := ui.NewTester(a.view, 1200, 760)
	defer tt.Close()
	tt.Frame()
	if a.cur == nil || a.cur.sid != "s-new" {
		t.Fatalf("the newest chat is not on show: %v", a.cur)
	}

	sendPrompt(t, tt, "/search zebra")
	waitSearchIdle(t, tt, a)
	if hits := a.searchUI().hits.Peek(); len(hits) != 1 || hits[0].title != "Old chat" {
		t.Fatalf("hits = %+v, want the old chat's match", hits)
	}
	if err := tt.Focus("Ask a follow up"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyEnter)
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		if a.cur != nil && a.cur.sid == "s-old" && !a.pinned {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if a.cur == nil || a.cur.sid != "s-old" {
		t.Fatalf("Enter opened %v, want the old chat", a.cur)
	}
	if a.pinned {
		t.Fatal("Enter did not jump to the hit's turn in the other chat")
	}
	if a.searchUI().open.Peek() {
		t.Fatal("the search panel stayed open after the jump")
	}
}

// TestChatSearchNeverMatchesToolData checks that tool calls, tool results
// and saved outputs are out of scope however the search is run: only what
// the person saw (titles, their messages, replies and artifact names) is
// matched, and --tools is no longer a flag but a query word.
func TestChatSearchNeverMatchesToolData(t *testing.T) {
	isolateProfile(t)
	a, tt := searchWindow(t)
	now := time.Now()
	writeSearchSession(t, "s-tools", "Tool chat", false, now, 1,
		`{"role":"user","contents":[{"type":"text","text":"look at the file"}]},`+
			`{"role":"assistant","id":"1","contents":[{"type":"functionCall","callID":"c1","name":"read_file","arguments":"{\"path\":\"zebra.txt\"}"}]},`+
			`{"role":"tool","contents":[{"type":"functionResult","callID":"c1","result":"zebra tool output"}]},`+
			`{"role":"assistant","id":"2","contents":[{"type":"text","text":"done reading"}]}`)

	for _, opt := range []searchOptions{{}, {all: true}} {
		hits, _, err := a.searchChats("zebra", opt)
		if err != nil || len(hits) != 0 {
			t.Fatalf("search %+v = %+v err %v, want no tool matches", opt, hits, err)
		}
	}
	hits, _, err := a.searchChats("done reading", searchOptions{})
	if err != nil || len(hits) != 1 || hits[0].turn != 1 {
		t.Fatalf("search for the answer = %+v err %v", hits, err)
	}

	sendPrompt(t, tt, "/search zebra")
	waitSearchIdle(t, tt, a)
	if reply := lastReplyText(a); !strings.Contains(reply, "No chat matches") {
		t.Fatalf("/search zebra = %q", reply)
	}
	// --tools is not a flag any more: it is just a word in the query.
	if q, _ := parseSearchArgs("zebra --tools"); !strings.Contains(q, "--tools") {
		t.Fatalf("parseSearchArgs dropped --tools: %q", q)
	}
	sendPrompt(t, tt, "/search zebra --tools")
	waitSearchIdle(t, tt, a)
	if got := len(a.searchUI().hits.Peek()); got != 0 {
		t.Fatalf("/search zebra --tools = %d hits, want 0", got)
	}
}

// TestChatSearchSnippet checks the snippet around a match: a window of a few
// characters either side, whitespace squeezed, ellipses where it was cut.
func TestChatSearchSnippet(t *testing.T) {
	text := "alpha beta\n\ngamma  delta\n" + strings.Repeat("x", 200) + " needle " + strings.Repeat("y", 200)
	snip, ok := searchSnippet(text, "NEEDLE")
	if !ok {
		t.Fatal("the snippet did not find the words")
	}
	if !strings.HasPrefix(snip, "…") || !strings.HasSuffix(snip, "…") {
		t.Fatalf("a cut snippet = %q, want ellipses at both ends", snip)
	}
	if strings.Contains(snip, "\n") || strings.Contains(snip, "  ") {
		t.Fatalf("the snippet kept its whitespace: %q", snip)
	}
	if !strings.Contains(snip, "needle") {
		t.Fatalf("the snippet lacks the words: %q", snip)
	}
	if _, ok := searchSnippet(text, "missing"); ok {
		t.Fatal("searchSnippet matched words that are not there")
	}
	short, ok := searchSnippet("图标 review", "图标")
	if !ok || short != "图标 review" {
		t.Fatalf("a Chinese match = %q ok %v", short, ok)
	}
}

// TestChatSearchIsFast searches 42 chats of about 1 MB in total, the size of
// a real profile, and wants the scan under 200 ms (2 s under -race, whose
// instrumentation slows every scan several times over).
func TestChatSearchIsFast(t *testing.T) {
	isolateProfile(t)
	a, _ := searchWindow(t)
	now := time.Now()
	base := strings.Repeat("lorem ipsum dolor sit amet consectetur adipiscing elit ", 30)
	for i := 0; i < 42; i++ {
		var b strings.Builder
		for turn := 1; turn <= 8; turn++ {
			if turn > 1 {
				b.WriteString(",")
			}
			fmt.Fprintf(&b, `{"role":"user","contents":[{"type":"text","text":"question %d %s"}]},`, turn, base)
			word := "answer"
			if i == 0 && turn == 8 {
				word = "needle answer"
			}
			fmt.Fprintf(&b, `{"role":"assistant","id":"%d","contents":[{"type":"text","text":"%s %d %s"}]}`, turn, word, turn, base)
		}
		writeSearchSession(t, fmt.Sprintf("s-perf-%02d", i), fmt.Sprintf("Chat %02d", i), false,
			now.Add(-time.Duration(i)*time.Minute), 8, b.String())
	}

	if _, _, err := a.searchChats("needle", searchOptions{}); err != nil { // warm up
		t.Fatal(err)
	}
	elapsed := time.Hour
	// Best of 5: a busy machine can stall one or two runs while the scan
	// itself stays well under the 200ms target.
	for i := 0; i < 5; i++ {
		start := time.Now()
		hits, skipped, err := a.searchChats("needle", searchOptions{})
		if d := time.Since(start); d < elapsed {
			elapsed = d
		}
		if err != nil || skipped != 0 || len(hits) != 1 || hits[0].turn != 8 {
			t.Fatalf("search = %+v skipped %d err %v", hits, skipped, err)
		}
	}
	budget := 200 * time.Millisecond
	if raceEnabled {
		budget = 2 * time.Second
	}
	if elapsed > budget {
		t.Fatalf("searching 42 chats took %v, want under %v", elapsed, budget)
	}
}
