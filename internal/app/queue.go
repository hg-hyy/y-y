package app

import (
	"strings"

	"github.com/microsoft/agent-framework-go/message"
)

// queuedKind says when a message typed while a run was in flight is sent.
type queuedKind int

const (
	// queueNext waits in the queue card and becomes a new turn once the run
	// in flight ends: its own turn card, its own tool budget and its own
	// reply. It is not handed to the session, so no model call can pick it
	// up early.
	queueNext queuedKind = iota
	// queueInject is a steer: the agent picks it up at the start of its next
	// model call and it joins the turn in flight. A steer the agent did not
	// pick up before the turn ends falls back to queueNext, so a message the
	// user typed is never lost.
	queueInject
)

// queuedMsg is a message typed while a run was in flight.
type queuedMsg struct {
	id   int
	text string
	// atts are the images and files that came with the message.
	atts []*attachment
	kind queuedKind
	// bubble is the user turn a steer shows in the thread until the agent
	// picks it up; it goes away again when the steer is edited or dropped,
	// or falls back to a next turn.
	bubble *turn
	// expanded is whether the queue card shows the whole message; a view
	// state only, never saved.
	expanded bool
}

// pendingInjectedKey is the session-state key the framework keeps its message
// injection queue under (agent/messageinjection.go). yy clears it when a
// chat's steers are dropped or the run ends before picking them up, so a
// later run never injects them unexpectedly.
const pendingInjectedKey = "agent.pendingInjectedMessages"

// The states a steered message's bubble shows under its text: received once
// yy has the message and it waits for the next model call, injected once a
// model call has picked it up.
const (
	steerReceived = "received"
	steerInjected = "injected"
)

// steerStatus is the line under a steered message's bubble: that yy has the
// message and whether a model call has picked it up. Empty for an ordinary
// message.
func steerStatus(state string) string {
	switch state {
	case steerReceived:
		return tr("Steer · yy received it · handled at the next model call", "插话 · yy 已收到 · 将在下次模型调用时处理")
	case steerInjected:
		return tr("Steer · yy received it · injected into this turn", "插话 · yy 已收到 · 已注入本轮")
	}
	return ""
}

// cloneQueue copies a chat's queue for the view's signal.
func cloneQueue(q []queuedMsg) []queuedMsg {
	if len(q) == 0 {
		return nil
	}
	return append([]queuedMsg(nil), q...)
}

// publishQueue hands the chat's queue to the view when it is the chat on
// show. An empty queue opens the card again, so the next batch of queued
// messages does not start folded from an earlier choice.
func (a *app) publishQueue(c *conversation) {
	if c != nil && a.cur == c {
		q := cloneQueue(c.queue)
		a.queued.Set(q)
		if len(q) == 0 {
			a.queueFolded.Set(false)
		}
	}
}

// toggleQueuedExpanded flips whether the queue card shows the whole text of
// one queued message: a view state of the item, kept until it leaves the
// queue and never saved.
func (a *app) toggleQueuedExpanded(c *conversation, id int) {
	if c == nil || a.cur != c {
		return
	}
	idx := queueIndex(c.queue, id)
	if idx < 0 {
		return
	}
	c.queue[idx].expanded = !c.queue[idx].expanded
	a.publishQueue(c)
}

// queueIndex finds a queued message by its id; -1 when it is not queued.
func queueIndex(q []queuedMsg, id int) int {
	for i := range q {
		if q[i].id == id {
			return i
		}
	}
	return -1
}

// enqueueNext puts a message typed during a run into the chat's queue: it
// waits in the card and becomes a new turn once the run in flight ends.
func (a *app) enqueueNext(c *conversation, text string, atts []*attachment) int {
	if c == nil {
		return 0
	}
	a.ids++
	id := a.ids
	c.queue = append(c.queue, queuedMsg{id: id, text: text, atts: atts})
	a.publishQueue(c)
	return id
}

// sessionPendingTexts is the session's injection queue as plain strings.
func (a *app) sessionPendingTexts(c *conversation) []string {
	sess := a.chatModel(c).getSession(c.id)
	if sess == nil {
		return nil
	}
	pending, err := sess.PendingMessages()
	if err != nil {
		return nil
	}
	texts := make([]string, 0, len(pending))
	for _, m := range pending {
		if m != nil {
			texts = append(texts, m.Contents.Text())
		}
	}
	return texts
}

