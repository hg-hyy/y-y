package app

import (
	"github.com/microsoft/agent-framework-go/message"
)

// queuedMsg is a message typed while a run was in flight. It waits in the
// session's injection queue for the next model call; the composer lists
// these above its field until the agent picks them up.
type queuedMsg struct {
	id   int
	text string
}

// pendingInjectedKey is the session-state key the framework keeps its message
// injection queue under (agent/messageinjection.go). yy clears it when a
// queued message is dropped or the run ends before picking it up, so a later
// run never injects it unexpectedly.
const pendingInjectedKey = "agent.pendingInjectedMessages"

// cloneQueue copies a chat's queue for the view's signal.
func cloneQueue(q []queuedMsg) []queuedMsg {
	if len(q) == 0 {
		return nil
	}
	return append([]queuedMsg(nil), q...)
}

// pendingSuffix is how many items at the front of q the agent has already
// picked up: pending is the session's queue, which drains from the front and
// grows at the end, so it is always a suffix of q.
func pendingSuffix(q []queuedMsg, pending []string) int {
	n := len(q) - len(pending)
	if n < 0 {
		return 0
	}
	if n > len(q) {
		return len(q)
	}
	return n
}

// syncQueue drops from every chat's queue the messages the agent has already
// picked up: the session's pending list is the truth.
func (a *app) syncQueue() {
	for _, c := range a.convs.Peek() {
		if len(c.queue) == 0 {
			continue
		}
		sess := a.model.getSession(c.id)
		if sess == nil {
			continue
		}
		pending, err := sess.PendingMessages()
		if err != nil {
			continue
		}
		texts := make([]string, 0, len(pending))
		for _, m := range pending {
			if m == nil {
				continue
			}
			texts = append(texts, m.Contents.Text())
		}
		used := pendingSuffix(c.queue, texts)
		if used == 0 {
			continue
		}
		c.queue = append([]queuedMsg(nil), c.queue[used:]...)
		if len(c.queue) == 0 {
			c.queue = nil
		}
		if a.cur == c {
			a.queued.Set(cloneQueue(c.queue))
		}
	}
}

// dropQueued removes one message that has not been picked up yet, from the
// list and from the session's injection queue, so the next model call never
// sees it.
func (a *app) dropQueued(c *conversation, id int) {
	if c == nil {
		return
	}
	// A message the agent already picked up is not in the queue any more.
	a.syncQueue()
	idx := -1
	for i, q := range c.queue {
		if q.id == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		return
	}
	c.queue = append(append([]queuedMsg(nil), c.queue[:idx]...), c.queue[idx+1:]...)
	if len(c.queue) == 0 {
		c.queue = nil
	}
	if sess := a.model.getSession(c.id); sess != nil {
		sess.Delete(pendingInjectedKey)
		for _, q := range c.queue {
			_ = sess.EnqueueMessages(message.NewText(q.text))
		}
	}
	if a.cur == c {
		a.queued.Set(cloneQueue(c.queue))
	}
}

// clearQueue forgets a chat's waiting messages and empties the session's
// injection queue so a later run cannot pick them up.
func (a *app) clearQueue(c *conversation) {
	if c == nil || len(c.queue) == 0 {
		return
	}
	if sess := a.model.getSession(c.id); sess != nil {
		sess.Delete(pendingInjectedKey)
	}
	c.queue = nil
	if a.cur == c {
		a.queued.Set(nil)
	}
}
