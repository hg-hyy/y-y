package app

import (
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// sideBound is the side chat bound to the panel's Chat tab, or nil.
func sideBound(a *app) *conversation { return a.ensureSidePane().side }

// waitSideDone frames the window until the panel's bound side chat has
// wantTurns turns and the last one finished.
func waitSideDone(t *testing.T, tt *ui.Tester, a *app, wantTurns int) {
	t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		p := a.ensureSidePane()
		ts := p.turns.Peek()
		if p.side != nil && len(ts) >= wantTurns && ts[wantTurns-1].done.Peek() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	p := a.ensureSidePane()
	t.Fatalf("side chat did not finish %d turns: bound=%v turns=%d", wantTurns, p.side != nil, len(p.turns.Peek()))
}

// sideLastReply is the text of the last turn of the bound side chat.
func sideLastReply(a *app) string {
	ts := a.ensureSidePane().turns.Peek()
	if len(ts) == 0 {
		return ""
	}
	return ts[len(ts)-1].text.Peek()
}

// typeSide focuses the Chat tab's field, types text and presses Enter.
func typeSide(t *testing.T, tt *ui.Tester, text string) {
	t.Helper()
	if err := tt.Focus("Ask the side chat"); err != nil {
		t.Fatalf("focusing the side composer: %v", err)
	}
	tt.Type(text)
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
}

// TestSideChatPanelFollowsMainChat checks the panel's Chat tab shows the
// side chat of the main chat on show: switching to a chat without one leaves
// the tab empty, and switching back binds the side chat again, while the
// middle of the window follows the main chats only.
func TestSideChatPanelFollowsMainChat(t *testing.T) {
	isolateProfile(t)
	_, baseURL := newFakeModel(t)
	a := newTestApp(t, plainChatConfig(baseURL))
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()
	main := a.cur
	a.sideCommand("/side", "")
	tt.Frame()
	side := a.sideFor(main)
	if side == nil {
		t.Fatal("the side chat did not open")
	}
	if sideBound(a) != side || !a.panel.Peek() || a.panelTab.Peek() != tabSide {
		t.Fatalf("the Chat tab is not bound to the side chat: bound=%v panel=%v tab=%d", sideBound(a) == side, a.panel.Peek(), a.panelTab.Peek())
	}
	if a.cur != main {
		t.Fatal("the side chat took the middle of the window")
	}

	next := a.newConversation()
	a.openConversationNow(next)
	tt.Frame()
	if a.cur != next {
		t.Fatal("the new main chat is not in the middle")
	}
	if sideBound(a) != nil || a.ensureSidePane().on.Peek() {
		t.Fatal("the Chat tab kept the side chat of the chat left behind")
	}
	if a.panelTab.Peek() != tabSide {
		t.Fatalf("switching chats changed the panel tab to %d, want the Chat tab", a.panelTab.Peek())
	}

	a.openConversationNow(main)
	tt.Frame()
	if sideBound(a) != side {
		t.Fatal("returning to the main chat did not bind its side chat in the Chat tab")
	}
}

// TestSideChatPanelEmptyStateOpensSide checks the Chat tab without a side
// chat shows the empty state, and its button opens the side chat of the
// main chat on show in the tab while the main chat stays in the middle.
func TestSideChatPanelEmptyStateOpensSide(t *testing.T) {
	isolateProfile(t)
	_, baseURL := newFakeModel(t)
	a := newTestApp(t, plainChatConfig(baseURL))
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()
	main := a.cur
	a.openSideTab()
	tt.Frame()
	if sideBound(a) != nil {
		t.Fatal("the Chat tab is bound with no side chat open")
	}
	if !a.panel.Peek() || a.panelTab.Peek() != tabSide {
		t.Fatalf("the Chat tab is not on show: panel=%v tab=%d", a.panel.Peek(), a.panelTab.Peek())
	}
	if !tt.HasText(tr("No side chat for this chat", "当前聊天没有侧聊")) {
		t.Fatalf("the Chat tab does not show its empty state: %q", tt.Texts())
	}
	if err := tt.Click(tr("Open side chat", "打开侧聊")); err != nil {
		t.Fatalf("clicking Open side chat: %v", err)
	}
	tt.Frame()
	side := a.sideFor(main)
	if side == nil || sideBound(a) != side {
		t.Fatalf("the button did not open and bind the side chat: side=%v bound=%v", side != nil, sideBound(a) != nil)
	}
	if a.cur != main {
		t.Fatal("opening the side chat moved the window off the main chat")
	}
	if !tt.HasText(tr("Ask a quick question", "快速提问")) {
		t.Fatalf("the bound empty side chat does not show its hint: %q", tt.Texts())
	}
}

// TestSideChatPanelComposerSendsAndStops checks the Chat tab's own composer:
// its field sends to the side chat without touching the main chat's turns
// or draft, its stop button cancels only the side chat's run, and a reply
// arrives in the Chat tab.
func TestSideChatPanelComposerSendsAndStops(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	gate := make(chan struct{})
	var once sync.Once
	release := func() { once.Do(func() { close(gate) }) }
	fm, baseURL := newFakeModel(t,
		modelTurn{text: "slow side answer", gate: gate},
		modelTurn{text: "second side answer"},
	)
	t.Cleanup(release)
	yes := true
	a, tt := appInProject(t, dir, baseURL, &yes, nil)
	tt.Frame()
	main := a.cur
	mainDraftBefore := a.draft.Peek()
	a.sideCommand("/side", "")
	side := a.sideFor(main)
	if side == nil {
		t.Fatal("the side chat did not open")
	}
	tt.Frame()

	typeSide(t, tt, "first question")
	waitModelRequests(t, tt, fm, 1)
	if !side.running.Peek() {
		t.Fatal("the side chat is not running after Enter in its composer")
	}
	if a.busy.Peek() {
		t.Fatal("the side chat's run made the main chat busy")
	}
	if a.hasBackgroundTasks() {
		t.Fatal("the side chat running in the open Chat tab is counted as a background task")
	}
	if got := a.draft.Peek(); got != mainDraftBefore {
		t.Fatalf("the side composer changed the main draft: %q", got)
	}
	if len(a.turns.Peek()) != 0 {
		t.Fatalf("the side question landed in the main chat's turns: %d", len(a.turns.Peek()))
	}
	// The side composer's stop button stops the side chat's run only.
	if err := tt.Click(tr("Stop", "停止")); err != nil {
		t.Fatalf("clicking Stop: %v", err)
	}
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		if !side.running.Peek() && !side.busy {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	tt.Frame()
	if side.running.Peek() || side.busy {
		t.Fatal("the side chat did not stop")
	}
	if a.cur != main || a.busy.Peek() {
		t.Fatal("stopping the side chat touched the main chat")
	}
	if ts := a.ensureSidePane().turns.Peek(); len(ts) != 2 || !ts[1].done.Peek() || ts[1].err.Peek() != "" {
		t.Fatalf("the stopped side turn is not a clean finished turn: %+v", ts)
	}
	release()

	typeSide(t, tt, "second question")
	waitSideDone(t, tt, a, 4)
	if got := sideLastReply(a); got != "second side answer" {
		t.Fatalf("second side reply = %q, want second side answer", got)
	}
	if len(a.turns.Peek()) != 0 {
		t.Fatalf("the side replies landed in the main chat's turns: %d", len(a.turns.Peek()))
	}
	if got := a.draft.Peek(); got != mainDraftBefore {
		t.Fatalf("typing in the side composer changed the main draft: %q", got)
	}
}

// TestSideChatPanelModelMenu checks the Chat tab's model menu switches the
// side chat and the saved side model while the main chat, its label in the
// middle and its active model stay as they were.
func TestSideChatPanelModelMenu(t *testing.T) {
	dir := t.TempDir()
	_, baseURL := newFakeModel(t)
	a, tt := sideModelApp(t, dir, baseURL, nil)
	tt.Frame()
	main := a.cur
	a.sideCommand("/side", "")
	side := a.sideFor(main)
	if side == nil || side.modelID != "m1" {
		t.Fatalf("side chat = %+v, want one on m1", side)
	}
	tt.Frame()
	if got := a.ensureSidePane().model.Peek(); got != "model-a" {
		t.Fatalf("the Chat tab shows model %q, want model-a", got)
	}
	if err := tt.Click(tr("Side chat model", "侧聊模型")); err != nil {
		t.Fatalf("opening the side model menu: %v", err)
	}
	tt.Frame()
	if err := tt.Click("model-b"); err != nil {
		t.Fatalf("picking model-b in the side model menu: %v", err)
	}
	tt.Frame()
	if side.modelID != "m2" || a.chatModelID(side) != "m2" {
		t.Fatalf("the side chat model = %q, want m2", side.modelID)
	}
	if got := a.ensureSidePane().model.Peek(); got != "model-b" {
		t.Fatalf("the Chat tab shows model %q, want model-b", got)
	}
	if main.modelID != "m1" || a.chatModelID(main) != "m1" || a.modelName.Peek() != "model-a" {
		t.Fatalf("the side menu changed the main chat's model: %q %q", main.modelID, a.modelName.Peek())
	}
	if cfg := a.cfgCopy(); cfg.SideModel != "m2" || cfg.ActiveModel != "m1" || cfg.Model != "model-a" || cfg.APIKey != "sk-a" {
		t.Fatalf("the side menu changed the config: %+v", cfg)
	}
	if a.cur != main {
		t.Fatal("the side model menu moved the window off the main chat")
	}
}

// TestSideChatReplyNoticeOnlyWhenHidden checks a side reply finishing in the
// Chat tab on show raises no notification while the window is in front; with
// the panel closed it notifies, and clicking the notification opens the main
// chat in the middle with its side chat docked in the Chat tab.
func TestSideChatReplyNoticeOnlyWhenHidden(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	_, baseURL := newFakeModel(t,
		modelTurn{text: "side answer"},
		modelTurn{text: "hidden answer"},
	)
	yes := true
	a, tt := appInProject(t, dir, baseURL, &yes, nil)
	tt.Frame()
	main := a.cur
	got := captureNotices(a)
	a.isForeground = func() bool { return true }

	a.sideCommand("/side", "first question")
	side := a.sideFor(main)
	if side == nil || !a.panel.Peek() || a.panelTab.Peek() != tabSide {
		t.Fatal("the side chat is not docked in the open Chat tab")
	}
	waitSideDone(t, tt, a, 2)
	if len(*got) != 0 {
		t.Fatalf("raised %d notifications for a side reply on show, want none: %+v", len(*got), *got)
	}

	// With the panel closed the side reply is out of sight: it notifies,
	// and clicking opens the main chat with the side chat docked again.
	a.panel.Set(false)
	tt.Frame()
	a.askSide(side, "second question")
	waitSideDone(t, tt, a, 4)
	deadline := time.Now().Add(3 * time.Second)
	for len(*got) == 0 && time.Now().Before(deadline) {
		tt.Frame()
		time.Sleep(10 * time.Millisecond)
	}
	if len(*got) != 1 {
		t.Fatalf("raised %d notifications for a hidden side reply, want 1: %+v", len(*got), *got)
	}
	// Move to another main chat first, so the click has to bring the side's
	// main chat back.
	other := a.newConversation()
	a.openConversationNow(other)
	tt.Frame()
	(*got)[0].onClick()
	tt.Frame()
	if a.cur != main {
		t.Fatal("clicking the side notification did not open its main chat")
	}
	if sideBound(a) != side || !a.panel.Peek() || a.panelTab.Peek() != tabSide {
		t.Fatalf("clicking the side notification did not dock the side chat in the Chat tab: bound=%v panel=%v tab=%d",
			sideBound(a) == side, a.panel.Peek(), a.panelTab.Peek())
	}
}

// TestSideChatPanelKeepsTypedDraftPerSide checks the Chat tab's draft stays
// with its own side chat: each main chat's side chat starts with its own
// draft, switching back restores what was typed there, and the main
// composer's draft never picks up side text.
func TestSideChatPanelKeepsTypedDraftPerSide(t *testing.T) {
	isolateProfile(t)
	_, baseURL := newFakeModel(t)
	a := newTestApp(t, plainChatConfig(baseURL))
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()
	main := a.cur
	a.sideCommand("/side", "")
	side := a.sideFor(main)
	if side == nil {
		t.Fatal("the side chat did not open")
	}
	tt.Frame()
	if err := tt.Focus("Ask the side chat"); err != nil {
		t.Fatalf("focusing the side composer: %v", err)
	}
	tt.Type("half typed")
	tt.Frame()
	if got := a.ensureSidePane().draft.Peek(); got != "half typed" {
		t.Fatalf("the side composer holds %q, want half typed", got)
	}
	if got := a.draft.Peek(); got != "" {
		t.Fatalf("the main composer picked up the side text: %q", got)
	}
	// Another main chat has a side chat of its own: its Chat tab starts
	// with its own empty draft and keeps what is typed there.
	next := a.newConversation()
	a.openConversationNow(next)
	tt.Frame()
	if sideBound(a) != nil {
		t.Fatal("the Chat tab kept the side chat of the chat left behind")
	}
	a.sideCommand("/side", "")
	tt.Frame()
	nextSide := a.sideFor(next)
	if nextSide == nil || sideBound(a) != nextSide || nextSide == side {
		t.Fatalf("the second main chat did not get its own bound side chat: %+v", sideBound(a))
	}
	if got := a.ensureSidePane().draft.Peek(); got != "" {
		t.Fatalf("the second side chat inherited the first side's draft: %q", got)
	}
	if err := tt.Focus("Ask the side chat"); err != nil {
		t.Fatalf("focusing the second side composer: %v", err)
	}
	tt.Type("next side")
	tt.Frame()
	// Back on the first main chat: its own side chat is bound again with
	// the draft typed there before.
	a.openConversationNow(main)
	tt.Frame()
	if got := a.ensureSidePane().draft.Peek(); got != "half typed" {
		t.Fatalf("returning to the main chat lost the side draft: %q", got)
	}
	if sideBound(a) != side {
		t.Fatal("returning to the main chat did not rebind its side chat")
	}
	a.openConversationNow(next)
	tt.Frame()
	if got := a.ensureSidePane().draft.Peek(); got != "next side" {
		t.Fatalf("returning to the second chat lost its side draft: %q", got)
	}
	if !strings.Contains(strings.Join(tt.Texts(), "\n"), tr("read-only", "只读")) {
		t.Fatalf("the Chat tab does not show its read-only badge: %q", tt.Texts())
	}
}
