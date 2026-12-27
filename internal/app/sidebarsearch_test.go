package app

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"yy/internal/transcript"
)

// waitSidebarSearchIdle frames the window until the sidebar's chat-text
// scan has finished and put its matches up.
func waitSidebarSearchIdle(t *testing.T, tt *ui.Tester, a *app) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		if !a.sideSearchUI().scanning.Peek() {
			tt.Frame()
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("sidebar search did not finish in 5s")
}

// sidebarResultRows counts the chat-text matches the sidebar lists.
func sidebarResultRows(tt *ui.Tester) int {
	n := 0
	for _, ai := range tt.AccessAll() {
		if ai.Role == ui.RoleButton && ai.Name == "Open search result" {
			n++
		}
	}
	return n
}

// TestSidebarSearchFindsChatTextAcrossChats types in the sidebar search
// box: the list narrows by title, and after the pause the chat text of every
// chat (including one inside a folded project) is scanned, the matching
// turns are listed with their chat and snippet, and picking one opens its
// chat and lands there.
func TestSidebarSearchFindsChatTextAcrossChats(t *testing.T) {
	isolateProfile(t)
	a, tt := newSidebarWindow(t)
	now := time.Now()
	first := a.convs.Peek()[0]
	first.title.Set("Alpha notes")
	writeSearchSession(t, first.sid, "Alpha notes", false, now, 1,
		`{"role":"user","contents":[{"type":"text","text":"ordinary notes only"}]}`)
	second := a.newConversation()
	second.title.Set("Beta log")
	writeSearchSession(t, second.sid, "Beta log", false, now, 1,
		`{"role":"user","contents":[{"type":"text","text":"the zebra escaped from the garden"}]},`+
			`{"role":"assistant","id":"1","contents":[{"type":"text","text":"following zebra tracks"}]}`)
	gamma := a.newProject("Gamma", `C:\Users\you\Documents\gamma`)
	third := a.newConversationIn(gamma.id)
	third.title.Set("Gamma plans")
	writeSearchSession(t, third.sid, "Gamma plans", false, now, 1,
		`{"role":"user","contents":[{"type":"text","text":"walrus budget review"}]}`)
	gamma.open.Set(false)
	a.refreshChats()
	tt.Frame()
	if a.cur != first {
		t.Fatalf("first chat is not on show at start: %v", a.cur)
	}

	if err := tt.Focus("Search chats"); err != nil {
		t.Fatal(err)
	}
	tt.Type("zebra")
	tt.Advance(sidebarSearchDelay + 20*time.Millisecond)
	waitSidebarSearchIdle(t, tt, a)
	if rows := sidebarResultRows(tt); rows != 2 {
		t.Fatalf("typing zebra lists %d chat-text matches, want 2: %q", rows, tt.Texts())
	}
	if !tt.HasText("Beta log") || !tt.HasText("escaped from the garden") {
		t.Fatalf("the chat-text match lacks its chat or snippet: %q", tt.Texts())
	}
	if got := openChatRows(tt); got != 0 {
		t.Fatalf("title filter kept %d chats without a title match: %q", got, tt.Texts())
	}

	// Picking a match opens that chat.
	if err := tt.Click("Open search result"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.cur != second {
		t.Fatalf("clicking the match opened %v, want Beta log", a.cur)
	}

	// Escape empties the box; a chat inside a folded project is searched too.
	if err := tt.Focus("Search chats"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.chatFilter.Get() != "" || sidebarResultRows(tt) != 0 {
		t.Fatalf("Escape left query %q and %d matches", a.chatFilter.Get(), sidebarResultRows(tt))
	}
	if err := tt.Focus("Search chats"); err != nil {
		t.Fatal(err)
	}
	tt.Type("walrus")
	tt.Advance(sidebarSearchDelay + 20*time.Millisecond)
	waitSidebarSearchIdle(t, tt, a)
	if rows := sidebarResultRows(tt); rows != 1 || !tt.HasText("Gamma plans") {
		t.Fatalf("walrus shows %d matches: %q", rows, tt.Texts())
	}
	if err := tt.Click("Open search result"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.cur != third || a.projID.Get() != gamma.id {
		t.Fatalf("clicking the project match opened %v in project %d, want Gamma plans in %d",
			a.cur, a.projID.Get(), gamma.id)
	}
}

// TestSidebarSearchTitleMatchIsNotListedAsContent checks a chat found by
// its title stays in the chat list only: the scan's title hit is not listed
// a second time under the chat-text matches, and the no-match line yields
// when content matches exist.
func TestSidebarSearchTitleMatchIsNotListedAsContent(t *testing.T) {
	isolateProfile(t)
	a, tt := newSidebarWindow(t)
	first := a.convs.Peek()[0]
	first.title.Set("Zebra handbook")
	writeSearchSession(t, first.sid, "Zebra handbook", false, time.Now(), 1,
		`{"role":"user","contents":[{"type":"text","text":"plain message"}]}`)
	tt.Frame()

	if err := tt.Focus("Search chats"); err != nil {
		t.Fatal(err)
	}
	tt.Type("zebra")
	tt.Advance(sidebarSearchDelay + 20*time.Millisecond)
	waitSidebarSearchIdle(t, tt, a)
	if got := openChatRows(tt); got != 1 {
		t.Fatalf("title filter shows %d chats, want 1: %q", got, tt.Texts())
	}
	if !tt.HasText("Zebra handbook") {
		t.Fatalf("the title match is hidden: %q", tt.Texts())
	}
	if rows := sidebarResultRows(tt); rows != 0 {
		t.Fatalf("a title match was listed as %d chat-text matches: %q", rows, tt.Texts())
	}
	if tt.HasText("IN CHATS") || tt.HasText("聊天内容") {
		t.Fatalf("the chat-text heading showed with no content match: %q", tt.Texts())
	}
	if tt.HasText("No chats match") {
		t.Fatalf("the no-match line showed over a title match: %q", tt.Texts())
	}
}

// TestSidebarSearchEscapeDropsResults checks a new keystroke drops the old
// matches at once and Escape cancels the pending scan so nothing revives
// after the pause.
func TestSidebarSearchEscapeDropsResults(t *testing.T) {
	isolateProfile(t)
	a, tt := newSidebarWindow(t)
	first := a.convs.Peek()[0]
	first.title.Set("Alpha notes")
	writeSearchSession(t, first.sid, "Alpha notes", false, time.Now(), 1,
		`{"role":"user","contents":[{"type":"text","text":"the zebra escaped"}]}`)
	tt.Frame()

	if err := tt.Focus("Search chats"); err != nil {
		t.Fatal(err)
	}
	tt.Type("zebra")
	tt.Advance(sidebarSearchDelay + 20*time.Millisecond)
	waitSidebarSearchIdle(t, tt, a)
	if rows := sidebarResultRows(tt); rows == 0 {
		t.Fatalf("zebra found no chat-text match: %q", tt.Texts())
	}

	// Typing more drops the old matches before the new scan answers.
	tt.Type("x")
	if rows := sidebarResultRows(tt); rows != 0 {
		t.Fatalf("typing kept %d old matches", rows)
	}
	if !a.sideSearchUI().scanning.Peek() {
		t.Fatal("typing a new query did not start a scan")
	}

	// Escape clears the box, hides the block and cancels the wait.
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.chatFilter.Get() != "" {
		t.Fatalf("Escape left %q in the search box", a.chatFilter.Get())
	}
	if tt.Focused("Search chats") {
		t.Fatal("Escape left the focus in the search box")
	}
	st := a.sideSearchUI()
	if st.scanning.Peek() || len(st.hits.Peek()) != 0 || st.errText.Peek() != "" {
		t.Fatalf("Escape left the search busy: scanning=%v hits=%d err=%q",
			st.scanning.Peek(), len(st.hits.Peek()), st.errText.Peek())
	}
	tt.Advance(sidebarSearchDelay + 50*time.Millisecond)
	tt.Frame()
	if st.scanning.Peek() || len(st.hits.Peek()) != 0 {
		t.Fatalf("the cancelled scan revived after Escape: scanning=%v hits=%d",
			st.scanning.Peek(), len(st.hits.Peek()))
	}
	if sidebarResultRows(tt) != 0 || tt.HasText("IN CHATS") || tt.HasText("聊天内容") {
		t.Fatalf("the chat-text block stayed after Escape: %q", tt.Texts())
	}
}

// TestSidebarSearchListsArchivedTurns checks turns compacted out of the
// window stay searchable from the sidebar and carry the archived marker.
func TestSidebarSearchListsArchivedTurns(t *testing.T) {
	isolateProfile(t)
	a, tt := newSidebarWindow(t)
	first := a.convs.Peek()[0]
	first.title.Set("Archived notes")
	dir := sessionDirOf(t, first.sid)
	writeSearchSession(t, first.sid, "Archived notes", false, time.Now(), 3,
		`{"role":"user","contents":[{"type":"text","text":"old question"}]},`+
			`{"role":"assistant","id":"1","contents":[{"type":"text","text":"the zebra was archived"}]},`+
			`{"role":"user","contents":[{"type":"text","text":"new question"}]},`+
			`{"role":"assistant","id":"2","contents":[{"type":"text","text":"recent answer"}]}`)
	items, err := transcript.ReadItems(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := transcript.ArchiveItems(dir, items, turnNumbers(items, 3)); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, filepath.Join(dir, "transcript.json"),
		`{"items":[{"role":"user","contents":[{"type":"text","text":"new question"}]},`+
			`{"role":"assistant","id":"2","contents":[{"type":"text","text":"recent answer"}]}]}`)
	tt.Frame()

	if err := tt.Focus("Search chats"); err != nil {
		t.Fatal(err)
	}
	tt.Type("zebra")
	tt.Advance(sidebarSearchDelay + 20*time.Millisecond)
	waitSidebarSearchIdle(t, tt, a)
	hits := a.sideSearchUI().hits.Peek()
	if len(hits) != 1 || !hits[0].archived || hits[0].turn != 2 {
		t.Fatalf("sidebar hits = %+v, want one archived hit at turn 2", hits)
	}
	if rows := sidebarResultRows(tt); rows != 1 {
		t.Fatalf("archived match rows = %d, want 1: %q", rows, tt.Texts())
	}
	if !tt.HasText("archived") {
		t.Fatalf("the archived marker is missing: %q", tt.Texts())
	}
}
