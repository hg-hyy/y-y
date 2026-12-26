package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// waitRequests frames the window until the fake model has been called n times.
func waitRequests(t *testing.T, tt *ui.Tester, fm *fakeModel, n int) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		if fm.requests() >= n {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("the model was called %d times, want %d", fm.requests(), n)
}

// queuedTexts is the chat's waiting messages as plain strings.
func queuedTexts(a *app) []string {
	var out []string
	for _, q := range a.queued.Peek() {
		out = append(out, q.text)
	}
	return out
}

// pendingTexts is the session's injection queue as plain strings.
func pendingTexts(t *testing.T, a *app) []string {
	t.Helper()
	sess := a.model.getSession(a.cur.id)
	if sess == nil {
		t.Fatal("the chat has no session")
	}
	pending, err := sess.PendingMessages()
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, m := range pending {
		if m != nil {
			out = append(out, m.Contents.Text())
		}
	}
	return out
}

// waitIdle frames the window until no run is in flight, so the test ends
// after the chat has written its session files.
func waitIdle(t *testing.T, tt *ui.Tester, a *app) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for a.busy.Peek() && time.Now().Before(deadline) {
		tt.Frame()
		time.Sleep(10 * time.Millisecond)
	}
	if a.busy.Peek() {
		t.Fatal("the run did not finish")
	}
	tt.Frame()
}

