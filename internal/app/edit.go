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
	// Drop the turns after this one, then update the message in place.
	a.turns.Update(func(ts []*turn) []*turn {
		out := make([]*turn, 0, len(ts))
		for _, x := range ts {
			out = append(out, x)
			if x == t {
				break
			}
		}
		return out
	})
	t.text.Set(text)
	t.began = time.Now()
	a.cancelEdit()
	// The agent's memory holds the answer we just threw away; start fresh.
	if sess := a.model.forgetSession(conv); sess != nil && a.history != nil {
		a.history.Unbind(sess)
	}
	c := a.conversationOf(t)
	if c == nil {
		c = a.cur
	}
	store := a.ensureStore(c)
	if store == nil {
		reply := a.newTurn(false)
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
	reply := a.newTurn(false)
	reply.store = store
	prompt := a.firstPrompt(c, store, text)
	a.cur.busy = true
	a.busy.Set(true)
	a.running++
	a.startTicker()
	ctx, cancel := context.WithCancel(context.Background())
	a.cancel = cancel
	a.cur.cancel = cancel
	if a.list != nil && a.list.Valid() {
		a.pinned = true
		a.list.ScrollToEnd()
	}
	go func() {
		defer cancel()
		if err := a.runTurn(ctx, reply, prompt); err != nil && ctx.Err() == nil {
			a.fail(reply, err)
		}
		a.done(reply)
	}()
}
