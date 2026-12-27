package app

import (
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo"
)

// TestDualChatRunningStatusSurvivesSwitch switches away from a running chat
// and back: its loading status and activity strip must be there again.
func TestDualChatRunningStatusSurvivesSwitch(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	gateA := make(chan struct{})
	gateB := make(chan struct{})
	var onceA, onceB sync.Once
	openA := func() { onceA.Do(func() { close(gateA) }) }
	openB := func() { onceB.Do(func() { close(gateB) }) }
	defer openA()
	defer openB()
	fm, baseURL := newFakeModel(t,
		modelTurn{text: "answer a", gate: gateA},
		modelTurn{text: "answer b", gate: gateB},
	)
	yes := true
	a, tt := appInProject(t, dir, baseURL, &yes, nil)
	sendPrompt(t, tt, "hello from chat a")
	chatA := a.cur
	waitRequests(t, tt, fm, 1)
	tt.Frame()
	if !tt.HasText("Looking into it") && !tt.HasText("正在处理") {
		t.Fatalf("the running chat shows no loading before switching: %q", tt.Texts())
	}

	// Switch to a new chat outside the project (its own chatspace folder)
	// and run a turn there too.
	a.projID.Set(0)
	a.newChat()
	tt.Frame()
	sendPrompt(t, tt, "hello from chat b")
	chatB := a.cur
	tt.Frame()
	waitRequests(t, tt, fm, 2)
	tt.Frame()
	if !tt.HasText("Looking into it") && !tt.HasText("正在处理") {
		t.Fatalf("chat b shows no loading: %q", tt.Texts())
	}

	// Switch back to chat A while both run.
	a.openConversation(chatA)
	tt.Frame()
	t.Logf("on A: busy=%v turns=%d runningA=%v runningB=%v", a.busy.Peek(), len(a.turns.Peek()), chatA.isRunning(), chatB.isRunning())
	for _, tn := range a.turns.Peek() {
		t.Logf("A turn %d mine=%v done=%v", tn.id, tn.mine, tn.done.Peek())
	}
	if !tt.HasText("Looking into it") && !tt.HasText("正在处理") {
		t.Fatalf("chat a lost its loading after switching back: %q", tt.Texts())
	}
	if !tt.HasText("Run activity") && !tt.HasText("运行活动") {
		t.Fatalf("chat a lost its activity strip after switching back: %q", tt.Texts())
	}
	if !chatA.isRunning() || !tt.HasText("Running") {
		t.Fatalf("sidebar lost the running mark after switching back: running=%v texts=%q", chatA.isRunning(), tt.Texts())
	}

	// And back to B: its own loading is still there.
	a.openConversation(chatB)
	tt.Frame()
	if !tt.HasText("Looking into it") && !tt.HasText("正在处理") {
		t.Fatalf("chat b lost its loading after switching back: %q", tt.Texts())
	}
	openA()
	openB()
	waitTurnDone(t, tt, a, 2)
}