// syncPending makes the session's injection queue match the chat's steers, in
// order: the framework drains that queue on each model call, so it holds
// exactly the steers not yet picked up.
func (a *app) syncPending(c *conversation) {
	sess := a.chatModel(c).getSession(c.id)
	if sess == nil {
		return
	}
	sess.Delete(pendingInjectedKey)
	for _, q := range c.queue {
		if q.kind == queueInject {
			_ = sess.EnqueueMessages(message.NewText(q.text))
		}
	}
}

// syncQueueOf drops from c's queue the steers the agent has already picked
// up: the session's pending list holds only the ones still waiting, in the
// order of the queue, so the inject items before them are gone.
func (a *app) syncQueueOf(c *conversation) {
	if c == nil || len(c.queue) == 0 {
		return
	}
	var injectIdx []int
	for i, q := range c.queue {
		if q.kind == queueInject {
			injectIdx = append(injectIdx, i)
		}
	}
	if len(injectIdx) == 0 {
		return
	}
	sess := a.chatModel(c).getSession(c.id)
	if sess == nil {
		return
	}
	pending, err := sess.PendingMessages()
	if err != nil {
		return
	}
	texts := make([]string, 0, len(pending))
	for _, m := range pending {
		if m != nil {
			texts = append(texts, m.Contents.Text())
		}
	}
	// The pending list is a suffix of the inject items: the ones before it
	// were drained by a model call.
	used := len(injectIdx) - len(texts)
	if used <= 0 || used > len(injectIdx) {
		return
	}
	for i := 0; i < len(texts) && used+i < len(injectIdx); i++ {
		if c.queue[injectIdx[used+i]].text != texts[i] {
			return // the session holds something else: leave the queue alone
		}
	}
	drop := make(map[int]bool, used)
	for i := 0; i < used; i++ {
		idx := injectIdx[i]
		drop[idx] = true
		// The agent picked this steer up at a model call: its bubble stays in
		// the thread and now says so.
		if b := c.queue[idx].bubble; b != nil && b.steer != nil {
			b.steer.Set(steerInjected)
		}
	}
	out := make([]queuedMsg, 0, len(c.queue)-used)
	for i, q := range c.queue {
		if !drop[i] {
			out = append(out, q)
		}
	}
	if len(out) == 0 {
		c.queue = nil
	} else {
		c.queue = out
	}
	a.publishQueue(c)
}

// syncQueue drops from every chat's queue the steers the agent has already
// picked up.
func (a *app) syncQueue() {
	for _, c := range a.convs.Peek() {
		a.syncQueueOf(c)
	}
}

// injectQueued turns a queued message into a steer: the agent picks it up at
// the start of its next model call, and the message shows in the thread as a
// turn of the user's until then. It reports whether the message is marked.
func (a *app) injectQueued(c *conversation, id int) bool {
	if c == nil || !c.busy {
		return false
	}
	a.syncQueueOf(c)
	idx := queueIndex(c.queue, id)
	if idx < 0 {
		return false
	}
	if c.queue[idx].kind == queueInject {
		return true
	}
	if a.chatModel(c).getSession(c.id) == nil {
		a.toast(tr("The run has not started yet: try again in a moment.", "任务还没开始：请稍等片刻再试。"))
		return false
	}
	c.queue[idx].kind = queueInject
	a.syncPending(c)
	bubble := a.newTurnIn(c, true)
	bubble.text.Set(c.queue[idx].text)
	bubble.steer.Set(steerReceived)
	c.queue[idx].bubble = bubble
	a.pinToEndFor(bubble)
	a.publishQueue(c)
	if c == a.cur {
		a.toast(tr("yy has your message: it will be handled at the next model call.", "yy 已收到，将在下次模型调用时处理。"))
	}
	return true
}

// demoteInjects turns steers the agent never picked up into queued next
// turns, keeping their order and taking their thread bubbles away again: the
// message shows as an ordinary turn once it is sent.
func (a *app) demoteInjects(c *conversation) {
	changed := false
	for i := range c.queue {
		if c.queue[i].kind != queueInject {
			continue
		}
		a.removeTurnOf(c, c.queue[i].bubble)
		c.queue[i].kind = queueNext
		c.queue[i].bubble = nil
		changed = true
	}
	if changed {
		a.publishQueue(c)
	}
}

