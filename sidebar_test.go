package main

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// newSidebarWindow opens a window with a few chats to test the list's own
// controls against.
func newSidebarWindow(t *testing.T) (*app, *ui.Tester) {
	t.Helper()
	t.Setenv("APPDATA", t.TempDir())
	a := newApp(config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	tt := ui.NewTester(a.view, 1200, 760)
	t.Cleanup(tt.Close)
	tt.Frame()
	return a, tt
}

// TestSidebarResize drags the divider between the list and the chat.
func TestSidebarResize(t *testing.T) {
	a, tt := newSidebarWindow(t)
	if got := a.sidebarW.Peek(); got != 252 {
		t.Fatalf("the list opens %v wide", got)
	}
	// The sidebar's grip is centered on the divider at 252.
	tt.Drag(ui.Point{X: 252, Y: 300}, ui.Point{X: 292, Y: 300})
	tt.Frame()
	if got := a.sidebarW.Peek(); got != 292 {
		t.Fatalf("dragged the list to %v, want 292", got)
	}
	// It stops short of swallowing the chat.
	tt.Drag(ui.Point{X: 292, Y: 300}, ui.Point{X: 1200, Y: 300})
	tt.Frame()
	if got := a.sidebarW.Peek(); got != 420 {
		t.Fatalf("the list grew to %v, want its 420 maximum", got)
	}
}

// TestSidebarFootStaysPut keeps the mark and the settings below the chat
// list, whichever chat is open.
func TestSidebarFootStaysPut(t *testing.T) {
	a, tt := newSidebarWindow(t)
	theme, ok := tt.AccessNamed("Theme")
	if !ok {
		t.Fatal("no theme mark at the foot of the list")
	}
	a.newChat()
	tt.Frame()
	after, ok := tt.AccessNamed("Theme")
	if !ok {
		t.Fatal("the theme mark went away with a new chat")
	}
	if theme.Bounds.Y != after.Bounds.Y {
		t.Fatalf("the foot moved from %v to %v", theme.Bounds.Y, after.Bounds.Y)
	}
}

// TestChatMenuRenames takes a chat's own menu to rename it.
func TestChatMenuRenames(t *testing.T) {
	a, tt := newSidebarWindow(t)
	c := a.convs.Peek()[0]
	c.title.Set("A chat")
	tt.Frame()

	// The menu is a hover control on the row.
	if err := tt.Hover("Open chat"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("Chat options"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	for _, item := range []string{"Rename…", "Pin to top", "Delete"} {
		if _, ok := tt.Find(item); !ok {
			t.Fatalf("no %q in the chat menu: %q", item, tt.Texts())
		}
	}
	if err := tt.Click("Rename…"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("Rename the chat") {
		t.Fatalf("the rename dialog did not open: %q", tt.Texts())
	}
	a.convRenameText.Set("Renamed chat")
	if err := tt.Click("Save"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := c.title.Peek(); got != "Renamed chat" {
		t.Fatalf("the chat is named %q", got)
	}
}

// TestChatMenuPins keeps a pinned chat at the top of the list.
func TestChatMenuPins(t *testing.T) {
	a, tt := newSidebarWindow(t)
	first := a.convs.Peek()[0]
	last := a.convs.Peek()[len(a.convs.Peek())-1]
	a.pinConversation(last)
	tt.Frame()
	if got := a.chats.Peek()[0]; got != last {
		t.Fatalf("the pinned chat is not first: %v", got != last)
	}
	a.pinConversation(last)
	tt.Frame()
	if got := a.chats.Peek()[0]; got != first {
		t.Fatalf("unpinning did not restore the order")
	}
}

// TestChatMenuDeletes takes a chat out of the list, and opens another when
// the one gone was on show.
func TestChatMenuDeletes(t *testing.T) {
	a, tt := newSidebarWindow(t)
	c := a.cur
	a.pinConversation(c)
	if err := tt.Hover("Open chat"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("Chat options"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("Delete"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.conversationByID(c.id) != nil {
		t.Fatal("the chat is still in the list")
	}
	if a.cur == c || a.cur == nil {
		t.Fatal("no other chat was opened")
	}
	if n := len(a.convs.Peek()); n != 1 {
		t.Fatalf("%d chats left, want 1", n)
	}
}

// deleteProjectChat takes a chat under p through the real hover menu.
func deleteProjectChat(t *testing.T, tt *ui.Tester, title string) {
	t.Helper()
	if err := tt.Hover(title); err != nil {
		t.Fatalf("hover %q: %v", title, err)
	}
	tt.Frame()
	if err := tt.Click("Chat options"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("Delete"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
}

// TestDeleteProjectChatLeavesProjectEmpty deletes a project's only chat. A
// fresh chat may be made to keep the window occupied, but it must not come
// back in the project just emptied - that looks like the delete did nothing.
func TestDeleteProjectChatLeavesProjectEmpty(t *testing.T) {
	a, tt := newSidebarWindow(t)
	p := a.newProject("yy", `C:\Users\you\Documents\yy`)
	c := a.convs.Peek()[0]
	c.title.Set("Project chat")
	c.proj = p.id
	a.refreshChats()
	tt.Frame()

	deleteProjectChat(t, tt, "Project chat")
	if a.conversationByID(c.id) != nil {
		t.Fatal("the deleted chat is still there")
	}
	if got := len(a.chatsIn(p.id)); got != 0 {
		t.Fatalf("the project has %d chats after deleting its only one", got)
	}
	for _, x := range a.convs.Peek() {
		if x.proj == p.id {
			t.Fatalf("a fresh chat reappeared in the emptied project: %q", x.title.Peek())
		}
	}
}

// TestDeleteProjectChatKeepsSibling makes sure deleting one of a project's
// chats stays in that project instead of jumping to another one.
func TestDeleteProjectChatKeepsSibling(t *testing.T) {
	a, tt := newSidebarWindow(t)
	p := a.newProject("yy", `C:\Users\you\Documents\yy`)
	first := a.convs.Peek()[0]
	first.title.Set("First")
	first.proj = p.id
	second := a.newConversation()
	second.title.Set("Second")
	second.proj = p.id
	a.refreshChats()
	tt.Frame()

	deleteProjectChat(t, tt, "First")
	if a.conversationByID(first.id) != nil {
		t.Fatal("the deleted chat is still there")
	}
	if got := len(a.chatsIn(p.id)); got != 1 {
		t.Fatalf("the project has %d chats, want 1", got)
	}
	if a.cur != second {
		t.Fatal("did not stay in the project's other chat")
	}
	if a.projID.Peek() != p.id {
		t.Fatal("left the project after deleting one of its chats")
	}
}

// TestNewProjectStartsEmpty keeps a folder from making a chat the moment it
// becomes a project: the blank chat stays in CHATS until asked for.
func TestNewProjectStartsEmpty(t *testing.T) {
	a, _ := newSidebarWindow(t)
	p := a.newProject("yy", `C:\Users\you\Documents\yy`)
	a.selectProject(p)
	if got := len(a.chatsIn(p.id)); got != 0 {
		t.Fatalf("a brand new project has %d chats, want 0", got)
	}
	if a.cur.proj != 0 {
		t.Fatal("the blank chat was moved into the new project unbidden")
	}
}

// TestNewChatReusesBlank keeps deleting a project's last chat and starting a
// new one from leaving two "New chat" rows: the blank one is reused.
func TestNewChatReusesBlank(t *testing.T) {
	a, _ := newSidebarWindow(t)
	p := a.newProject("yy", `C:\Users\you\Documents\yy`)
	c := a.convs.Peek()[0]
	c.proj = p.id
	a.refreshChats()
	a.deleteConversation(c)

	a.selectProject(p)
	a.newChat()
	if got := len(a.convs.Peek()); got != 1 {
		t.Fatalf("%d chats after delete then new, want 1", got)
	}
	if got := len(a.chatsIn(p.id)); got != 1 {
		t.Fatalf("the project has %d chats, want 1", got)
	}
	if a.cur == nil || a.cur.proj != p.id {
		t.Fatal("the new chat is not the project's")
	}
}

// TestGroupFolds folds RECENT and PROJECTS from their titles.
func TestGroupFolds(t *testing.T) {
	a, tt := newSidebarWindow(t)
	p := a.newProject("yy", `C:/Users/you/Documents/yy`)
	c := a.convs.Peek()[0]
	c.proj = p.id
	a.refreshChats()
	tt.Frame()
	if !a.recentOpen.Peek() || !a.projectsOpen.Peek() {
		t.Fatal("groups should start open")
	}
	if err := tt.Click("Toggle RECENT"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("Toggle PROJECTS"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.recentOpen.Peek() || a.projectsOpen.Peek() {
		t.Fatal("the group titles did not fold their groups")
	}
	if tt.HasText(c.title.Peek()) && !tt.HasText("yy") {
		t.Fatal("folded rows still show")
	}
}

// TestProjectRowFoldsChats clicks a project row to fold its chats.
func TestProjectRowFoldsChats(t *testing.T) {
	a, tt := newSidebarWindow(t)
	p := a.newProject("yy", `C:/Users/you/Documents/yy`)
	c := a.convs.Peek()[0]
	c.title.Set("Project chat")
	c.proj = p.id
	a.refreshChats()
	tt.Frame()
	if !p.open.Peek() {
		t.Fatal("a project should start expanded")
	}
	if err := tt.Click("Open project " + p.title()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if p.open.Peek() {
		t.Fatal("clicking the project did not fold its chats")
	}
	if err := tt.Click("Open project " + p.title()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !p.open.Peek() {
		t.Fatal("clicking again did not expand the project")
	}
}

// TestRecentJumpToProject opens a project's chat from RECENT and enters its
// project, expanding it so the chat is visible in its own group.
func TestRecentJumpToProject(t *testing.T) {
	a, tt := newSidebarWindow(t)
	p := a.newProject("yy", `C:/Users/you/Documents/yy`)
	c := a.convs.Peek()[0]
	c.title.Set("Project chat")
	c.proj = p.id
	p.open.Set(false) // folded, as if the user had closed it
	a.refreshChats()
	tt.Frame()

	// The only "Open chat" visible is the one in RECENT (project is folded).
	if err := tt.Click("Open chat"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.cur != c {
		t.Fatal("the recent chat did not open")
	}
	if a.projID.Peek() != p.id {
		t.Fatal("the window did not enter the chat's project")
	}
	if !p.open.Peek() {
		t.Fatal("the project did not expand to show the chat")
	}
}

// TestRecentJumpToPlainChat opens a chat from RECENT that is outside any
// project and keeps the window out of projects.
func TestRecentJumpToPlainChat(t *testing.T) {
	a, tt := newSidebarWindow(t)
	a.newProject("yy", `C:/Users/you/Documents/yy`)
	c := a.convs.Peek()[0]
	c.title.Set("Plain chat")
	a.refreshChats()
	a.selectProject(a.projects.Peek()[0])
	tt.Frame()
	if err := tt.Click("Open chat"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.cur != c {
		t.Fatal("the recent chat did not open")
	}
	if a.projID.Peek() != 0 {
		t.Fatal("the window stayed in a project for a chat outside projects")
	}
}

// TestChatsGroupFolds checks that CHATS folds from its own title, like the
// other two groups.
func TestChatsGroupFolds(t *testing.T) {
	a, tt := newSidebarWindow(t)
	if !a.chatsOpen.Peek() {
		t.Fatal("CHATS should start open")
	}
	if err := tt.Click("Toggle CHATS"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.chatsOpen.Peek() {
		t.Fatal("clicking the CHATS title did not fold it")
	}
	if err := tt.Click("Toggle CHATS"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.chatsOpen.Peek() {
		t.Fatal("clicking the CHATS title again did not unfold it")
	}
}

// TestThreeGroupsShareHeight checks that RECENT, PROJECTS and CHATS split
// the sidebar's room into three equal bands: their content scrollers should
// each take the same height, whatever they hold.
func TestThreeGroupsShareHeight(t *testing.T) {
	a, tt := newSidebarWindow(t)
	p := a.newProject("yy", `C:/Users/you/Documents/yy`)
	for i := 0; i < 8; i++ {
		c := a.newConversation()
		c.title.Set("Chat " + itoa(i))
		c.proj = p.id
	}
	a.refreshChats()
	tt.Frame()
	// Each group header, and the group beneath it, start at a fixed stride.
	rec, ok := tt.Find("Toggle RECENT")
	if !ok {
		t.Fatal("no RECENT header")
	}
	proj, ok := tt.Find("Toggle PROJECTS")
	if !ok {
		t.Fatal("no PROJECTS header")
	}
	chats, ok := tt.Find("Toggle CHATS")
	if !ok {
		t.Fatal("no CHATS header")
	}
	if rec.Y >= proj.Y || proj.Y >= chats.Y {
		t.Fatalf("groups out of order: %v, %v, %v", rec.Y, proj.Y, chats.Y)
	}
	// All three titles are the same height as New chat (32), even though
	// PROJECTS carries an extra + button.
	if rec.H != 32 || proj.H != 32 || chats.H != 32 {
		t.Fatalf("title heights differ from New chat's 32: %v, %v, %v", rec.H, proj.H, chats.H)
	}
	// With three equal Grow(1) bands the PROJECTS header sits roughly
	// midway between RECENT and CHATS. A fixed MaxHeight would push it far
	// off that midpoint.
	mid := (rec.Y + chats.Y) / 2
	if proj.Y < mid-40 || proj.Y > mid+40 {
		t.Fatalf("PROJECTS at %v is not near the midpoint %v of RECENT and CHATS", proj.Y, mid)
	}
}

// TestProjectRowHasNoPath checks that a project row shows only its name, not
// the folder path underneath it.
func TestProjectRowHasNoPath(t *testing.T) {
	a, tt := newSidebarWindow(t)
	path := `C:/Users/you/Documents/long-folder-name`
	a.newProject("yy", path)
	tt.Frame()
	for _, text := range tt.Texts() {
		if strings.Contains(text, "long-folder-name") || strings.Contains(text, "Documents") {
			t.Fatalf("the project row still shows its path: %q", text)
		}
	}
}
