package app

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

// openChatRows is how many chats the sidebar shows: one "Open chat" button
// per row (the list item around it repeats the name), none in the thread
// header.
func openChatRows(tt *ui.Tester) int {
	n := 0
	for _, ai := range tt.AccessAll() {
		if ai.Role == ui.RoleButton && ai.Name == "Open chat" {
			n++
		}
	}
	return n
}

// TestSidebarFilterMatchesTitles types in the sidebar search box: only the
// chats whose title holds the text stay, in either case or a Chinese
// substring; a filter with no match says so, clearing brings every chat
// back, and Escape empties the box and leaves it.
func TestSidebarFilterMatchesTitles(t *testing.T) {
	a, tt := newSidebarWindow(t)
	first := a.convs.Peek()[0]
	first.title.Set("World news")
	second := a.newConversation()
	second.title.Set("图标 review")
	third := a.newConversation()
	third.title.Set("Daily notes")
	tt.Frame()
	if got := openChatRows(tt); got != 3 {
		t.Fatalf("the sidebar shows %d chats before filtering, want 3", got)
	}

	if err := tt.Focus("Search chats"); err != nil {
		t.Fatal(err)
	}
	tt.Type("wor")
	if got := openChatRows(tt); got != 1 {
		t.Fatalf("filtering for wor shows %d chats, want 1: %q", got, tt.Texts())
	}
	if !tt.HasText("World news") {
		t.Fatalf("the matching chat is hidden: %q", tt.Texts())
	}
	if tt.HasText("图标 review") || tt.HasText("Daily notes") {
		t.Fatalf("chats that do not match stayed: %q", tt.Texts())
	}

	// Upper case matches the same chat.
	a.chatFilter.Set("WORLD")
	tt.Frame()
	if got := openChatRows(tt); got != 1 || !tt.HasText("World news") {
		t.Fatalf("the upper-case filter showed %d chats: %q", got, tt.Texts())
	}

	// A Chinese substring finds its chat.
	a.chatFilter.Set("图标")
	tt.Frame()
	if got := openChatRows(tt); got != 1 || !tt.HasText("图标 review") {
		t.Fatalf("the Chinese filter showed %d chats: %q", got, tt.Texts())
	}
	if tt.HasText("Daily notes") {
		t.Fatalf("a chat without the Chinese text stayed: %q", tt.Texts())
	}

	// No match says so instead of leaving the list blank.
	a.chatFilter.Set("zzzz")
	tt.Frame()
	if got := openChatRows(tt); got != 0 {
		t.Fatalf("a filter with no match showed %d chats", got)
	}
	if !tt.HasText("No chats match") {
		t.Fatalf("a filter with no match said nothing: %q", tt.Texts())
	}

	// Clearing brings every chat back.
	a.chatFilter.Set("")
	tt.Frame()
	if got := openChatRows(tt); got != 3 {
		t.Fatalf("clearing the filter shows %d chats, want 3", got)
	}
	for _, title := range []string{"World news", "图标 review", "Daily notes"} {
		if !tt.HasText(title) {
			t.Fatalf("%q did not come back: %q", title, tt.Texts())
		}
	}

	// Escape clears the box and leaves it.
	if err := tt.Focus("Search chats"); err != nil {
		t.Fatal(err)
	}
	tt.Type("daily")
	if got := openChatRows(tt); got != 1 || !tt.HasText("Daily notes") {
		t.Fatalf("typing daily showed %d chats: %q", got, tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	if q := a.chatFilter.Get(); q != "" {
		t.Fatalf("Escape left %q in the filter", q)
	}
	if tt.Focused("Search chats") {
		t.Fatal("Escape left the focus in the search box")
	}
	if got := openChatRows(tt); got != 3 {
		t.Fatalf("Escape left %d chats, want all 3", got)
	}
	if tt.HasText("No chats match") {
		t.Fatalf("the no-match line stayed after Escape: %q", tt.Texts())
	}
}

// TestSidebarFilterCoversProjectChats filters across the whole sidebar: a
// project whose chat matches is shown with the chat unfolded, while projects
// with no matching chat (or no chats) and their chats go away until the box
// is emptied.
func TestSidebarFilterCoversProjectChats(t *testing.T) {
	a, tt := newSidebarWindow(t)
	alpha := a.newProject("Alpha", `C:\Users\you\Documents\alpha`)
	beta := a.newProject("Beta", `C:\Users\you\Documents\beta`)
	a.newProject("Gamma", `C:\Users\you\Documents\gamma`)
	first := a.convs.Peek()[0]
	first.title.Set("Widget work")
	first.proj = alpha.id
	second := a.newConversation()
	second.title.Set("Notes")
	second.proj = beta.id
	third := a.newConversation()
	third.title.Set("Widget plan")
	a.refreshChats()
	alpha.open.Set(false)
	tt.Frame()
	if !tt.HasText("Notes") || !tt.HasText("Gamma") {
		t.Fatalf("the unfiltered sidebar lacks its chats or projects: %q", tt.Texts())
	}

	if err := tt.Focus("Search chats"); err != nil {
		t.Fatal(err)
	}
	tt.Type("widget")
	if got := openChatRows(tt); got != 2 {
		t.Fatalf("filtering for widget shows %d chats, want 2: %q", got, tt.Texts())
	}
	if !tt.HasText("Widget work") || !tt.HasText("Widget plan") || !tt.HasText("Alpha") {
		t.Fatalf("a matching project or chat is missing: %q", tt.Texts())
	}
	if tt.HasText("Notes") || tt.HasText("Beta") || tt.HasText("Gamma") {
		t.Fatalf("a project or chat without a match stayed: %q", tt.Texts())
	}

	// A project's own name is not a chat title: matching it finds nothing.
	a.chatFilter.Set("Beta")
	tt.Frame()
	if got := openChatRows(tt); got != 0 || !tt.HasText("No chats match") {
		t.Fatalf("filtering by a project name showed %d chats: %q", got, tt.Texts())
	}

	// Escape clears the filter: the folded project and the others come back.
	tt.Key(0, ui.KeyEscape)
	if got := openChatRows(tt); got != 2 {
		t.Fatalf("after Escape the sidebar shows %d chats, want 2 (Alpha stays folded)", got)
	}
	for _, text := range []string{"Alpha", "Beta", "Gamma", "Notes", "Widget plan"} {
		if !tt.HasText(text) {
			t.Fatalf("%q did not come back after Escape: %q", text, tt.Texts())
		}
	}
}

// TestSidebarFilterDoesNotTouchDisk filters a chat whose title was changed
// in memory only, so the match proves the filter reads memory; the chat's
// transcript.json is left with the same size and modification time.
func TestSidebarFilterDoesNotTouchDisk(t *testing.T) {
	isolateProfile(t)
	_, baseURL := newFakeModel(t, modelTurn{text: "hi"})
	cfg := config{BaseURL: baseURL, APIKey: "test", Model: "gpt-4.1-mini", Theme: "dark", Approval: "auto"}
	a := newTestApp(t, cfg)
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()
	sendPrompt(t, tt, "hello")
	waitTurnDone(t, tt, a, 2)
	tt.Frame()

	path := filepath.Join(sessionDirOf(t, a.cur.sid), "transcript.json")
	before, err := os.Stat(path)
	if err != nil {
		t.Fatalf("no transcript on disk: %v", err)
	}
	// The title changes in memory only: meta.json on disk still says hello.
	a.cur.title.Set("图标 tool")
	tt.Frame()
	if err := tt.Focus("Search chats"); err != nil {
		t.Fatal(err)
	}
	tt.Type("图标")
	if got := openChatRows(tt); got != 1 || !tt.HasText("图标 tool") {
		t.Fatalf("the in-memory title did not match: %d rows, %q", got, tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	if err := tt.Focus("Search chats"); err != nil {
		t.Fatal(err)
	}
	tt.Type("zzz")
	if !tt.HasText("No chats match") {
		t.Fatalf("a filter with no match said nothing: %q", tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()

	after, err := os.Stat(path)
	if err != nil {
		t.Fatalf("transcript.json went away: %v", err)
	}
	if !after.ModTime().Equal(before.ModTime()) || after.Size() != before.Size() {
		t.Fatalf("filtering changed transcript.json: %v/%d -> %v/%d",
			before.ModTime(), before.Size(), after.ModTime(), after.Size())
	}
}
