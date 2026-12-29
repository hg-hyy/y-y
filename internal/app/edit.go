package app

import (
	"context"
	"strings"
	"time"
)

// beginEdit opens the message where it sits, with its current text ready to
// change. Editing while a run is in flight would race with that run's answer.
func (a *app) beginEdit(t *turn) {
	if t == nil || !t.mine || a.busy.Get() {
		return
	}
	a.editText.Set(t.text.Peek())
	a.editID.Set(t.id)
}

// cancelEdit closes the editor without touching the message.
func (a *app) cancelEdit() {
	a.editID.Set(0)
}

// resend saves the edited text and answers it again from here: every turn
// after the edited one is dropped, so the old answer cannot linger beside the
// new question, while the turns before it stay in the transcript as history.
func (a *app) resend(t *turn) {
	if t == nil || a.busy.Get() {
		return
	}
	text := strings.TrimSpace(a.editText.Peek())
	if text == "" {
		a.cancelEdit()
		return
	}
	conv := t.conv
	c := a.conversationOf(t)
	if c == nil {
		c = a.cur
	}
	if c == nil {
		a.cancelEdit()
		return
	}
	if msg := a.pendingSendBlock(c); msg != "" {
		a.toast(msg)
		return
	}
	// Drop the turns after this one, then update the message in place.
	truncate := func(ts []*turn) []*turn {
		out := make([]*turn, 0, len(ts))
		for _, x := range ts {
			out = append(out, x)
			if x == t {
				break
			}
		}
		return out
	}
	if c != nil && c != a.cur {
		c.turns = truncate(c.turns)
	} else {
		a.turns.Update(truncate)
	}
	t.text.Set(text)
	t.began = time.Now()
	a.cancelEdit()
	// The agent's memory holds the answer we just threw away; start fresh.
	a.forgetChatSession(conv)
	store := a.ensureStore(c)
	if store == nil {
		reply := a.newTurnIn(c, false)
		reply.err.Set(storeErrorText(c, tr("its transcript folder could not be opened.", "无法打开聊天记录文件夹。")))
		reply.done.Set(true)
		return
	}
	if store != nil {
		// Keep the history before the edited message: only what came from
		// that message on is dropped, so the model still remembers the
		// earlier turns. An unknown start keeps the transcript as it is.
		if t.start >= 0 {
			store.Rewind(t.start)
		}
		t.start = store.Len()
	}
	reply := a.newTurnIn(c, false)
	reply.store = store
	reply.owner = t
	prompt := a.firstPrompt(c, store, expandFileAtts(a.expandAtRefs(text), t.atts))
	pub := a.startLocalTurn(c, reply, text)
	// Mark the chat that owns this run as running, whether or not it is the
	// one on show: its sidebar row shows the spinner instead of the done
	// mark, and switching to it keeps the loading state.
	c.busy = true
	if c.running != nil {
		c.running.Set(true)
	}
	a.running++
	a.startTicker()
	ctx, cancel := context.WithCancel(context.Background())
	a.setCancel(c.id, cancel)
	if c == a.cur {
		a.busy.Set(true)
		a.pinned = true
		a.pinToEnd()
	}
	go func() {
		defer cancel()
		defer a.done(reply)
		if err := a.runTurn(ctx, reply, prompt, t.atts); err != nil && ctx.Err() == nil {
			a.fail(reply, err)
			if pub != nil {
				pub.Publish(remoteErrorEvent(err))
			}
		}
	}()
}