// TestQueuedMessageBecomesNextTurn types a message while a run is in flight:
// it waits in the queue card, not in the thread and not on the session, and
// runs as a turn of its own once the first turn ends.
func TestQueuedMessageBecomesNextTurn(t *testing.T) {
	isolateHome(t)
	fm, baseURL := newFakeModel(t,
		modelTurn{text: "first answer", delay: 600 * time.Millisecond},
		modelTurn{text: "second answer"},
	)
	a := newTestApp(t, config{BaseURL: baseURL, APIKey: "test", Model: "m", Theme: "dark", Approval: "auto"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()

	sendPrompt(t, tt, "start")
	waitRequests(t, tt, fm, 1)
	typeEnter(t, tt, "next task")
	if got := queuedTexts(a); len(got) != 1 || got[0] != "next task" {
		t.Fatalf("queued = %v, want the next task waiting", got)
	}
	if got := pendingTexts(t, a); len(got) != 0 {
		t.Fatalf("session pending = %v, want none: a queued message is not a steer", got)
	}
	if turns := a.turns.Peek(); len(turns) != 2 {
		t.Fatalf("turns = %d while the first run is in flight, want 2 (the queued message is not a turn yet)", len(turns))
	}
	tt.Frame()
	if !tt.HasText("Queued · sent after this turn") || !tt.HasText("next task") {
		t.Fatalf("the composer does not list the queued message: %q", tt.Texts())
	}

	waitTurnDone(t, tt, a, 4)
	if got := queuedTexts(a); len(got) != 0 {
		t.Fatalf("queued = %v after the turn ended, want none", got)
	}
	if fm.requests() < 2 {
		t.Fatalf("the model was called %d times, want the queued message to start a turn", fm.requests())
	}
	users := userTextsOf(fm.bodyAt(1))
	if len(users) == 0 || users[len(users)-1] != "next task" {
		t.Fatalf("second request user texts = %v, want next task last", users)
	}
	turns := a.turns.Peek()
	if len(turns) != 4 {
		t.Fatalf("turns = %d, want 4 (two exchanges)", len(turns))
	}
	if !turns[2].mine || turns[2].text.Peek() != "next task" {
		t.Fatalf("third turn = %+v, want the queued message as the user's", turns[2])
	}
	if got := turns[3].text.Peek(); got != "second answer" {
		t.Fatalf("second answer = %q, want %q", got, "second answer")
	}
	waitIdle(t, tt, a)
}

// TestQueuedMessageInjectedAsSteer marks a queued message as a steer: it
// joins the run in flight at the next model call, shows in the thread until
// then, and leaves the card once the agent picks it up.
func TestQueuedMessageInjectedAsSteer(t *testing.T) {
	isolateHome(t)
	fm, baseURL := newFakeModel(t,
		modelTurn{text: "first answer", delay: 900 * time.Millisecond},
		modelTurn{text: "second answer", delay: 1200 * time.Millisecond},
	)
	a := newTestApp(t, config{BaseURL: baseURL, APIKey: "test", Model: "m", Theme: "dark", Approval: "auto"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()

	sendPrompt(t, tt, "start")
	waitRequests(t, tt, fm, 1)
	typeEnter(t, tt, "steer me")
	q := a.queued.Peek()
	if len(q) != 1 {
		t.Fatalf("queued = %v, want one", queuedTexts(a))
	}
	if !a.injectQueued(a.cur, q[0].id) {
		t.Fatal("injectQueued reported the message was not marked")
	}
	if got := pendingTexts(t, a); len(got) != 1 || got[0] != "steer me" {
		t.Fatalf("session pending = %v, want the steer", got)
	}
	turns := a.turns.Peek()
	if len(turns) != 3 || !turns[2].mine || turns[2].text.Peek() != "steer me" {
		t.Fatalf("turns = %d, want the steer shown in the thread", len(turns))
	}
	if kind := a.queued.Peek()[0].kind; kind != queueInject {
		t.Fatalf("kind = %v, want queueInject", kind)
	}

	waitRequests(t, tt, fm, 2)
	deadline := time.Now().Add(5 * time.Second)
	for len(queuedTexts(a)) > 0 && time.Now().Before(deadline) {
		tt.Frame()
		time.Sleep(10 * time.Millisecond)
	}
	if got := queuedTexts(a); len(got) != 0 {
		t.Fatalf("queued = %v after the agent picked the steer up, want none", got)
	}
	if !a.busy.Peek() {
		t.Fatal("the run ended before the picked-up steer could be checked")
	}
	users := userTextsOf(fm.bodyAt(1))
	if len(users) == 0 || users[len(users)-1] != "steer me" {
		t.Fatalf("second request user texts = %v, want steer me last", users)
	}
	waitIdle(t, tt, a)
	if fm.requests() != 2 {
		t.Fatalf("the model was called %d times, want 2: the steer joined the run, not a new turn", fm.requests())
	}
	if turns := a.turns.Peek(); len(turns) != 3 {
		t.Fatalf("turns = %d after the run, want 3: the steer stayed in the first exchange", len(turns))
	}
}

// TestUnpickedSteerFallsBackToNextTurn marks a queued message as a steer and
// stops the run before the agent picks it up: the steer becomes the next
// turn, its thread bubble goes away, and nothing is dropped.
func TestUnpickedSteerFallsBackToNextTurn(t *testing.T) {
	isolateHome(t)
	fm, baseURL := newFakeModel(t,
		modelTurn{text: "slow answer", delay: 5 * time.Second},
		modelTurn{text: "late answer"},
	)
	a := newTestApp(t, config{BaseURL: baseURL, APIKey: "test", Model: "m", Theme: "dark", Approval: "auto"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()

	sendPrompt(t, tt, "start")
	waitRequests(t, tt, fm, 1)
	typeEnter(t, tt, "late message")
	if !a.injectQueued(a.cur, a.queued.Peek()[0].id) {
		t.Fatal("injectQueued reported the message was not marked")
	}
	typeEnter(t, tt, "/stop")

	waitTurnDone(t, tt, a, 4)
	if fm.requests() < 2 {
		t.Fatalf("the model was called %d times, want the steer to run as the next turn", fm.requests())
	}
	users := userTextsOf(fm.bodyAt(1))
	if len(users) == 0 || users[len(users)-1] != "late message" {
		t.Fatalf("second request user texts = %v, want late message last", users)
	}
	if got := pendingTexts(t, a); len(got) != 0 {
		t.Fatalf("session pending = %v after the turn ended, want none", got)
	}
	if got := queuedTexts(a); len(got) != 0 {
		t.Fatalf("queued = %v after the next turn started, want none", got)
	}
	turns := a.turns.Peek()
	if len(turns) != 4 {
		t.Fatalf("turns = %d, want 4 (two exchanges, the steer bubble gone)", len(turns))
	}
	if !turns[2].mine || turns[2].text.Peek() != "late message" {
		t.Fatalf("third turn = %+v, want the steer as an ordinary user turn", turns[2])
	}
	if got := turns[3].text.Peek(); got != "late answer" {
		t.Fatalf("answer = %q, want %q", got, "late answer")
	}
	tt.Frame()
	if tt.HasText("Dropped") {
		t.Fatalf("the fallback said a message was dropped: %q", tt.Texts())
	}
}

// TestEditQueuedMessageBackfillsDraft takes a queued message back into the
// composer: it leaves the queue, fills an empty draft, and follows a draft
// that already has text instead of replacing it.
func TestEditQueuedMessageBackfillsDraft(t *testing.T) {
	isolateHome(t)
	fm, baseURL := newFakeModel(t, modelTurn{text: "slow", delay: 5 * time.Second}, modelTurn{text: "second"})
	a := newTestApp(t, config{BaseURL: baseURL, APIKey: "test", Model: "m", Theme: "dark", Approval: "auto"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()

	sendPrompt(t, tt, "start")
	waitRequests(t, tt, fm, 1)
	typeEnter(t, tt, "first queued")
	typeEnter(t, tt, "second queued")
	q := a.queued.Peek()
	if len(q) != 2 {
		t.Fatalf("queued = %v, want two", queuedTexts(a))
	}
	if !a.editQueued(a.cur, q[1].id) {
		t.Fatal("editQueued reported the message was not found")
	}
	if got := queuedTexts(a); len(got) != 1 || got[0] != "first queued" {
		t.Fatalf("queued = %v after the edit, want only the first", got)
	}
	if got := a.draft.Peek(); got != "second queued" {
		t.Fatalf("draft = %q, want the edited message", got)
	}
	a.draft.Set("existing draft")
	if !a.editQueued(a.cur, q[0].id) {
		t.Fatal("editQueued reported the message was not found")
	}
	if got := a.draft.Peek(); got != "existing draft\n\nfirst queued" {
		t.Fatalf("draft = %q, want the edited message after the existing draft", got)
	}
	if got := queuedTexts(a); len(got) != 0 {
		t.Fatalf("queued = %v after both edits, want none", got)
	}
	typeEnter(t, tt, "/stop")
	waitIdle(t, tt, a)
}

// TestDropQueuedSteerRebuildsPending marks two messages as steers and drops
// them: the session's injection queue follows the card, and their thread
// bubbles go away with them.
func TestDropQueuedSteerRebuildsPending(t *testing.T) {
	isolateHome(t)
	fm, baseURL := newFakeModel(t, modelTurn{text: "slow", delay: 5 * time.Second})
	a := newTestApp(t, config{BaseURL: baseURL, APIKey: "test", Model: "m", Theme: "dark", Approval: "auto"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()

	sendPrompt(t, tt, "start")
	waitRequests(t, tt, fm, 1)
	typeEnter(t, tt, "one")
	typeEnter(t, tt, "two")
	q := a.queued.Peek()
	if len(q) != 2 {
		t.Fatalf("queued = %v, want two", queuedTexts(a))
	}
	if !a.injectQueued(a.cur, q[0].id) || !a.injectQueued(a.cur, q[1].id) {
		t.Fatal("injectQueued reported a message was not marked")
	}
	if got := pendingTexts(t, a); len(got) != 2 || got[0] != "one" || got[1] != "two" {
		t.Fatalf("session pending = %v, want one then two", got)
	}
	if turns := a.turns.Peek(); len(turns) != 4 {
		t.Fatalf("turns = %d, want 4 (the exchange and two steer bubbles)", len(turns))
	}
	a.dropQueued(a.cur, q[0].id)
	if got := pendingTexts(t, a); len(got) != 1 || got[0] != "two" {
		t.Fatalf("session pending = %v after dropping the first, want only two", got)
	}
	if turns := a.turns.Peek(); len(turns) != 3 {
		t.Fatalf("turns = %d after dropping the first, want 3", len(turns))
	}
	a.dropQueued(a.cur, q[1].id)
	if got := pendingTexts(t, a); len(got) != 0 {
		t.Fatalf("session pending = %v after dropping both, want none", got)
	}
	if turns := a.turns.Peek(); len(turns) != 2 {
		t.Fatalf("turns = %d after dropping both, want 2", len(turns))
	}
	typeEnter(t, tt, "/stop")
	waitIdle(t, tt, a)
}

// TestRemotePromptRunsBeforeLocalQueue keeps a phone prompt and a queued
// message waiting on the same chat: the phone prompt runs first, and the
// queued message runs after that turn ends.
func TestRemotePromptRunsBeforeLocalQueue(t *testing.T) {
	isolateHome(t)
	fm, baseURL := newFakeModel(t,
		modelTurn{text: "first answer", delay: 400 * time.Millisecond},
		modelTurn{text: "phone answer"},
		modelTurn{text: "local answer"},
	)
	a := newTestApp(t, config{BaseURL: baseURL, APIKey: "test", Model: "m", Theme: "dark", Approval: "auto"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()

	sendPrompt(t, tt, "start")
	waitRequests(t, tt, fm, 1)
	typeEnter(t, tt, "local next")
	io := newFakeTurnIO()
	queued, err := a.beginRemoteSend(a.cur, "from phone", io)
	if err != nil || !queued {
		t.Fatalf("beginRemoteSend = (%v, %v), want queued", queued, err)
	}
	waitRequests(t, tt, fm, 2)
	if users := userTextsOf(fm.bodyAt(1)); len(users) == 0 || users[len(users)-1] != "from phone" {
		t.Fatalf("second request user texts = %v, want the phone prompt first", users)
	}
	waitRequests(t, tt, fm, 3)
	if users := userTextsOf(fm.bodyAt(2)); len(users) == 0 || users[len(users)-1] != "local next" {
		t.Fatalf("third request user texts = %v, want the local queued message after the phone prompt", users)
	}
	waitIdle(t, tt, a)
}

// TestDeletingChatClearsQueue deletes a chat while a message is queued: the
// queue goes with the chat and the queued message never starts a turn.
func TestDeletingChatClearsQueue(t *testing.T) {
	isolateHome(t)
	fm, baseURL := newFakeModel(t,
		modelTurn{text: "slow", delay: 5 * time.Second},
		modelTurn{text: "should not run"},
	)
	a := newTestApp(t, config{BaseURL: baseURL, APIKey: "test", Model: "m", Theme: "dark", Approval: "auto"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()

	sendPrompt(t, tt, "start")
	waitRequests(t, tt, fm, 1)
	typeEnter(t, tt, "queued before delete")
	c := a.cur
	a.deleteConversation(c)
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		if a.running == 0 && a.cur != c {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	tt.Frame()
	if len(c.queue) != 0 {
		t.Fatalf("queue = %v after the delete, want none", c.queue)
	}
	if fm.requests() != 1 {
		t.Fatalf("the model was called %d times, want the queued message never sent", fm.requests())
	}
}

// TestSteerBubbleShowsReceipt checks the feedback a steer gives the reader:
// marking a queued message as a steer immediately shows a receipt under its
// bubble in the thread and a toast, and the line changes once a model call
// has injected the message into the turn.
func TestSteerBubbleShowsReceipt(t *testing.T) {
	isolateHome(t)
	fm, baseURL := newFakeModel(t,
		modelTurn{text: "first answer", delay: 900 * time.Millisecond},
		modelTurn{text: "second answer", delay: 1200 * time.Millisecond},
	)
	a := newTestApp(t, config{BaseURL: baseURL, APIKey: "test", Model: "m", Theme: "dark", Approval: "auto"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()

	sendPrompt(t, tt, "start")
	waitRequests(t, tt, fm, 1)
	typeEnter(t, tt, "steer me")
	q := a.queued.Peek()
	if len(q) != 1 || !a.injectQueued(a.cur, q[0].id) {
		t.Fatalf("injectQueued did not mark the message: %v", queuedTexts(a))
	}
	tt.Frame()
	turns := a.turns.Peek()
	if len(turns) != 3 || turns[2].steer == nil || turns[2].steer.Peek() != steerReceived {
		t.Fatalf("steer bubble = %+v, want the received state", turns)
	}
	if !tt.HasText("Steer · yy received it · handled at the next model call") {
		t.Fatalf("the steer bubble has no receipt: %q", tt.Texts())
	}
	if !tt.HasText("yy has your message: it will be handled at the next model call.") {
		t.Fatalf("marking a steer gave no toast: %q", tt.Texts())
	}

	waitRequests(t, tt, fm, 2)
	deadline := time.Now().Add(5 * time.Second)
	for turns[2].steer.Peek() != steerInjected && time.Now().Before(deadline) {
		tt.Frame()
		time.Sleep(10 * time.Millisecond)
	}
	if got := turns[2].steer.Peek(); got != steerInjected {
		t.Fatalf("steer state after the model picked it up = %q, want %q", got, steerInjected)
	}
	tt.Frame()
	if !tt.HasText("Steer · yy received it · injected into this turn") {
		t.Fatalf("the steer bubble does not say it was injected: %q", tt.Texts())
	}
	waitIdle(t, tt, a)
}
