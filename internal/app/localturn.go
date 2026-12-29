package app

import (
	"strings"
	"sync"

	"yy/internal/remote"
)

// localTurns keeps the remote publisher of locally started turns keyed by
// the reply turn id, so the agent's stream and done can publish without
// widening turn.
type localTurns struct {
	mu sync.Mutex
	m  map[int]remote.Publisher
}

func (l *localTurns) put(id int, pub remote.Publisher) {
	if id == 0 || pub == nil {
		return
	}
	l.mu.Lock()
	if l.m == nil {
		l.m = map[int]remote.Publisher{}
	}
	l.m[id] = pub
	l.mu.Unlock()
}

func (l *localTurns) get(id int) remote.Publisher {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.m[id]
}

func (l *localTurns) take(id int) remote.Publisher {
	l.mu.Lock()
	defer l.mu.Unlock()
	pub := l.m[id]
	delete(l.m, id)
	return pub
}

// localTurnPublisher returns an event publisher for a turn started on the
// desktop in chat c when the remote server is running. Every chat the person
// runs on the desktop is published, not only those in the remote workspace:
// a paired phone follows the chat's live state wherever it works (a project
// or a worktree included), so it never shows idle while the desktop runs a
// turn. It returns nil when remote is off or for a side chat.
func (a *app) localTurnPublisher(c *conversation) remote.Publisher {
	if c == nil || c.side {
		return nil
	}
	srv := a.remoteServer()
	if srv == nil {
		return nil
	}
	return srv.LocalTurn(c.sid)
}

// startLocalTurn publishes the opening events of a local turn in c and
// keeps its publisher for the reply turn, so phones following the chat see
// the turn's status, text, tools, artifacts and end. It returns nil when the
// chat is not published.
func (a *app) startLocalTurn(c *conversation, reply *turn, userText string) remote.Publisher {
	pub := a.localTurnPublisher(c)
	if pub == nil {
		return nil
	}
	if reply != nil {
		a.localTurns.put(reply.id, pub)
	}
	if strings.TrimSpace(userText) != "" {
		pub.Publish(remote.Event{Type: remote.EventUser, Text: userText})
	}
	pub.Publish(remote.Event{Type: remote.EventStatus, Phase: "running", Text: "yy 正在处理…"})
	return pub
}

// finishTurn marks a reply turn done and, when it was a local turn phones
// follow, tells them the turn ended. It runs on the window thread inside
// done, before a queued next turn starts.
func (a *app) finishTurn(t *turn) {
	t.done.Set(true)
	if pub := a.localTurns.take(t.id); pub != nil {
		pub.Publish(remote.Event{Type: remote.EventTurnDone})
	}
}
