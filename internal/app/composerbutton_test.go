package app

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// roundButtonInfo reads the composer's one round button, named Send or Stop.
func roundButtonInfo(t *testing.T, tt *ui.Tester) (ui.AccessInfo, bool) {
	t.Helper()
	if info, ok := tt.AccessByRole(ui.RoleButton, "Send"); ok {
		return info, true
	}
	return tt.AccessByRole(ui.RoleButton, "Stop")
}

// TestComposerOneButtonIdle checks the single round button while no run is in
// flight: Send, disabled while the composer is empty, enabled once it holds
// text, and never Stop.
func TestComposerOneButtonIdle(t *testing.T) {
	isolateHome(t)
	_, baseURL := newFakeModel(t, modelTurn{text: "answer"})
	a := newTestApp(t, config{BaseURL: baseURL, APIKey: "test", Model: "m", Theme: "dark", Approval: "auto"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()

	info, ok := roundButtonInfo(t, tt)
	if !ok || info.Name != "Send" || !info.Disabled {
		t.Fatalf("empty idle composer button = %+v ok=%v, want a disabled Send", info, ok)
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "Stop"); ok {
		t.Fatal("the Stop button shows while idle")
	}
	if err := tt.Focus("Ask a follow up"); err != nil {
		t.Fatal(err)
	}
	tt.Type("hello")
	tt.Frame()
	info, ok = roundButtonInfo(t, tt)
	if !ok || info.Name != "Send" || info.Disabled {
		t.Fatalf("idle composer with text button = %+v ok=%v, want an enabled Send", info, ok)
	}
	a.draft.Set("")
	tt.Frame()
	info, ok = roundButtonInfo(t, tt)
	if !ok || info.Name != "Send" || !info.Disabled {
		t.Fatalf("idle composer after clearing button = %+v ok=%v, want a disabled Send", info, ok)
	}
}

// TestComposerOneButtonBusyShowsStop checks a run in flight with an empty
// composer shows Stop, its tooltip names Esc, Send is gone, and clicking it
// stops the run.
func TestComposerOneButtonBusyShowsStop(t *testing.T) {
	isolateHome(t)
	fm, baseURL := newFakeModel(t, modelTurn{text: "slow", delay: 5 * time.Second})
	a := newTestApp(t, config{BaseURL: baseURL, APIKey: "test", Model: "m", Theme: "dark", Approval: "auto"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()

	sendPrompt(t, tt, "start")
	waitRequests(t, tt, fm, 1)
	tt.Frame()
	info, ok := roundButtonInfo(t, tt)
	if !ok || info.Name != "Stop" || info.Disabled {
		t.Fatalf("busy composer button = %+v ok=%v, want an enabled Stop", info, ok)
	}
	if !strings.Contains(info.Description, "Esc") {
		t.Fatalf("Stop tooltip = %q, want it to name Esc", info.Description)
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "Send"); ok {
		t.Fatal("the Send button still shows while a run is in flight and the composer is empty")
	}
	if err := tt.Click("Stop"); err != nil {
		t.Fatalf("click Stop: %v", err)
	}
	waitIdle(t, tt, a)
	info, ok = roundButtonInfo(t, tt)
	if !ok || info.Name != "Send" || !info.Disabled {
		t.Fatalf("after stopping button = %+v ok=%v, want a disabled Send", info, ok)
	}
}

// TestComposerOneButtonBusyWithTextSendsToQueue types into the composer while
// a run is in flight: the button stays Send, clicking it queues the message
// right away, clears the field and turns the button into Stop.
func TestComposerOneButtonBusyWithTextSendsToQueue(t *testing.T) {
	isolateHome(t)
	fm, baseURL := newFakeModel(t,
		modelTurn{text: "slow", delay: 5 * time.Second},
		modelTurn{text: "next answer"},
	)
	a := newTestApp(t, config{BaseURL: baseURL, APIKey: "test", Model: "m", Theme: "dark", Approval: "auto"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()

	sendPrompt(t, tt, "start")
	waitRequests(t, tt, fm, 1)
	if err := tt.Focus("Ask a follow up"); err != nil {
		t.Fatal(err)
	}
	tt.Type("queued task")
	tt.Frame()
	info, ok := roundButtonInfo(t, tt)
	if !ok || info.Name != "Send" || info.Disabled {
		t.Fatalf("busy composer with text button = %+v ok=%v, want an enabled Send", info, ok)
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "Stop"); ok {
		t.Fatal("Stop shows while the composer holds text to send")
	}
	if err := tt.Click("Send"); err != nil {
		t.Fatalf("click Send: %v", err)
	}
	tt.Frame()
	if got := queuedTexts(a); len(got) != 1 || got[0] != "queued task" {
		t.Fatalf("queued = %v, want the message queued right away", got)
	}
	if got := a.draft.Peek(); got != "" {
		t.Fatalf("draft = %q, want empty after sending", got)
	}
	if got := pendingTexts(t, a); len(got) != 0 {
		t.Fatalf("session pending = %v, want none: sending during a run queues, it does not steer", got)
	}
	if turns := a.turns.Peek(); len(turns) != 2 {
		t.Fatalf("turns = %d while the run is in flight, want 2", len(turns))
	}
	if !tt.HasText("Task queue (1)") || !tt.HasText("queued task") {
		t.Fatalf("the queue card does not show the message right away: %q", tt.Texts())
	}
	if info, ok := roundButtonInfo(t, tt); !ok || info.Name != "Stop" {
		t.Fatalf("button after queueing = %+v ok=%v, want Stop", info, ok)
	}
	a.stop()
	waitIdle(t, tt, a)
}

// TestComposerOneButtonSendCooldown clicks Stop right after sending during a
// run: the click within the cooldown is ignored so a double click on send
// does not stop the run; once the cooldown is over Stop ends the run and the
// queued message still starts as the next turn.
func TestComposerOneButtonSendCooldown(t *testing.T) {
	isolateHome(t)
	fm, baseURL := newFakeModel(t,
		modelTurn{text: "slow", delay: 5 * time.Second},
		modelTurn{text: "next answer"},
	)
	a := newTestApp(t, config{BaseURL: baseURL, APIKey: "test", Model: "m", Theme: "dark", Approval: "auto"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()

	sendPrompt(t, tt, "start")
	waitRequests(t, tt, fm, 1)
	if err := tt.Focus("Ask a follow up"); err != nil {
		t.Fatal(err)
	}
	tt.Type("queued task")
	tt.Frame()
	if err := tt.Click("Send"); err != nil {
		t.Fatalf("click Send: %v", err)
	}
	tt.Frame()
	if info, ok := roundButtonInfo(t, tt); !ok || info.Name != "Stop" {
		t.Fatalf("button after queueing = %+v ok=%v, want Stop", info, ok)
	}
	if err := tt.Click("Stop"); err != nil {
		t.Fatalf("click Stop within the cooldown: %v", err)
	}
	tt.Frame()
	if !a.busy.Peek() {
		t.Fatal("the Stop click within the cooldown ended the run")
	}
	if fm.requests() != 1 {
		t.Fatalf("the model was called %d times, want 1: the run kept going", fm.requests())
	}
	if got := queuedTexts(a); len(got) != 1 || got[0] != "queued task" {
		t.Fatalf("queued = %v after the ignored Stop click, want the message kept", got)
	}

	time.Sleep(stopClickCooldown + 150*time.Millisecond)
	tt.Frame()
	if err := tt.Click("Stop"); err != nil {
		t.Fatalf("click Stop after the cooldown: %v", err)
	}
	waitTurnDone(t, tt, a, 4)
	turns := a.turns.Peek()
	if got := turns[1].text.Peek(); got == "slow" {
		t.Fatalf("first reply = %q: the Stop click after the cooldown did not stop the run", got)
	}
	if got := turns[3].text.Peek(); got != "next answer" {
		t.Fatalf("second reply = %q, want the queued message to run as the next turn", got)
	}
	waitIdle(t, tt, a)
}

// TestComposerOneButtonBusyWithPendingContent checks the button counts a
// folded long paste and a file attachment as something to send even with an
// empty field: Send shows while the run is in flight and clicking it queues
// them.
func TestComposerOneButtonBusyWithPendingContent(t *testing.T) {
	isolateHome(t)
	fm, baseURL := newFakeModel(t,
		modelTurn{text: "slow", delay: 5 * time.Second},
		modelTurn{text: "next answer"},
	)
	a := newTestApp(t, config{BaseURL: baseURL, APIKey: "test", Model: "m", Theme: "dark", Approval: "auto"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()

	sendPrompt(t, tt, "start")
	waitRequests(t, tt, fm, 1)

	if !a.foldPaste(longPaste("")) {
		t.Fatal("the long paste did not fold")
	}
	tt.Frame()
	if info, ok := roundButtonInfo(t, tt); !ok || info.Name != "Send" || info.Disabled {
		t.Fatalf("button with a folded paste = %+v ok=%v, want an enabled Send", info, ok)
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "Stop"); ok {
		t.Fatal("Stop shows while a folded paste waits to be sent")
	}
	if err := tt.Click("Send"); err != nil {
		t.Fatalf("click Send with the folded paste: %v", err)
	}
	tt.Frame()
	q := a.queued.Peek()
	if len(q) != 1 || len(q[0].text) <= pasteFoldChars {
		t.Fatalf("queued = %d items, first %d runes, want the folded paste queued as its own message", len(q), len(q[0].text))
	}
	if got := a.atts.Peek(); len(got) != 0 {
		t.Fatalf("attachments = %d, want none after the paste left the composer", len(got))
	}
	if info, ok := roundButtonInfo(t, tt); !ok || info.Name != "Stop" {
		t.Fatalf("button after queueing the paste = %+v ok=%v, want Stop", info, ok)
	}

	a.atts.Set([]*attachment{{id: 9901, name: "notes.txt", path: "notes.txt"}})
	tt.Frame()
	if info, ok := roundButtonInfo(t, tt); !ok || info.Name != "Send" || info.Disabled {
		t.Fatalf("button with a file attachment = %+v ok=%v, want an enabled Send", info, ok)
	}
	if err := tt.Click("Send"); err != nil {
		t.Fatalf("click Send with the attachment: %v", err)
	}
	tt.Frame()
	q = a.queued.Peek()
	if len(q) != 2 || len(q[1].atts) != 1 || q[1].atts[0].name != "notes.txt" {
		t.Fatalf("queued = %d items, second attachments %d, want the file queued with the message", len(q), len(q[len(q)-1].atts))
	}
	a.stop()
	waitIdle(t, tt, a)
}

// TestComposerIMEEnterDoesNotSend composes Chinese text with an input method
// and presses Enter while it is still composing: nothing is sent; once the
// composition is committed Enter sends it.
func TestComposerIMEEnterDoesNotSend(t *testing.T) {
	isolateHome(t)
	fm, baseURL := newFakeModel(t, modelTurn{text: "answer"})
	a := newTestApp(t, config{BaseURL: baseURL, APIKey: "test", Model: "m", Theme: "dark", Approval: "auto"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()

	if err := tt.Focus("Ask a follow up"); err != nil {
		t.Fatal(err)
	}
	tt.Compose("nihao", 5)
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if a.busy.Peek() || len(a.turns.Peek()) != 0 || fm.requests() != 0 {
		t.Fatalf("Enter while composing sent the message: busy=%v turns=%d requests=%d",
			a.busy.Peek(), len(a.turns.Peek()), fm.requests())
	}
	tt.Type("你好")
	tt.Frame()
	if got := a.draft.Peek(); got != "你好" {
		t.Fatalf("draft = %q after committing the composition, want the committed text", got)
	}
	if info, ok := roundButtonInfo(t, tt); !ok || info.Name != "Send" || info.Disabled {
		t.Fatalf("button after committing = %+v ok=%v, want an enabled Send", info, ok)
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	waitRequests(t, tt, fm, 1)
	if turns := a.turns.Peek(); len(turns) < 2 || turns[0].text.Peek() != "你好" {
		t.Fatalf("turns = %d, want the committed text sent as the first turn", len(a.turns.Peek()))
	}
	waitIdle(t, tt, a)
}

// TestComposerEscapeStopsDuringCooldown checks Esc still stops the run while
// the stop button ignores clicks after a send: the queued message then runs
// as the next turn.
func TestComposerEscapeStopsDuringCooldown(t *testing.T) {
	isolateHome(t)
	fm, baseURL := newFakeModel(t,
		modelTurn{text: "slow", delay: 5 * time.Second},
		modelTurn{text: "next answer"},
	)
	a := newTestApp(t, config{BaseURL: baseURL, APIKey: "test", Model: "m", Theme: "dark", Approval: "auto"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()

	sendPrompt(t, tt, "start")
	waitRequests(t, tt, fm, 1)
	if err := tt.Focus("Ask a follow up"); err != nil {
		t.Fatal(err)
	}
	tt.Type("queued task")
	tt.Frame()
	if err := tt.Click("Send"); err != nil {
		t.Fatalf("click Send: %v", err)
	}
	tt.Frame()
	if !a.stopMuted() {
		t.Fatal("the stop button is not in its cooldown after queueing")
	}
	tt.Key(0, ui.KeyEscape)
	waitTurnDone(t, tt, a, 4)
	turns := a.turns.Peek()
	if got := turns[1].text.Peek(); got == "slow" {
		t.Fatalf("first reply = %q: Esc did not stop the run during the stop cooldown", got)
	}
	if got := turns[3].text.Peek(); got != "next answer" {
		t.Fatalf("second reply = %q, want the queued message to run as the next turn", got)
	}
	waitIdle(t, tt, a)
}