// TestDualChatBackgroundTaskStaysInItsChat checks a local background command
// shows only in the chat that started it: switching chats hides the strip,
// and coming back brings it with its command row.
func TestDualChatBackgroundTaskStaysInItsChat(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	_, baseURL := newFakeModel(t, modelTurn{text: "ok"})
	yes := true
	a, tt := appInProject(t, dir, baseURL, &yes, nil)
	chatA := a.cur
	a.bgTasks.Set([]bgTask{{id: 1, convID: chatA.id, title: "sleep 30", command: "sleep 30", started: time.Now()}})
	tt.Frame()
	if a.backgroundTaskCounts() != 1 || !tt.HasText("Background tasks") {
		t.Fatalf("chat a does not show its own background task: count=%d texts=%q", a.backgroundTaskCounts(), tt.Texts())
	}
	if err := tt.Click("Expand background tasks"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if _, ok := tt.Find("Expand background task: sleep 30"); !ok {
		t.Fatalf("chat a's strip lacks its command row: %q", tt.Texts())
	}

	a.projID.Set(0)
	chatB := a.newConversation()
	a.openConversationNow(chatB)
	tt.Frame()
	if a.backgroundTaskCounts() != 0 || a.hasBackgroundTasks() || tt.HasText("Background tasks") {
		t.Fatalf("chat b shows chat a's background task: count=%d texts=%q", a.backgroundTaskCounts(), tt.Texts())
	}

	a.openConversation(chatA)
	tt.Frame()
	if a.backgroundTaskCounts() != 1 || !tt.HasText("Background tasks") {
		t.Fatalf("chat a lost its background task after switching back: count=%d texts=%q", a.backgroundTaskCounts(), tt.Texts())
	}
	if _, ok := tt.Find("Expand background task: sleep 30"); !ok {
		t.Fatalf("chat a's command row is missing after switching back: %q", tt.Texts())
	}
}

// TestDualChatRegenerateKeepsRunningMark regenerates a reply and switches
// away: the chat keeps its running mark in the sidebar, and its loading is
// there again on return.
func TestDualChatRegenerateKeepsRunningMark(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	gate := make(chan struct{})
	var once sync.Once
	open := func() { once.Do(func() { close(gate) }) }
	defer open()
	_, baseURL := newFakeModel(t,
		modelTurn{text: "first answer"},
		modelTurn{text: "second answer", gate: gate},
	)
	yes := true
	a, tt := appInProject(t, dir, baseURL, &yes, nil)
	sendPrompt(t, tt, "hello")
	chatA := a.cur
	waitTurnDone(t, tt, a, 2)
	reply := a.turns.Peek()[1]

	a.regenerate(reply)
	tt.Frame()
	if !chatA.isRunning() {
		t.Fatal("regenerate did not mark the chat as running")
	}
	if !tt.HasText("Looking into it") && !tt.HasText("正在处理") {
		t.Fatalf("regenerated chat shows no loading: %q", tt.Texts())
	}

	a.projID.Set(0)
	chatB := a.newConversation()
	a.openConversationNow(chatB)
	tt.Frame()
	if !chatA.isRunning() || !tt.HasText("Running") {
		t.Fatalf("sidebar lost the running mark after switching: running=%v texts=%q", chatA.isRunning(), tt.Texts())
	}

	a.openConversation(chatA)
	tt.Frame()
	if !tt.HasText("Looking into it") && !tt.HasText("正在处理") {
		t.Fatalf("regenerated chat lost its loading after switching back: %q", tt.Texts())
	}
	open()
	waitTurnDone(t, tt, a, 2)
}

// TestDualChatHydrateKeepsRunningTurns opens a chat whose run is in flight
// and whose turns were not hydrated yet: the live turns (and the loading)
// stay instead of being rebuilt from the transcript on disk.
func TestDualChatHydrateKeepsRunningTurns(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	gate := make(chan struct{})
	var once sync.Once
	open := func() { once.Do(func() { close(gate) }) }
	defer open()
	fm, baseURL := newFakeModel(t, modelTurn{text: "answer", gate: gate})
	yes := true
	a, tt := appInProject(t, dir, baseURL, &yes, nil)
	sendPrompt(t, tt, "hello")
	chatA := a.cur
	waitRequests(t, tt, fm, 1)

	a.projID.Set(0)
	chatB := a.newConversation()
	a.openConversationNow(chatB)
	chatA.hydrated = false
	a.openConversation(chatA)
	tt.Frame()
	if !chatA.isRunning() || (!tt.HasText("Looking into it") && !tt.HasText("正在处理")) {
		t.Fatalf("hydrate replaced the running chat's turns: running=%v turns=%d texts=%q", chatA.isRunning(), len(a.turns.Peek()), tt.Texts())
	}
	if len(a.turns.Peek()) != 2 {
		t.Fatalf("turns = %d, want the in-flight prompt and reply", len(a.turns.Peek()))
	}
	open()
	waitTurnDone(t, tt, a, 2)
}

// TestDualChatModelsAreIndependent switches one chat to another model and
// checks the other chat keeps its own: the sidebar name follows the chat on
// show, and each chat's request goes to its own model.
func TestDualChatModelsAreIndependent(t *testing.T) {
	dir := t.TempDir()
	fm, baseURL := newFakeModel(t,
		modelTurn{text: "answer a"},
		modelTurn{text: "answer b"},
	)
	a, tt := twoModelProjectApp(t, dir, baseURL)
	chatA := a.cur
	a.projID.Set(0)
	chatB := a.newConversation()
	a.openConversationNow(chatB)
	tt.Frame()
	if a.chatModelID(chatB) != "m1" {
		t.Fatalf("new chat model = %q, want m1", a.chatModelID(chatB))
	}
	if !a.useModelID("m2") {
		t.Fatal("switching chat b to m2 was refused")
	}
	tt.Frame()
	if a.chatModelID(chatB) != "m2" || a.modelName.Peek() != "model-b" {
		t.Fatalf("chat b model = %q shown %q", a.chatModelID(chatB), a.modelName.Peek())
	}

	a.openConversation(chatA)
	tt.Frame()
	if a.chatModelID(chatA) != "m1" || a.modelName.Peek() != "model-a" {
		t.Fatalf("switching chat b's model changed chat a: %q shown %q", a.chatModelID(chatA), a.modelName.Peek())
	}
	sendPrompt(t, tt, "hello a")
	waitTurnDone(t, tt, a, 2)
	if got := fm.bodyAt(0)["model"]; got != "model-a" {
		t.Fatalf("chat a asked %v, want model-a", got)
	}

	a.openConversation(chatB)
	tt.Frame()
	if a.modelName.Peek() != "model-b" {
		t.Fatalf("chat b shows %q, want model-b", a.modelName.Peek())
	}
	sendPrompt(t, tt, "hello b")
	waitTurnDone(t, tt, a, 2)
	if got := fm.bodyAt(1)["model"]; got != "model-b" {
		t.Fatalf("chat b asked %v, want model-b", got)
	}
	if a.chatModelID(chatA) != "m1" {
		t.Fatalf("chat a's model changed after chat b ran: %q", a.chatModelID(chatA))
	}
}

// TestDualChatPreviewsAreIndependent checks each chat keeps its own preview
// page: switching chats swaps the preview tab to the chat's own page (or
// none), another chat's turn cannot reload it, and window.yy.send works
// again after switching back, even when both chats opened the same file.
func TestDualChatPreviewsAreIndependent(t *testing.T) {
	dir := t.TempDir()
	fm, baseURL := newFakeModel(t,
		modelTurn{text: "first answer"},
		modelTurn{text: "second answer"},
	)
	a, tt := projectApp(t, dir, baseURL)
	first := a.cur
	pageA := filepath.Join(dir, "a.html")
	pageB := filepath.Join(dir, "b.html")
	writeTestFile(t, pageA, "<h1>a</h1>")
	writeTestFile(t, pageB, "<h1>b</h1>")
	a.previewPage(pageA)
	pg := new(mygo.Page)
	a.previewMu.Lock()
	a.previewPg = pg
	a.previewMu.Unlock()
	idA := artifactID(pageA)
	if !a.previewShowing(idA) || a.previewAddr.Peek() != pageA {
		t.Fatalf("chat a preview = %q showing %v", a.previewAddr.Peek(), a.previewShowing(idA))
	}

	other := a.newConversation()
	a.openConversationNow(other)
	if a.previewShowing(idA) || a.previewAddr.Peek() != "" {
		t.Fatalf("chat b inherited chat a's preview: %q", a.previewAddr.Peek())
	}
	if got := artifactAction(idA, pg, []byte(`{"text":"hi"}`), time.Now()); got != http.StatusForbidden {
		t.Fatalf("chat a's page reached its chat while hidden = %d, want 403", got)
	}
	a.previewPage(pageB)
	idB := artifactID(pageB)
	if !a.previewShowing(idB) || a.previewAddr.Peek() != pageB {
		t.Fatalf("chat b preview = %q", a.previewAddr.Peek())
	}
	if first.previewAddr != pageA || first.previewID != idA {
		t.Fatalf("chat b's preview overwrote chat a's: %q %q", first.previewAddr, first.previewID)
	}

	a.openConversation(first)
	if a.previewAddr.Peek() != pageA || !a.previewShowing(idA) {
		t.Fatalf("chat a's preview did not come back: %q showing %v", a.previewAddr.Peek(), a.previewShowing(idA))
	}
	if got := artifactAction(idA, pg, []byte(`{"text":"from page a"}`), time.Now()); got != http.StatusNoContent {
		t.Fatalf("yy.send after switching back = %d, want 204", got)
	}
	waitTurnDone(t, tt, a, 2)
	if users := userTextsOf(fm.bodyAt(0)); len(users) == 0 || !strings.HasSuffix(strings.TrimSpace(users[len(users)-1]), "from page a") {
		t.Fatalf("model user texts = %v, want the page's message in chat a", users)
	}

	a.openConversation(other)
	a.previewPage(pageA)
	if !a.previewShowing(idA) || a.previewAddr.Peek() != pageA {
		t.Fatalf("chat b previewing chat a's file: %q showing %v", a.previewAddr.Peek(), a.previewShowing(idA))
	}
	a.openConversation(first)
	if !a.previewShowing(idA) || a.previewAddr.Peek() != pageA {
		t.Fatalf("chat a's preview lost after chat b previewed the same file: %q showing %v", a.previewAddr.Peek(), a.previewShowing(idA))
	}
	if got := artifactAction(idA, pg, []byte(`{"text":"again from a"}`), time.Now().Add(2*artifactActionGap)); got != http.StatusNoContent {
		t.Fatalf("yy.send after the same file was opened in another chat = %d, want 204", got)
	}
	waitTurnDone(t, tt, a, 4)
}
