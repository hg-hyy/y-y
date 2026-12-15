package main

import (
	"context"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/microsoft/agent-framework-go/agent"
)

// conversation is one chat: what it holds, the agent's session for it, and
// what runs in it, so that opening another one leaves this one as it was.
type conversation struct {
	id int
	// proj is the project the chat belongs to, 0 for none.
	proj   int
	title  *ui.Signal[string]
	turns  []*turn
	sess   *agent.Session
	busy   bool
	cancel context.CancelFunc
	began  time.Time
}

// newConversation makes a chat and puts it at the top of the list.
func (a *app) newConversation() *conversation {
	a.convSeq++
	c := &conversation{
		id:    a.convSeq,
		proj:  a.projID.Peek(),
		title: ui.NewSignal("New chat"),
		began: time.Now(),
	}
	a.convs.Update(func(cs []*conversation) []*conversation {
		return append([]*conversation{c}, cs...)
	})
	a.refreshChats()
	return c
}

// openConversation shows c in the window, keeping what the one before it held.
func (a *app) openConversation(c *conversation) {
	if c == nil || c == a.cur {
		return
	}
	if a.cur != nil {
		a.cur.turns = a.turns.Peek()
		a.cur.busy = a.busy.Peek()
		a.cur.cancel = a.cancel
	}
	a.cur = c
	a.active.Set(c.id)
	// The window is in the chat's project now: its chats in the list, its
	// folder in the explorer.
	if a.projID.Peek() != c.proj {
		a.projID.Set(c.proj)
		a.refreshChats()
	}
	a.turns.Set(c.turns)
	a.busy.Set(c.busy)
	a.cancel = c.cancel
	a.pinned = true
	a.now.Set(time.Now())
	a.followProject()
	if a.c != nil {
		// The list lays the new messages out before it can show their end.
		a.c.After(20*time.Millisecond, a.pinToEnd)
	}
}

// newChat starts a conversation, leaving the one before it in the list.
func (a *app) newChat() {
	c := a.newConversation()
	a.openConversation(c)
	a.draft.Set("")
}

// conversationOf finds the chat a turn is in.
func (a *app) conversationOf(t *turn) *conversation {
	for _, c := range a.convs.Peek() {
		if c.id == t.conv {
			return c
		}
	}
	return nil
}

// conversationByID finds a chat.
func (a *app) conversationByID(id int) *conversation {
	for _, c := range a.convs.Peek() {
		if c.id == id {
			return c
		}
	}
	return nil
}

// nameConversation gives a chat its name, from its first question.
func nameConversation(c *conversation, question string) {
	if c.title.Peek() != "New chat" {
		return
	}
	title := strings.Join(strings.Fields(question), " ")
	if r := []rune(title); len(r) > 42 {
		title = strings.TrimSpace(string(r[:42])) + "…"
	}
	c.title.Set(title)
}

// when says when a chat began, as a list of chats does.
func when(t time.Time) string {
	d := time.Since(t)
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return plural(int(d.Minutes()), "min ago")
	case d < 24*time.Hour:
		return t.Format("15:04")
	case d < 48*time.Hour:
		return "yesterday"
	}
	return t.Format("Jan 2")
}

func plural(n int, unit string) string {
	if n == 1 {
		return "1 " + unit
	}
	return itoa(n) + " " + unit
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	return string(b)
}
