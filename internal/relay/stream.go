package relay

import (
	"context"
	"crypto/subtle"
	"sync"
	"time"

	"github.com/coder/websocket"

	"yy/internal/relayproto"
)

// stream is one dial attempt: created when a phone dials, pending until the
// host attaches with the ticket, then a pair of WebSocket connections
// forwarding binary frames until either side closes.
type stream struct {
	id     string
	key    string
	host   *hostConn
	dialer *websocket.Conn
	// created and ticket are guarded by mu; claim clears the ticket so a
	// replayed attach is refused.
	created time.Time
	ticket  string

	mu       sync.Mutex
	hostData *websocket.Conn
	ready    bool
	closed   bool
	timer    *time.Timer

	done chan struct{}
	once sync.Once
}

// setTimer stores the attach deadline timer; finishStream stops it.
func (st *stream) setTimer(t *time.Timer) {
	st.mu.Lock()
	st.timer = t
	st.mu.Unlock()
}

// claim checks the ticket for an attach: it must be the one handed out, not
// expired and not used before, and the stream must still be waiting. A
// successful claim consumes the ticket (one-time use).
func (st *stream) claim(key, ticket string, now time.Time, ttl time.Duration) bool {
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.closed || st.ready || st.ticket == "" || key != st.key {
		return false
	}
	if subtle.ConstantTimeCompare([]byte(st.ticket), []byte(ticket)) != 1 {
		return false
	}
	if now.Sub(st.created) > ttl {
		return false
	}
	st.ticket = ""
	return true
}

// markReady binds the host's data connection to the stream. It fails when
// the stream was already ended (timeout or host drop).
func (st *stream) markReady(hd *websocket.Conn) bool {
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.closed || st.ready {
		return false
	}
	st.hostData = hd
	st.ready = true
	return true
}

// hostConnFor returns the host data connection once the host attached.
func (st *stream) hostConnFor() (*websocket.Conn, bool) {
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.hostData, st.ready && !st.closed
}

// takePending ends a stream that is still waiting for the host: it returns
// true only for the one caller that moves it from pending to closed, so a
// timeout and a host drop cannot both tell the dialer.
func (st *stream) takePending() bool {
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.ready || st.closed {
		return false
	}
	st.closed = true
	return true
}

// failDialer tells the waiting dialer why the stream failed and closes it
// with the matching close code.
func (s *Server) failDialer(st *stream, code, msg string) {
	_ = writeText(context.Background(), st.dialer, relayproto.Message{
		Type: relayproto.TypeError, Code: code, Message: msg,
	}, controlWriteTimeout)
	_ = st.dialer.Close(websocket.StatusCode(relayproto.CodeFor(code)), msg)
}

// finishStream ends a stream exactly once: it stops the timer, removes the
// stream from the relay's tables and closes both connections.
func (s *Server) finishStream(st *stream) {
	st.once.Do(func() {
		close(st.done)
		st.mu.Lock()
		st.closed = true
		if st.timer != nil {
			st.timer.Stop()
		}
		hd := st.hostData
		st.mu.Unlock()

		s.mu.Lock()
		if s.stream[st.id] == st {
			delete(s.stream, st.id)
		}
		if s.byHost[st.key] > 0 {
			s.byHost[st.key]--
			if s.byHost[st.key] == 0 {
				delete(s.byHost, st.key)
			}
		}
		if s.total > 0 {
			s.total--
		}
		s.mu.Unlock()

		_ = st.dialer.CloseNow()
		if hd != nil {
			_ = hd.CloseNow()
		}
	})
}
