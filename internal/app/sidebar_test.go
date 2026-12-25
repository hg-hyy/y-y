package app

import (
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// newSidebarWindow opens a window with a few chats to test the list's own
// controls against.
func newSidebarWindow(t *testing.T) (*app, *ui.Tester) {
	t.Helper()
	t.Setenv("APPDATA", t.TempDir())
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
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
	mark, ok := tt.AccessNamed("Settings")
	if !ok {
		t.Fatal("no settings mark at the foot of the list")
	}
	a.newChat()
	tt.Frame()
	after, ok := tt.AccessNamed("Settings")
	if !ok {
		t.Fatal("the settings mark went away with a new chat")
	}
	if mark.Bounds.Y != after.Bounds.Y {
		t.Fatalf("the foot moved from %v to %v", mark.Bounds.Y, after.Bounds.Y)
	}
}

// TestHoverKeepsChatRowHeight hovers a chat that shows a meter line: the
// meter stays and the row keeps its height, so the list below does not jump
// under the pointer.
func TestHoverKeepsChatRowHeight(t *testing.T) {
	isolateProfile(t)
	_, baseURL := newFakeModel(t, modelTurn{text: "hi", usage: &modelUsage{prompt: 1200, completion: 80}})
	cfg := config{BaseURL: baseURL, APIKey: "test", Model: "gpt-4.1-mini", Theme: "dark", Approval: "auto"}
	a := newTestApp(t, cfg)
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()
	sendPrompt(t, tt, "hello")
	waitTurnDone(t, tt, a, 2)
	tt.Frame()

	meter := a.convMeter(a.cur)
	if meter == "" {
		t.Fatal("the chat has no meter line")
	}
	before, ok := tt.Find("Open chat")
	if !ok {
		t.Fatalf("no chat row: %q", tt.Texts())
	}
	headBefore, ok := tt.Find("Toggle PROJECTS")
	if !ok {
		t.Fatal("no PROJECTS header")
	}
	if err := tt.Hover("Open chat"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	after, ok := tt.Find("Open chat")
	if !ok {
		t.Fatalf("the hovered chat row is gone: %q", tt.Texts())
	}
	headAfter, ok := tt.Find("Toggle PROJECTS")
	if !ok {
		t.Fatal("the PROJECTS header went away on hover")
	}
	if after.H != before.H {
		t.Fatalf("hovering changed the row height from %v to %v", before.H, after.H)
	}
	if headAfter.Y != headBefore.Y {
		t.Fatalf("hovering moved the list: PROJECTS from %v to %v", headBefore.Y, headAfter.Y)
	}
	if !tt.HasText(meter) {
		t.Fatalf("hovering hid the meter %q: %q", meter, tt.Texts())
	}
	if _, ok := tt.Find("Chat options"); !ok {
		t.Fatalf("no chat options on hover: %q", tt.Texts())
	}
}

// TestFoldedProjectsGiveChatsTheHeight folds PROJECTS below the chats: CHATS
// takes the room it leaves and shows all of its chats, with no five-chat cap.
func TestFoldedProjectsGiveChatsTheHeight(t *testing.T) {
	a, tt := newSidebarWindow(t)
	// The window opens with one chat; add six more so CHATS holds more than
	// the five the old RECENT band capped at.
	a.convs.Peek()[0].title.Set("Chat 0")
	for i := 1; i <= 6; i++ {
		c := a.newConversation()
		c.title.Set("Chat " + itoa(i))
	}
	tt.Frame()
	projBefore, ok := tt.Find("Toggle PROJECTS")
	if !ok {
		t.Fatal("no PROJECTS header")
	}
	chatsBefore, ok := tt.Find("Toggle CHATS")
	if !ok {
		t.Fatal("no CHATS header")
	}
	if chatsBefore.Y >= projBefore.Y {
		t.Fatalf("CHATS (%v) is not above PROJECTS (%v)", chatsBefore.Y, projBefore.Y)
	}
	if err := tt.Click("Toggle PROJECTS"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	chats, ok := tt.Find("Toggle CHATS")
	if !ok {
		t.Fatal("no CHATS header after folding PROJECTS")
	}
	proj, ok := tt.Find("Toggle PROJECTS")
	if !ok {
		t.Fatal("no PROJECTS header after folding it")
	}
	if proj.Y <= projBefore.Y+50 {
		t.Fatalf("CHATS did not take the folded PROJECTS room: PROJECTS stayed at %v (was %v)",
			proj.Y, projBefore.Y)
	}
	if got := len(a.chats.Peek()); got != 7 {
		t.Fatalf("CHATS holds %d chats, want all 7", got)
	}
	for _, c := range a.chats.Peek() {
		r, ok := tt.Find(c.title.Peek())
		if !ok {
			t.Fatalf("the chat %q is not shown: %q", c.title.Peek(), tt.Texts())
		}
		if r.Y < chats.Y+32 || r.Y+r.H > 760 {
			t.Fatalf("the chat %q at %v is outside CHATS (from %v)", c.title.Peek(), r, chats.Y+32)
		}
	}
}

// TestChatRowsCompactAndFullyClickable checks the chat rows sit close together
// and the whole row, time included, opens the chat; the right edge keeps
// clear of the scroll bar so it never covers the time or the menu.
func TestChatRowsCompactAndFullyClickable(t *testing.T) {
	a, tt := newSidebarWindow(t)
	second := a.newConversation()
	second.title.Set("Second chat")
	tt.Frame()
	var rows []ui.Rect
	for _, ai := range tt.AccessAll() {
		if ai.Name == "Open chat" {
			rows = append(rows, ai.Bounds)
		}
	}
	if len(rows) < 2 {
		t.Fatalf("found %d chat rows, want 2", len(rows))
	}
	if rows[0].Y > rows[1].Y {
		rows[0], rows[1] = rows[1], rows[0]
	}
	gap := rows[1].Y - (rows[0].Y + rows[0].H)
	if gap > 6 {
		t.Fatalf("the gap between chat rows is %v, want at most 6", gap)
	}
	limit := float32(a.sidebarW.Peek()) - 21
	if right := rows[0].X + rows[0].W; right > limit {
		t.Fatalf("the chat row ends at %v, under the scroll bar (limit %v)", right, limit)
	}
	// A press on the time at the far right of the top row opens that chat.
	top := rows[0]
	if a.cur.id == second.id {
		t.Fatalf("the new chat is already on show; pick another row")
	}
	tt.ClickAt(ui.Point{X: top.X + top.W - 4, Y: top.Y + top.H/2})
	tt.Frame()
	if a.cur.id != second.id {
		t.Fatalf("pressing the time opened chat %d, want %d", a.cur.id, second.id)
	}
}

// TestHeaderNamesCurrentChat shows the name of the chat on show at the top
// of the thread, following a new chat, a first question and a rename.
func TestHeaderNamesCurrentChat(t *testing.T) {
	isolateProfile(t)
	_, baseURL := newFakeModel(t, modelTurn{text: "hi"})
	cfg := config{BaseURL: baseURL, APIKey: "test", Model: "gpt-4.1-mini", Theme: "dark", Approval: "auto"}
	a := newTestApp(t, cfg)
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()
	// Close the list so the only copy of the name is the one in the header.
	if err := tt.Click("Hide chats"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	inHeader := func(label string) bool {
		r, ok := tt.Find(label)
		return ok && r.W > 0 && r.H > 0 && r.Y >= 0 && r.Y+r.H <= 48
	}
	if !inHeader("New chat") {
		t.Fatalf("the fresh chat is not named in the header: %q", tt.Texts())
	}

	sendPrompt(t, tt, "hello")
	waitTurnDone(t, tt, a, 2)
	tt.Frame()
	if !inHeader("hello") {
		t.Fatalf("the header did not take the chat's name: %q", tt.Texts())
	}

	a.cur.title.Set("Renamed chat")
	tt.Frame()
	if !inHeader("Renamed chat") {
		t.Fatalf("the header did not follow the rename: %q", tt.Texts())
	}

	a.newChat()
	tt.Frame()
	if !inHeader("New chat") {
		t.Fatalf("the header did not follow the new chat: %q", tt.Texts())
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

// TestGroupFolds folds PROJECTS and CHATS from their titles.
func TestGroupFolds(t *testing.T) {
	a, tt := newSidebarWindow(t)
	p := a.newProject("yy", `C:/Users/you/Documents/yy`)
	c := a.convs.Peek()[0]
	c.title.Set("Project chat")
	c.proj = p.id
	a.refreshChats()
	tt.Frame()
	if !a.projectsOpen.Peek() || !a.chatsOpen.Peek() {
		t.Fatal("groups should start open")
	}
	if err := tt.Click("Toggle PROJECTS"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("Toggle CHATS"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.projectsOpen.Peek() || a.chatsOpen.Peek() {
		t.Fatal("the group titles did not fold their groups")
	}
	if _, ok := tt.Find("Open project yy"); ok {
		t.Fatal("the folded project row still shows")
	}
	if r, ok := tt.Find("Project chat"); ok && r.X < 252 {
		t.Fatalf("the folded chat row still shows in the sidebar: %v", r)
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

// TestOpenProjectChatExpandsProject opens a project's chat while its project
// is folded: the project unfolds and the window enters it, so the chat is
// visible in its own group.
func TestOpenProjectChatExpandsProject(t *testing.T) {
	a, tt := newSidebarWindow(t)
	p := a.newProject("yy", `C:/Users/you/Documents/yy`)
	c := a.convs.Peek()[0]
	c.title.Set("Project chat")
	c.proj = p.id
	other := a.newConversation()
	other.title.Set("Plain chat")
	a.openConversation(other)
	p.open.Set(false) // folded, as if the user had closed it
	a.refreshChats()
	tt.Frame()

	if _, ok := tt.Find("Project chat"); ok {
		t.Fatal("the folded project still lists its chat")
	}
	a.openConversation(c)
	tt.Frame()
	if a.cur != c {
		t.Fatal("the project chat did not open")
	}
	if a.projID.Peek() != p.id {
		t.Fatal("the window did not enter the chat's project")
	}
	if !p.open.Peek() {
		t.Fatal("the project did not expand to show the chat")
	}
	if !tt.HasText("Project chat") {
		t.Fatalf("the chat row is not shown after expanding: %q", tt.Texts())
	}
}

// TestOpenPlainChatLeavesProject opens a chat outside any project while the
// window is in a project: the window leaves the project for it.
func TestOpenPlainChatLeavesProject(t *testing.T) {
	a, tt := newSidebarWindow(t)
	p := a.newProject("yy", `C:/Users/you/Documents/yy`)
	c := a.convs.Peek()[0]
	c.title.Set("Plain chat")
	a.refreshChats()
	a.selectProject(p)
	tt.Frame()
	if a.projID.Peek() != p.id {
		t.Fatal("selecting the project did not enter it")
	}
	if err := tt.Click("Open chat"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.cur != c {
		t.Fatal("the plain chat did not open")
	}
	if a.projID.Peek() != 0 {
		t.Fatal("the window stayed in a project for a chat outside projects")
	}
}

// TestChatsGroupFolds checks that CHATS folds from its own title, like the
// projects group.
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

// TestTwoGroupsShareHeight checks that PROJECTS and CHATS split the
// sidebar's room into two equal bands: their content scrollers take the same
// height, whatever they hold.
func TestTwoGroupsShareHeight(t *testing.T) {
	a, tt := newSidebarWindow(t)
	p := a.newProject("yy", `C:/Users/you/Documents/yy`)
	for i := 0; i < 8; i++ {
		c := a.newConversation()
		c.title.Set("Chat " + itoa(i))
		c.proj = p.id
	}
	a.refreshChats()
	tt.Frame()
	proj, ok := tt.Find("Toggle PROJECTS")
	if !ok {
		t.Fatal("no PROJECTS header")
	}
	chats, ok := tt.Find("Toggle CHATS")
	if !ok {
		t.Fatal("no CHATS header")
	}
	if chats.Y >= proj.Y {
		t.Fatalf("groups out of order: CHATS at %v, PROJECTS at %v", chats.Y, proj.Y)
	}
	// Both titles are the same height as New chat (32), even though
	// PROJECTS carries an extra + button.
	if proj.H != 32 || chats.H != 32 {
		t.Fatalf("title heights differ from New chat's 32: %v, %v", proj.H, chats.H)
	}
	// Two equal Grow(1) bands put the PROJECTS title halfway down the list.
	// The list runs from the CHATS title to 10px above the foot's line
	// (the foot is 40 high plus its 1px line, on a 760-high window).
	mid := chats.Y + (760-40-1-10-chats.Y)/2
	if proj.Y < mid-20 || proj.Y > mid+20 {
		t.Fatalf("PROJECTS at %v is not near the midpoint %v of the list", proj.Y, mid)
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

// TestRunningChatShowsSpinnerInSidebar marks the chat whose turn is in flight
// with a spinner in the list, also after the person switches to another chat;
// the mark goes when the turn ends.
func TestRunningChatShowsSpinnerInSidebar(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	gate := make(chan struct{})
	var once sync.Once
	open := func() { once.Do(func() { close(gate) }) }
	// Release the held model call before the test's cleanups close the
	// window and the fake server, also when an assertion fails.
	defer open()
	fm, baseURL := newFakeModel(t, modelTurn{text: "done", gate: gate})
	yes := true
	a, tt := appInProject(t, dir, baseURL, &yes, nil)
	// The spinner carries the "Running" label; it is the only such text in
	// the window while a turn is in flight.
	spinner := func() bool {
		return tt.HasText("Running")
	}
	if spinner() {
		t.Fatal("a chat that is not running shows a spinner")
	}
	sendPrompt(t, tt, "hello from chat a")
	running := a.cur
	deadline := time.Now().Add(10 * time.Second)
	for fm.requests() == 0 && time.Now().Before(deadline) {
		tt.Frame()
		time.Sleep(10 * time.Millisecond)
	}
	if fm.requests() == 0 {
		t.Fatal("the model call never reached the fake model")
	}
	tt.Frame()
	if !running.isRunning() {
		t.Fatal("the chat with a turn in flight is not marked running")
	}
	if !spinner() {
		t.Fatalf("the running chat shows no spinner: %q", tt.Texts())
	}
	// Switching to another chat leaves the spinner on the one still running.
	a.newChat()
	tt.Frame()
	if !running.isRunning() {
		t.Fatal("the background chat lost its running mark")
	}
	if !spinner() {
		t.Fatalf("the background chat shows no spinner: %q", tt.Texts())
	}
	open()
	deadline = time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		if a.running == 0 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	tt.Frame()
	if running.isRunning() {
		t.Fatal("the chat still shows running after its turn ended")
	}
	if spinner() {
		t.Fatalf("the spinner stayed after the turn ended: %q", tt.Texts())
	}
}

// TestFinishedChatShowsDoneMark checks a chat row gains a done mark once its
// task has finished, hides it while a new turn runs, and shows it again after.
func TestFinishedChatShowsDoneMark(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	a.newChat()
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()
	c := a.cur
	if c == nil {
		t.Fatal("no chat on show")
	}
	if tt.HasText("Done") {
		t.Fatalf("a fresh chat shows the done mark: %q", tt.Texts())
	}
	c.finished.Set(true)
	tt.Frame()
	if !tt.HasText("Done") {
		t.Fatalf("a finished chat shows no done mark: %q", tt.Texts())
	}
	c.running.Set(true)
	tt.Frame()
	if tt.HasText("Done") {
		t.Fatal("the done mark still shows while the chat runs")
	}
	c.running.Set(false)
	tt.Frame()
	if !tt.HasText("Done") {
		t.Fatal("the done mark did not come back after the run")
	}
}

// TestNewChatTooltipShowsTargetProject checks the New chat button's hover
// tip says where a new chat will go: into the project the sidebar is scoped
// to, or into the default workspace when no project is chosen.
func TestNewChatTooltipShowsTargetProject(t *testing.T) {
	isolateProfile(t)
	a, tt := newSidebarWindow(t)
	if tip := a.newChatTip(); !strings.Contains(tip, "default workspace") {
		t.Fatalf("tip with no project = %q, want the default workspace named", tip)
	}
	dir := tempProjectDir(t)
	p := a.newProject("proj", dir)
	a.projID.Set(p.id)
	tt.Frame()
	btn, ok := tt.Find("New chat")
	if !ok || btn.W == 0 {
		t.Fatalf("no New chat button: %q", tt.Texts())
	}
	tt.MoveTo(ui.Point{X: btn.X + btn.W/2, Y: btn.Y + btn.H/2})
	tt.Advance(700 * time.Millisecond)
	tip := a.newChatTip()
	if !strings.Contains(tip, "proj") || !strings.Contains(tip, dir) {
		t.Fatalf("tip in a project = %q, want the project's name and folder", tip)
	}
	if !tt.HasText(tip) {
		t.Fatalf("hovering New chat in a project does not show %q: %q", tip, tt.Texts())
	}
	a.clearProject()
	tt.MoveTo(ui.Point{X: 2, Y: 2})
	tt.Advance(700 * time.Millisecond)
	tt.MoveTo(ui.Point{X: btn.X + btn.W/2, Y: btn.Y + btn.H/2})
	tt.Advance(700 * time.Millisecond)
	if tip := a.newChatTip(); !tt.HasText(tip) {
		t.Fatalf("hovering New chat outside a project does not show %q: %q", tip, tt.Texts())
	}
}
