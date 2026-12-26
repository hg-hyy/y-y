package app

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// queueCardApp starts a run that stays in flight long enough for the queue
// card tests to work with messages typed while it runs.
func queueCardApp(t *testing.T, turns ...modelTurn) (*app, *ui.Tester, *fakeModel) {
	t.Helper()
	isolateHome(t)
	fm, baseURL := newFakeModel(t, turns...)
	a := newTestApp(t, config{BaseURL: baseURL, APIKey: "test", Model: "m", Theme: "dark", Approval: "auto"})
	tt := ui.NewTester(a.view, 1120, 760)
	tt.Frame()
	sendPrompt(t, tt, "start")
	waitRequests(t, tt, fm, 1)
	return a, tt, fm
}

// TestQueueCardShowsActionsAndStatus checks the queue card lists each waiting
// message under a counted title with its state, an icon-only edit and delete
// action, and the steer action with its icon and label.
func TestQueueCardShowsActionsAndStatus(t *testing.T) {
	a, tt, _ := queueCardApp(t, modelTurn{text: "slow", delay: 5 * time.Second}, modelTurn{text: "next"})
	defer tt.Close()

	typeEnter(t, tt, "first task")
	typeEnter(t, tt, "second task")
	tt.Frame()
	for _, want := range []string{
		"Task queue (2)", "first task", "second task",
		"Queued · sent after this turn", "Steer",
	} {
		if !tt.HasText(want) {
			t.Fatalf("the queue card does not show %q: %q", want, tt.Texts())
		}
	}
	for _, gone := range []string{"Edit", "Delete"} {
		for _, got := range tt.Texts() {
			if got == gone {
				t.Fatalf("the queue card still shows the text button %q: %q", gone, tt.Texts())
			}
		}
	}
	for _, label := range []string{
		"Fold task queue",
		"Steer: first task", "Edit queued message: first task", "Delete queued message: first task",
		"Steer: second task", "Edit queued message: second task", "Delete queued message: second task",
	} {
		if _, ok := tt.Find(label); !ok {
			t.Fatalf("the queue card has no button labeled %q", label)
		}
	}
	a.stop()
	waitIdle(t, tt, a)
}

// TestQueueCardFoldsToTitle clicks the chevron in the card's top right
// corner: the card keeps its counted title and hides every waiting message
// and action, and the same button brings them back.
func TestQueueCardFoldsToTitle(t *testing.T) {
	a, tt, _ := queueCardApp(t, modelTurn{text: "slow", delay: 5 * time.Second}, modelTurn{text: "next"})
	defer tt.Close()

	typeEnter(t, tt, "first task")
	typeEnter(t, tt, "second task")
	tt.Frame()
	if err := tt.Click("Fold task queue"); err != nil {
		t.Fatalf("click fold: %v", err)
	}
	tt.Frame()
	if !tt.HasText("Task queue (2)") {
		t.Fatalf("the folded card lost its title: %q", tt.Texts())
	}
	for _, gone := range []string{"first task", "second task", "Queued · sent after this turn", "Steer"} {
		if tt.HasText(gone) {
			t.Fatalf("the folded card still shows %q: %q", gone, tt.Texts())
		}
	}
	if _, ok := tt.Find("Expand task queue"); !ok {
		t.Fatal("the folded card has no expand button")
	}
	if err := tt.Click("Expand task queue"); err != nil {
		t.Fatalf("click expand: %v", err)
	}
	tt.Frame()
	for _, want := range []string{"Task queue (2)", "first task", "second task", "Steer"} {
		if !tt.HasText(want) {
			t.Fatalf("the opened card does not show %q: %q", want, tt.Texts())
		}
	}
	if _, ok := tt.Find("Fold task queue"); !ok {
		t.Fatal("the opened card has no fold button")
	}
	// A card folded when the queue empties opens again for the next batch.
	if err := tt.Click("Fold task queue"); err != nil {
		t.Fatalf("click fold again: %v", err)
	}
	tt.Frame()
	for _, q := range append([]queuedMsg(nil), a.queued.Peek()...) {
		a.dropQueued(a.cur, q.id)
	}
	tt.Frame()
	if tt.HasText("Task queue") {
		t.Fatalf("the card is still shown with an empty queue: %q", tt.Texts())
	}
	typeEnter(t, tt, "third task")
	tt.Frame()
	if !tt.HasText("third task") {
		t.Fatalf("the next queued message is hidden behind the old fold: %q", tt.Texts())
	}
	if _, ok := tt.Find("Fold task queue"); !ok {
		t.Fatal("the card did not open again for the next batch")
	}
	a.stop()
	waitIdle(t, tt, a)
}

