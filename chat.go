package main

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"

	"yy/internal/approval"
	"yy/internal/transcript"
)

// step is one line of what the agent did: a tool call, or a longer thought.
type step struct {
	id     int
	callID string
	// lead, strong and tail read as one line: "Read **3 dashboards**".
	lead, strong, tail string
	started            time.Time
	doneAt             time.Time
	done               *ui.Signal[bool]
}

// duration is how long the step took, or has been running.
func (s *step) duration(now time.Time) string {
	end := now
	if s.done.Peek() {
		end = s.doneAt
	}
	d := end.Sub(s.started)
	if d < time.Second {
		return "1s"
	}
	return fmt.Sprintf("%ds", int(d.Seconds()+0.5))
}

// turn is a message: the user's, or the agent's with what it did to answer.
type turn struct {
	id    int
	conv  int
	mine  bool
	text  *ui.Signal[string]
	done  *ui.Signal[bool]
	err   *ui.Signal[string]
	steps *ui.Signal[[]*step]
	began time.Time
	// store is the chat's transcript, which the run reads and writes.
	store *transcript.Store
}

// newTurn makes a turn, its signals, and its place in the conversation.
func (a *app) newTurn(mine bool) *turn {
	a.ids++
	t := &turn{
		id:    a.ids,
		conv:  a.cur.id,
		mine:  mine,
		text:  ui.NewSignal(""),
		done:  ui.NewSignal(false),
		err:   ui.NewSignal(""),
		steps: ui.NewSignalFunc[[]*step](nil, nil),
		began: time.Now(),
	}
	if mine {
		t.done.Set(true)
	}
	if a.cur != nil {
		t.store = a.cur.store
	}
	a.turns.Update(func(ts []*turn) []*turn { return append(ts, t) })
	return t
}

// send sends what the composer holds, and starts the agent on it. A line that
// starts with "/" is a command for yy itself and never reaches the model. The
// first message in an untrusted folder asks whether to trust it first.
func (a *app) send() {
	text := strings.TrimSpace(a.draft.Peek())
	if text == "" || a.busy.Peek() {
		return
	}
	a.draft.Set("")
	if a.command(text) {
		return
	}
	if p := a.projectByID(a.cur.proj); p != nil && !p.trustAsked {
		a.askTrust(p, text)
		return
	}
	a.beginSend(text)
}

// beginSend starts the agent on the message: the chat's turns, its transcript
// and the run itself.
func (a *app) beginSend(text string) {
	c := a.cur
	nameConversation(c, text)
	store := a.ensureStore(c)
	mine := a.newTurn(true)
	mine.text.Set(text)
	reply := a.newTurn(false)
	prompt := a.firstPrompt(c, store, text)

	a.cur.busy = true
	a.busy.Set(true)
	a.running++
	a.startTicker()
	ctx, cancel := context.WithCancel(context.Background())
	a.cancel = cancel
	// A send shows the new message even if the thread was scrolled up.
	if a.list != nil && a.list.Valid() {
		a.pinned = true
		a.list.ScrollToEnd()
	}
	go func() {
		defer cancel()
		err := a.runTurn(ctx, reply, prompt)
		if err != nil && ctx.Err() == nil {
			a.fail(reply, err)
		}
		a.done(reply)
	}()
}

// command runs a slash command of yy's own. It reports whether it handled the
// line; a line it does not know is sent to the model as ordinary text.
func (a *app) command(text string) bool {
	fields := strings.Fields(text)
	if len(fields) == 0 || !strings.HasPrefix(fields[0], "/") {
		return false
	}
	switch strings.ToLower(fields[0]) {
	case "/unsafe":
		on := !a.unsafeOn()
		if len(fields) > 1 {
			switch strings.ToLower(fields[1]) {
			case "on":
				on = true
			case "off":
				on = false
			default:
				a.notice(text, "Usage: /unsafe [on|off] — switches the session-only unsafe mode.")
				return true
			}
		}
		a.setUnsafe(on)
		if on {
			a.notice(text, "Unsafe mode is on for this session: tools run without asking and red lines are still refused. It is not saved and ends when yy closes.")
		} else {
			a.notice(text, "Unsafe mode is off: back to "+a.mode().Title()+".")
		}
		return true
	}
	return false
}

// unsafeOn reports whether the session-only unsafe mode is on.
func (a *app) unsafeOn() bool {
	return a.mode() == approval.Unsafe
}

// notice adds a local exchange to the chat: what the user typed and yy's
// answer, without asking the model.
func (a *app) notice(cmd, reply string) {
	mine := a.newTurn(true)
	mine.text.Set(cmd)
	t := a.newTurn(false)
	t.text.Set(reply)
	t.done.Set(true)
	a.pinToEndFor(t)
}

// stop cancels the run in flight.
func (a *app) stop() {
	if a.cancel != nil {
		a.cancel()
	}
}

