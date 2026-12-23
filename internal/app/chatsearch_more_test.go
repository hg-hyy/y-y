package app

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"yy/internal/transcript"
)

// TestSearchTermsAndPhrases checks the query syntax: unquoted words are AND
// terms, a quoted phrase is one term that must appear as written.
func TestSearchTermsAndPhrases(t *testing.T) {
	if got := strings.Join(searchTerms(`widget "plan ready" 中文`), "|"); got != "widget|plan ready|中文" {
		t.Fatalf("searchTerms = %q", got)
	}
	isolateProfile(t)
	a, _ := searchWindow(t)
	now := time.Now()
	writeSearchSession(t, "s-and", "And chat", false, now, 1,
		`{"role":"user","contents":[{"type":"text","text":"the widget plan ready is here"}]}`)
	writeSearchSession(t, "s-half", "Half chat", false, now.Add(-time.Minute), 1,
		`{"role":"user","contents":[{"type":"text","text":"only the widget here"}]}`)

	hits, _, err := a.searchChats("widget plan", searchOptions{})
	if err != nil || len(hits) != 1 || hits[0].sid != "s-and" {
		t.Fatalf("AND search = %+v err %v, want only the chat with both words", hits, err)
	}
	hits, _, err = a.searchChats(`"plan ready"`, searchOptions{})
	if err != nil || len(hits) != 1 || hits[0].sid != "s-and" {
		t.Fatalf("phrase search = %+v err %v, want the chat with the phrase", hits, err)
	}
	if hits, _, _ := a.searchChats(`"ready plan"`, searchOptions{}); len(hits) != 0 {
		t.Fatalf("reversed phrase matched: %+v", hits)
	}
}