// removeQueuedAt takes the item at idx out of c's queue.
func (a *app) removeQueuedAt(c *conversation, idx int) {
	out := make([]queuedMsg, 0, len(c.queue)-1)
	out = append(out, c.queue[:idx]...)
	out = append(out, c.queue[idx+1:]...)
	if len(out) == 0 {
		c.queue = nil
		return
	}
	c.queue = out
}

// removeTurnOf takes a turn out of its chat's thread.
func (a *app) removeTurnOf(c *conversation, t *turn) {
	if t == nil {
		return
	}
	drop := func(ts []*turn) []*turn {
		out := make([]*turn, 0, len(ts))
		for _, x := range ts {
			if x != t {
				out = append(out, x)
			}
		}
		return out
	}
	if c != nil && a.cur == c {
		a.turns.Update(drop)
		return
	}
	if c != nil {
		c.turns = drop(c.turns)
	}
}

// editQueued takes a queued message back out of the queue and puts it into
// the composer. A draft that already has text is kept: the message follows it
// after a blank line, so neither the draft nor the message is lost.
func (a *app) editQueued(c *conversation, id int) bool {
	if c == nil || a.cur != c {
		return false
	}
	a.syncQueueOf(c)
	idx := queueIndex(c.queue, id)
	if idx < 0 {
		return false
	}
	q := c.queue[idx]
	a.removeQueuedAt(c, idx)
	if q.kind == queueInject {
		a.removeTurnOf(c, q.bubble)
		a.syncPending(c)
	}
	a.publishQueue(c)
	if strings.TrimSpace(a.draft.Peek()) == "" {
		a.draft.Set(q.text)
	} else {
		a.draft.Set(strings.TrimRight(a.draft.Peek(), "\n") + "\n\n" + q.text)
	}
	if len(q.atts) > 0 {
		a.atts.Set(append(append([]*attachment(nil), a.atts.Peek()...), q.atts...))
	}
	return true
}

// dropQueued removes one queued message the agent has not picked up yet: a
// steer also leaves the session's injection queue and the thread, so the next
// model call never sees it.
func (a *app) dropQueued(c *conversation, id int) {
	if c == nil {
		return
	}
	a.syncQueueOf(c)
	idx := queueIndex(c.queue, id)
	if idx < 0 {
		return
	}
	q := c.queue[idx]
	a.removeQueuedAt(c, idx)
	if q.kind == queueInject {
		a.removeTurnOf(c, q.bubble)
		a.syncPending(c)
	}
	a.publishQueue(c)
}

// clearQueue forgets a chat's waiting messages and empties the session's
// injection queue so a later run cannot pick them up.
func (a *app) clearQueue(c *conversation) {
	if c == nil {
		return
	}
	for i := range c.queue {
		if c.queue[i].kind == queueInject {
			a.removeTurnOf(c, c.queue[i].bubble)
		}
	}
	if sess := a.chatModel(c).getSession(c.id); sess != nil {
		sess.Delete(pendingInjectedKey)
	}
	if len(c.queue) == 0 {
		return
	}
	c.queue = nil
	a.publishQueue(c)
}

// settleQueue runs when a turn of c has ended: steers the agent never picked
// up become queued next turns (their thread bubbles go away with them), the
// session's injection queue is cleared, and the next queued message starts as
// a new turn unless something else (a remote prompt) already took c.
func (a *app) settleQueue(c *conversation) {
	if c == nil || c.deleted || len(c.queue) == 0 {
		return
	}
	a.syncQueueOf(c)
	if len(c.queue) == 0 {
		return
	}
	a.demoteInjects(c)
	if sess := a.chatModel(c).getSession(c.id); sess != nil {
		sess.Delete(pendingInjectedKey)
	}
	a.startNextQueued(c)
}

// startNextQueued starts the head of c's queue as a new turn once c is free.
// The message leaves the card and becomes an ordinary turn: its own user
// bubble, tool budget and reply.
func (a *app) startNextQueued(c *conversation) {
	if c == nil || c.deleted || c.busy || len(c.queue) == 0 {
		return
	}
	if a.pendingSendBlock(c) != "" {
		// The chat is compacting or tidying memory: the queued message keeps
		// its place in the card until that finishes.
		return
	}
	q := c.queue[0]
	if q.kind == queueInject {
		return
	}
	c.queue = c.queue[1:]
	if len(c.queue) == 0 {
		c.queue = nil
	}
	a.publishQueue(c)
	a.beginSendWith(c, q.text, q.atts)
}