// runTurn answers the prompt with the model. Without a key there is nothing
// to ask, so say so in the turn instead of leaving it blank.
func (a *app) runTurn(ctx context.Context, t *turn, prompt string) error {
	if strings.TrimSpace(a.cfg.APIKey) == "" {
		return fmt.Errorf("No API key set. Open the settings (⋯) and paste one to talk to a model.")
	}
	return a.ask(ctx, t, prompt)
}

// post runs fn in the window, on the main thread.
func (a *app) post(fn func()) {
	a.c.Post(fn)
}

// fail shows the error in the turn.
func (a *app) fail(t *turn, err error) {
	msg := err.Error()
	if i := strings.IndexByte(msg, '\n'); i >= 0 {
		msg = msg[:i]
	}
	if len(msg) > 300 {
		msg = msg[:300] + "…"
	}
	a.post(func() {
		t.err.Set(msg)
	})
}

// done finishes the turn, and the steps still running.
func (a *app) done(t *turn) {
	a.post(func() {
		for _, st := range t.steps.Peek() {
			if !st.done.Peek() {
				st.doneAt = time.Now()
				st.done.Set(true)
			}
		}
		t.done.Set(true)
		c := a.conversationOf(t)
		if c != nil {
			c.busy = false
			c.cancel = nil
		}
		if a.cur == nil || c != a.cur {
			// Another chat is open: its own state stays as it is.
			return
		}
		a.pinToEndFor(t)
		a.busy.Set(false)
		a.running--
		if a.running <= 0 {
			a.running = 0
			a.ticking = false
		}
		a.cancel = nil
	})
}

// elapsed is how long ago t was, in whole seconds.
func elapsed(t, now time.Time) string {
	d := now.Sub(t)
	if d < time.Second {
		return "1s"
	}
	return fmt.Sprintf("%ds", int(d.Seconds()+0.5))
}

// startTicker wakes the clock of the running steps, and keeps it waking while
// something runs.
func (a *app) startTicker() {
	if a.ticking {
		return
	}
	a.ticking = true
	a.now.Set(time.Now())
	a.tick()
}

func (a *app) tick() {
	if !a.ticking {
		return
	}
	a.now.Set(time.Now())
	a.c.After(250*time.Millisecond, a.tick)
}

// addStep adds a step to the turn, running. A call that already has a step
// keeps it: the same call can be reported by both the stream and the guard.
func (a *app) addStep(t *turn, callID, lead, strong, tail string) {
	if callID != "" {
		for _, st := range t.steps.Peek() {
			if st.callID == callID {
				return
			}
		}
	}
	a.ids++
	st := &step{
		id:      a.ids,
		callID:  callID,
		lead:    lead,
		strong:  strong,
		tail:    tail,
		started: time.Now(),
		done:    ui.NewSignal(false),
	}
	t.steps.Update(func(ss []*step) []*step { return append(ss, st) })
	a.pinToEndFor(t)
}

// endStep finishes the step of a call.
func (a *app) endStep(t *turn, callID string) {
	for _, st := range t.steps.Peek() {
		if st.callID == callID && !st.done.Peek() {
			st.doneAt = time.Now()
			st.done.Set(true)
		}
	}
}

// pinToEnd keeps the thread at its end while its reader stays there: it does
// nothing once the reader has scrolled away.
func (a *app) pinToEnd() {
	if !a.pinned || a.list == nil || !a.list.Valid() {
		return
	}
	a.list.ScrollToEnd()
}

// pinToEndFor pins the thread only for a turn of the chat on show: a run of
// another chat must not scroll this one.
func (a *app) pinToEndFor(t *turn) {
	if a.cur == nil || t.conv != a.cur.id {
		return
	}
	a.pinToEnd()
}

// visibleSteps says whether the turn shows what the agent did.
func visibleSteps(t *turn) bool {
	return len(t.steps.Get()) > 0
}

// workedFor is the line under a finished run: how long it took, and how many
// steps.
func workedFor(t *turn, now time.Time) string {
	d := now.Sub(t.began)
	if t.done.Get() && len(t.steps.Peek()) == 0 {
		return ""
	}
	secs := int(d.Seconds() + 0.5)
	if secs < 1 {
		secs = 1
	}
	n := len(t.steps.Peek())
	if n == 0 {
		return fmt.Sprintf("Worked for %ds", secs)
	}
	return fmt.Sprintf("Worked for %ds · %d steps", secs, n)
}

// markdownOptions is how yy shows a model's Markdown.
func markdownOptions() *markdown.Options {
	return &markdown.Options{
		Theme: &markdown.Theme{
			FontSize:       14.5,
			LineHeight:     1.62,
			CodeSize:       0.86,
			BlockSpacing:   0.85,
			Text:           fgText,
			Muted:          fgMuted,
			Link:           fgAccent,
			Strong:         fgText,
			StrongWeight:   style.Bold,
			Code:           fgText,
			CodeBackground: bgField,
		},
		PreserveLineBreaks: false,
		// Code wraps rather than scrolling sideways: a sideways scroller
		// takes the wheel over it, and the thread stops scrolling there.
		WrapCode: true,
	}
}