// TestSearchIncludesTitles checks that a chat whose title matches gets a
// title hit of its own, even when its text does not match.
func TestSearchIncludesTitles(t *testing.T) {
	isolateProfile(t)
	a, tt := searchWindow(t)
	now := time.Now()
	writeSearchSession(t, "s-title", "Zebra handbook", false, now, 1,
		`{"role":"user","contents":[{"type":"text","text":"unrelated words"}]}`)
	hits, _, err := a.searchChats("zebra", searchOptions{})
	if err != nil || len(hits) != 1 || !hits[0].titleHit || hits[0].turn != 0 {
		t.Fatalf("title search = %+v err %v, want one title hit", hits, err)
	}
	if line := searchHitLine(hits[0]); !strings.Contains(line, "Zebra handbook · title · ") {
		t.Fatalf("title hit line = %q", line)
	}
	sendPrompt(t, tt, "/search zebra")
	waitSearchIdle(t, tt, a)
	if !tt.HasText("Zebra handbook · title · ") {
		t.Fatalf("the panel does not show the title hit: %v", tt.Texts())
	}
	if err := tt.Focus("Ask a follow up"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if a.searchUI().open.Peek() {
		t.Fatal("Enter on a title hit left the panel open")
	}
}

// TestSearchMultipleHitsPerText checks that one long text contributes up to
// three snippets, each with the matched terms highlighted.
func TestSearchMultipleHitsPerText(t *testing.T) {
	isolateProfile(t)
	a, _ := searchWindow(t)
	now := time.Now()
	text := strings.Repeat("zebra here and ", 1) + strings.Repeat("x", 120) +
		" zebra again " + strings.Repeat("y", 120) + " zebra third " + strings.Repeat("z", 120) + " zebra fourth"
	writeSearchSession(t, "s-multi", "Multi chat", false, now, 1,
		`{"role":"user","contents":[{"type":"text","text":"q"}]},`+
			`{"role":"assistant","id":"1","contents":[{"type":"text","text":`+fmt.Sprintf("%q", text)+`}]}`)
	hits, _, err := a.searchChats("zebra", searchOptions{})
	if err != nil || len(hits) != searchMaxPerText {
		t.Fatalf("multi-hit search = %d hits (%+v) err %v, want %d", len(hits), hits, err, searchMaxPerText)
	}
	for i, h := range hits {
		if len(h.spans) == 0 {
			t.Fatalf("hit %d has no highlight spans: %+v", i, h)
		}
		parts := searchHighlight(h)
		var joined strings.Builder
		for _, sp := range parts {
			joined.WriteString(sp.Text)
		}
		if joined.String() != searchHitLine(h) {
			t.Fatalf("highlight text = %q, want %q", joined.String(), searchHitLine(h))
		}
	}
}

// TestSearchCapsFooterAndCloseClears checks the hit cap (200 kept of 210),
// the footer totals and that closing the panel drops the hits.
func TestSearchCapsFooterAndCloseClears(t *testing.T) {
	isolateProfile(t)
	a, tt := searchWindow(t)
	now := time.Now()
	for i := 0; i < 70; i++ {
		writeSearchSession(t, fmt.Sprintf("s-cap-%02d", i), fmt.Sprintf("Cap %02d", i), false,
			now.Add(-time.Duration(i)*time.Minute), 1,
			`{"role":"user","contents":[{"type":"text","text":"q"}]},`+
				`{"role":"assistant","id":"1","contents":[{"type":"text","text":"zebra one zebra two zebra three"}]}`)
	}
	sendPrompt(t, tt, "/search zebra")
	waitSearchIdle(t, tt, a)
	st := a.searchUI()
	if got := len(st.hits.Peek()); got != searchMaxHits {
		t.Fatalf("kept hits = %d, want %d", got, searchMaxHits)
	}
	if !tt.HasText("Showing first 200 of 210 matches.") {
		t.Fatalf("footer lacks the cap note: %v", tt.Texts())
	}
	a.closeSearchPanel()
	tt.Frame()
	if st.open.Peek() || len(st.hits.Peek()) != 0 || st.sel.Peek() != 0 || st.footer.Peek() != "" {
		t.Fatalf("closeSearchPanel left state behind: open=%v hits=%d sel=%d footer=%q",
			st.open.Peek(), len(st.hits.Peek()), st.sel.Peek(), st.footer.Peek())
	}
	if rows := searchPanelRows(tt); rows != 0 {
		t.Fatalf("the panel still shows %d rows after close", rows)
	}
}

// TestSearchCancelDropsLateResult checks that closing the panel while a scan
// runs cancels it and the late result does not reopen the panel.
func TestSearchCancelDropsLateResult(t *testing.T) {
	isolateProfile(t)
	a, tt := searchWindow(t)
	now := time.Now()
	for i := 0; i < 40; i++ {
		writeSearchSession(t, fmt.Sprintf("s-late-%02d", i), fmt.Sprintf("Late %02d", i), false,
			now.Add(-time.Duration(i)*time.Minute), 1,
			`{"role":"user","contents":[{"type":"text","text":"late zebra needle"}]}`)
	}
	sendPrompt(t, tt, "/search zebra")
	a.closeSearchPanel()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		if !a.searchUI().scanning.Peek() {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	time.Sleep(30 * time.Millisecond)
	tt.Frame()
	st := a.searchUI()
	if st.open.Peek() || len(st.hits.Peek()) != 0 {
		t.Fatalf("a cancelled search reopened the panel: open=%v hits=%d", st.open.Peek(), len(st.hits.Peek()))
	}
}

// TestSearchArchiveAfterCompaction checks that messages archived before
// compaction stay searchable with their turn number, are marked archived,
// are not duplicated when archived twice, and that opening one says the
// turn was compacted.
func TestSearchArchiveAfterCompaction(t *testing.T) {
	isolateProfile(t)
	now := time.Now()
	dir := sessionDirOf(t, "s-arch")
	writeSearchSession(t, "s-arch", "Arch chat", false, now, 3,
		`{"role":"user","contents":[{"type":"text","text":"old question"}]},`+
			`{"role":"assistant","id":"1","contents":[{"type":"text","text":"the zebra was archived"}]},`+
			`{"role":"user","contents":[{"type":"text","text":"new question"}]},`+
			`{"role":"assistant","id":"2","contents":[{"type":"text","text":"recent answer"}]}`)
	items, err := transcript.ReadItems(dir)
	if err != nil {
		t.Fatal(err)
	}
	turns := turnNumbers(items, 3)
	if turns[1] != 2 || turns[3] != 3 {
		t.Fatalf("turn numbers = %v, want the archived reply at turn 2", turns)
	}
	if added, err := transcript.ArchiveItems(dir, items, turns); err != nil || added != 4 {
		t.Fatalf("ArchiveItems = %d, %v, want 4", added, err)
	}
	if added, err := transcript.ArchiveItems(dir, items, turns); err != nil || added != 0 {
		t.Fatalf("second ArchiveItems = %d, %v, want 0 (idempotent)", added, err)
	}
	// Simulate compaction: transcript.json now holds only the newest turn,
	// and the window is opened after that so turn 2 is out of it.
	writeTestFile(t, filepath.Join(dir, "transcript.json"),
		`{"items":[{"role":"user","contents":[{"type":"text","text":"new question"}]},`+
			`{"role":"assistant","id":"2","contents":[{"type":"text","text":"recent answer"}]}]}`)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	tt := ui.NewTester(a.view, 1200, 760)
	defer tt.Close()
	tt.Frame()
	if a.cur == nil || a.cur.sid != "s-arch" {
		t.Fatalf("the restored chat is not on show: %v", a.cur)
	}

	hits, _, err := a.searchChats("zebra", searchOptions{})
	if err != nil || len(hits) != 1 || !hits[0].archived || hits[0].turn != 2 {
		t.Fatalf("archived search = %+v err %v, want one archived hit at turn 2", hits, err)
	}
	if line := searchHitLine(hits[0]); !strings.Contains(line, "turn 2") || !strings.Contains(line, "archived") {
		t.Fatalf("archived hit line = %q", line)
	}
	sendPrompt(t, tt, "/search zebra")
	waitSearchIdle(t, tt, a)
	if err := tt.Focus("Ask a follow up"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if reply := lastReplyText(a); !strings.Contains(reply, "compacted") {
		t.Fatalf("opening an archived hit did not explain the jump: %q", reply)
	}
}

// TestSearchPrunedOutputsOnlyWithTools checks that saved pruned tool
// outputs are searched only with --tools, while journal.jsonl is not.
func TestSearchPrunedOutputsOnlyWithTools(t *testing.T) {
	isolateProfile(t)
	a, _ := searchWindow(t)
	now := time.Now()
	dir := sessionDirOf(t, "s-out")
	writeSearchSession(t, "s-out", "Out chat", false, now, 1,
		`{"role":"user","contents":[{"type":"text","text":"run it"}]}`)
	writeTestFile(t, filepath.Join(dir, "outputs", "pruned-c1.txt"), "zebra saved output\n")
	writeTestFile(t, filepath.Join(dir, "journal.jsonl"), `{"detail":"zebra journal entry"}`+"\n")

	hits, _, err := a.searchChats("zebra", searchOptions{})
	if err != nil || len(hits) != 0 {
		t.Fatalf("default search = %+v err %v, want no output/journal matches", hits, err)
	}
	hits, _, err = a.searchChats("zebra", searchOptions{tools: true})
	if err != nil || len(hits) != 1 || !hits[0].output {
		t.Fatalf("search --tools = %+v err %v, want one saved-output hit", hits, err)
	}
	if line := searchHitLine(hits[0]); !strings.Contains(line, "saved output") || !strings.Contains(line, "zebra") {
		t.Fatalf("output hit line = %q", line)
	}
}

// TestSearchPanelGroupsAndCollapse checks the per-chat headers, folding a
// chat's rows, and that selection movement skips a folded chat.
func TestSearchPanelGroupsAndCollapse(t *testing.T) {
	isolateProfile(t)
	a, tt := searchWindow(t)
	now := time.Now()
	writeSearchSession(t, "s-g1", "Group one", false, now, 1,
		`{"role":"user","contents":[{"type":"text","text":"zebra first"}]}`)
	writeSearchSession(t, "s-g2", "Group two", false, now.Add(-time.Minute), 1,
		`{"role":"user","contents":[{"type":"text","text":"zebra second"}]}`)
	sendPrompt(t, tt, "/search zebra")
	waitSearchIdle(t, tt, a)
	if !tt.HasText("Group one (1)") || !tt.HasText("Group two (1)") {
		t.Fatalf("the panel lacks the group headers: %v", tt.Texts())
	}
	if rows := searchPanelRows(tt); rows != 2 {
		t.Fatalf("rows before folding = %d, want 2", rows)
	}
	a.toggleSearchGroup("s-g1")
	tt.Frame()
	if rows := searchPanelRows(tt); rows != 1 {
		t.Fatalf("rows after folding one group = %d, want 1", rows)
	}
	if err := tt.Focus("Ask a follow up"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyDown)
	tt.Frame()
	if sel := a.searchUI().sel.Peek(); sel != 1 {
		t.Fatalf("selection after Down with the first group folded = %d, want 1", sel)
	}
	a.toggleSearchGroup("s-g1")
	tt.Frame()
	if rows := searchPanelRows(tt); rows != 2 {
		t.Fatalf("rows after unfolding = %d, want 2", rows)
	}
}
