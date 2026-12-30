package remote

import (
	"sync"
)

const (
	maxTurnEvents = 2000
	maxTurns      = 64
	maxSubBuffer  = 128
)

// turnLog is one turn's event stream kept in memory for yy_turn and /events.
type turnLog struct {
	events  []Event
	dropped int
	done    bool
}

// subscriber receives published events for one turn, one chat (every turn
// bound to it), or all turns when both are empty. A slow subscriber drops
// events instead of blocking the turn.
type subscriber struct {
	ch      chan Event
	turn    string
	session string
}

// hub fans a turn's events out to yy_turn polls and SSE subscribers, and
// keeps a bounded ring buffer per turn.
type hub struct {
	mu          sync.Mutex
	seq         int
	turns       map[string]*turnLog
	order       []string
	sessionOf   map[string]string
	sessionTurn map[string]string
	owner       map[string]string
	subs        map[*subscriber]struct{}
}

func newHub() *hub {
	return &hub{
		turns:       map[string]*turnLog{},
		sessionOf:   map[string]string{},
		sessionTurn: map[string]string{},
		owner:       map[string]string{},
		subs:        map[*subscriber]struct{}{},
	}
}

// setOwner records which device started a turn, so only that device may
// cancel it (the same ownership rule yy_approve and yy_answer follow).
func (h *hub) setOwner(turn, device string) {
	if turn == "" || device == "" {
		return
	}
	h.mu.Lock()
	h.owner[turn] = device
	h.mu.Unlock()
}

// ownerOf returns the device that started turn; "" means the turn was not
// started by a device (a desktop local turn).
func (h *hub) ownerOf(turn string) (string, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if _, ok := h.turns[turn]; !ok {
		if _, owned := h.owner[turn]; !owned {
			return "", false
		}
	}
	return h.owner[turn], true
}

// isDone reports whether the turn already ended.
func (h *hub) isDone(turn string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	log, ok := h.turns[turn]
	return ok && log.done
}

// bind ties a turn to the chat it runs in, so a second device can follow
// that chat's latest turn without knowing its turn id.
func (h *hub) bind(turn, session string) {
	if turn == "" || session == "" {
		return
	}
	h.mu.Lock()
	h.sessionOf[turn] = session
	h.sessionTurn[session] = turn
	h.mu.Unlock()
}

// latestTurn is the most recent turn bound to session.
func (h *hub) latestTurn(session string) (string, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	turn, ok := h.sessionTurn[session]
	if !ok {
		return "", false
	}
	if _, exists := h.turns[turn]; !exists {
		return "", false
	}
	return turn, true
}

func (h *hub) publish(turn string, ev Event) Event {
	h.mu.Lock()
	ev.Turn = turn
	log, ok := h.turns[turn]
	// Events published after turn_done (a cancelled turn's late output, or
	// a second turn_done) are dropped so a finished stream stays finished.
	if ok && log.done {
		h.mu.Unlock()
		return ev
	}
	h.seq++
	ev.Seq = h.seq
	if !ok {
		log = &turnLog{}
		h.turns[turn] = log
		h.order = append(h.order, turn)
		for len(h.order) > maxTurns {
			old := h.order[0]
			h.order = h.order[1:]
			delete(h.turns, old)
			delete(h.owner, old)
		}
	}
	log.events = append(log.events, ev)
	if len(log.events) > maxTurnEvents {
		drop := len(log.events) - maxTurnEvents
		log.events = append([]Event(nil), log.events[drop:]...)
		log.dropped += drop
	}
	if ev.Type == EventTurnDone {
		log.done = true
	}
	for sub := range h.subs {
		if sub.session != "" {
			if h.sessionOf[turn] != sub.session {
				continue
			}
		} else if sub.turn != "" && sub.turn != turn {
			continue
		}
		select {
		case sub.ch <- ev:
		default:
		}
	}
	h.mu.Unlock()
	return ev
}

// ensure registers a turn before its first event, so yy_turn and /events
// know it while the turn is still waiting in the host's queue.
func (h *hub) ensure(turn string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if _, ok := h.turns[turn]; ok {
		return
	}
	h.turns[turn] = &turnLog{}
	h.order = append(h.order, turn)
	for len(h.order) > maxTurns {
		old := h.order[0]
		h.order = h.order[1:]
		delete(h.turns, old)
	}
}

// page returns the events after since. reset is set when the buffer no
// longer holds every event after the cursor, so the client should reload the
// chat and start over from next.
func (h *hub) page(turn string, since int) (TurnPage, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	log, ok := h.turns[turn]
	if !ok {
		return TurnPage{}, false
	}
	page := TurnPage{Done: log.done, Next: since}
	if len(log.events) > 0 {
		first := log.events[0].Seq
		// Reset only when events the caller may have seen are gone: a cursor
		// before the retained window, or a trimmed turn read from the start.
		// Sequence numbers are global, so a fresh turn's first event is
		// usually past 1 without anything having been dropped.
		if (since > 0 && since+1 < first) || (since == 0 && log.dropped > 0) {
			page.Reset = true
		}
		for _, ev := range log.events {
			if ev.Seq > since {
				page.Events = append(page.Events, ev)
				page.Next = ev.Seq
			}
		}
	}
	return page, true
}

// subscribe registers a listener for one turn, one chat (session), or all
// turns; cancel must be called when done.
func (h *hub) subscribe(turn, session string) (*subscriber, func()) {
	sub := &subscriber{ch: make(chan Event, maxSubBuffer), turn: turn, session: session}
	h.mu.Lock()
	h.subs[sub] = struct{}{}
	h.mu.Unlock()
	cancel := func() {
		h.mu.Lock()
		delete(h.subs, sub)
		h.mu.Unlock()
	}
	return sub, cancel
}