// TestQueueCardSteerButton clicks steer on a queued message: it becomes a
// steer waiting on the session, its state says so, its steer button goes
// away, and it joins the run instead of starting a turn of its own.
func TestQueueCardSteerButton(t *testing.T) {
	a, tt, fm := queueCardApp(t,
		modelTurn{text: "first answer", delay: 900 * time.Millisecond},
		modelTurn{text: "second answer", delay: 1200 * time.Millisecond},
	)
	defer tt.Close()

	typeEnter(t, tt, "steer me")
	tt.Frame()
	if err := tt.Click("Steer: steer me"); err != nil {
		t.Fatalf("click steer: %v", err)
	}
	tt.Frame()
	if got := pendingTexts(t, a); len(got) != 1 || got[0] != "steer me" {
		t.Fatalf("session pending = %v, want the steer", got)
	}
	if q := a.queued.Peek(); len(q) != 1 || q[0].kind != queueInject {
		t.Fatalf("queued = %+v, want one steer", q)
	}
	if !tt.HasText("Steer · injected at the next model call") {
		t.Fatalf("the card does not say the message is a steer: %q", tt.Texts())
	}
	if tt.HasText("Queued · sent after this turn") {
		t.Fatalf("a steer still shows the next-turn state: %q", tt.Texts())
	}
	if _, ok := tt.Find("Steer: steer me"); ok {
		t.Fatal("a steer still shows the steer button")
	}
	if turns := a.turns.Peek(); len(turns) != 3 || !turns[2].mine || turns[2].text.Peek() != "steer me" {
		t.Fatalf("turns = %d, want the steer shown in the thread", len(turns))
	}

	waitRequests(t, tt, fm, 2)
	waitIdle(t, tt, a)
	if fm.requests() != 2 {
		t.Fatalf("the model was called %d times, want 2: the steer joined the run", fm.requests())
	}
	if turns := a.turns.Peek(); len(turns) != 3 {
		t.Fatalf("turns = %d after the run, want 3: the steer stayed in the first exchange", len(turns))
	}
}

// TestQueueCardExpandAndCollapse clicks a long queued message open and shut:
// folded it takes one line, opened it shows the whole text, the state lives
// in the queued item so other queue changes keep it, and folding brings the
// one-line height back.
func TestQueueCardExpandAndCollapse(t *testing.T) {
	a, tt, _ := queueCardApp(t, modelTurn{text: "slow", delay: 5 * time.Second}, modelTurn{text: "next"})
	defer tt.Close()

	long := strings.Repeat("alpha beta gamma delta epsilon zeta eta theta iota kappa ", 3)
	typeEnter(t, tt, long)
	tt.Frame()
	folded, ok := tt.Find("Expand queued message: " + oneLineText(long, 30))
	if !ok {
		t.Fatalf("the folded message is not in the card: %q", tt.Texts())
	}
	if err := tt.Click("Expand queued message: " + oneLineText(long, 30)); err != nil {
		t.Fatalf("click expand: %v", err)
	}
	tt.Frame()
	if q := a.queued.Peek(); len(q) != 1 || !q[0].expanded {
		t.Fatalf("queued = %+v, want the message opened", q)
	}
	opened, ok := tt.Find("Collapse queued message: " + oneLineText(long, 30))
	if !ok {
		t.Fatalf("the opened message is not in the card: %q", tt.Texts())
	}
	if opened.H <= folded.H {
		t.Fatalf("opened height = %.1f, folded height = %.1f: opening did not show the whole text", opened.H, folded.H)
	}

	typeEnter(t, tt, "other task")
	tt.Frame()
	if q := a.queued.Peek(); len(q) != 2 || !q[0].expanded {
		t.Fatalf("queued = %+v, want the first message still opened after another was queued", q)
	}
	if !tt.HasText("Task queue (2)") {
		t.Fatalf("the card does not count both messages: %q", tt.Texts())
	}

	if err := tt.Click("Collapse queued message: " + oneLineText(long, 30)); err != nil {
		t.Fatalf("click collapse: %v", err)
	}
	tt.Frame()
	if q := a.queued.Peek(); len(q) != 2 || q[0].expanded {
		t.Fatalf("queued = %+v, want the first message folded again", q)
	}
	refolded, ok := tt.Find("Expand queued message: " + oneLineText(long, 30))
	if !ok {
		t.Fatalf("the folded message is not in the card: %q", tt.Texts())
	}
	if refolded.H != folded.H {
		t.Fatalf("folded height = %.1f, want %.1f back", refolded.H, folded.H)
	}
	a.stop()
	waitIdle(t, tt, a)
}

// TestQueueCardEditButton edits a steer through the card: the message goes
// back into the composer, leaves the queue and the thread, and the session's
// injection queue no longer holds it.
func TestQueueCardEditButton(t *testing.T) {
	a, tt, _ := queueCardApp(t, modelTurn{text: "slow", delay: 5 * time.Second}, modelTurn{text: "next"})
	defer tt.Close()

	typeEnter(t, tt, "steer me")
	tt.Frame()
	if err := tt.Click("Steer: steer me"); err != nil {
		t.Fatalf("click steer: %v", err)
	}
	tt.Frame()
	if got := pendingTexts(t, a); len(got) != 1 {
		t.Fatalf("session pending = %v, want the steer", got)
	}
	if err := tt.Click("Edit queued message: steer me"); err != nil {
		t.Fatalf("click edit: %v", err)
	}
	tt.Frame()
	if got := a.draft.Peek(); got != "steer me" {
		t.Fatalf("draft = %q, want the edited message", got)
	}
	if got := queuedTexts(a); len(got) != 0 {
		t.Fatalf("queued = %v, want none after editing the only message", got)
	}
	if got := pendingTexts(t, a); len(got) != 0 {
		t.Fatalf("session pending = %v, want none after editing the steer", got)
	}
	if turns := a.turns.Peek(); len(turns) != 2 {
		t.Fatalf("turns = %d, want 2: the steer bubble goes away with the edit", len(turns))
	}
	if tt.HasText("Task queue") {
		t.Fatalf("the card is still shown with an empty queue: %q", tt.Texts())
	}
	a.stop()
	waitIdle(t, tt, a)
}

// TestQueueCardEditKeepsDraft puts a queued message back into a composer
// that already holds text: the draft stays and the message follows it after
// a blank line.
func TestQueueCardEditKeepsDraft(t *testing.T) {
	a, tt, _ := queueCardApp(t, modelTurn{text: "slow", delay: 5 * time.Second}, modelTurn{text: "next"})
	defer tt.Close()

	typeEnter(t, tt, "queued task")
	a.draft.Set("half-written draft")
	tt.Frame()
	if err := tt.Click("Edit queued message: queued task"); err != nil {
		t.Fatalf("click edit: %v", err)
	}
	tt.Frame()
	if got := a.draft.Peek(); got != "half-written draft\n\nqueued task" {
		t.Fatalf("draft = %q, want the draft kept and the message after a blank line", got)
	}
	if got := queuedTexts(a); len(got) != 0 {
		t.Fatalf("queued = %v, want none after editing", got)
	}
	a.stop()
	waitIdle(t, tt, a)
}

// TestQueueCardDeleteKeepsOrder deletes a queued message from the middle: the
// rest stay in order and close the gap; deleting a steer also clears its
// injection and its thread bubble, and an empty queue hides the card.
func TestQueueCardDeleteKeepsOrder(t *testing.T) {
	a, tt, _ := queueCardApp(t, modelTurn{text: "slow", delay: 5 * time.Second}, modelTurn{text: "next"})
	defer tt.Close()

	typeEnter(t, tt, "alpha")
	typeEnter(t, tt, "beta")
	typeEnter(t, tt, "gamma")
	tt.Frame()
	if err := tt.Click("Delete queued message: beta"); err != nil {
		t.Fatalf("click delete: %v", err)
	}
	tt.Frame()
	if got := queuedTexts(a); len(got) != 2 || got[0] != "alpha" || got[1] != "gamma" {
		t.Fatalf("queued = %v, want alpha then gamma", got)
	}
	if got := a.draft.Peek(); got != "" {
		t.Fatalf("draft = %q, want empty: delete must not put the message into the composer", got)
	}
	if !tt.HasText("Task queue (2)") || tt.HasText("beta") {
		t.Fatalf("the card does not show the remaining messages in order: %q", tt.Texts())
	}

	if err := tt.Click("Steer: alpha"); err != nil {
		t.Fatalf("click steer: %v", err)
	}
	tt.Frame()
	if got := pendingTexts(t, a); len(got) != 1 || got[0] != "alpha" {
		t.Fatalf("session pending = %v, want alpha", got)
	}
	if err := tt.Click("Delete queued message: alpha"); err != nil {
		t.Fatalf("click delete on the steer: %v", err)
	}
	tt.Frame()
	if got := pendingTexts(t, a); len(got) != 0 {
		t.Fatalf("session pending = %v, want none after deleting the steer", got)
	}
	if turns := a.turns.Peek(); len(turns) != 2 {
		t.Fatalf("turns = %d, want 2: the steer bubble goes away with the delete", len(turns))
	}
	if got := queuedTexts(a); len(got) != 1 || got[0] != "gamma" {
		t.Fatalf("queued = %v, want gamma", got)
	}
	if err := tt.Click("Delete queued message: gamma"); err != nil {
		t.Fatalf("click delete on the last message: %v", err)
	}
	tt.Frame()
	if tt.HasText("Task queue") {
		t.Fatalf("the card is still shown with an empty queue: %q", tt.Texts())
	}
	a.stop()
	waitIdle(t, tt, a)
}
