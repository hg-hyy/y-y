package relay

import (
	"context"
	"net/http"
	"time"

	"github.com/coder/websocket"

	"yy/internal/relayproto"
)

// streamWriteTimeout bounds one forwarded binary frame write; a peer that
// stops reading for this long ends the stream.
const streamWriteTimeout = 30 * time.Second

// handleDial runs one phone data connection: it asks the host for a ticket,
// waits for the host to attach, then forwards the phone's binary frames to
// the host data connection until either side closes.
func (s *Server) handleDial(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	if !relayproto.ValidKeyHash(id) {
		http.Error(w, "bad key hash", http.StatusBadRequest)
		return
	}
	c, err := accept(w, r)
	if err != nil {
		return
	}
	defer c.CloseNow()
	ctx := r.Context()

	m, err := readText(ctx, c, handshakeTimeout)
	if err != nil || m.Type != relayproto.TypeDial {
		s.reject(c, relayproto.CodeBadRequest, "expected dial")
		return
	}
	if m.V != relayproto.Version {
		s.reject(c, relayproto.CodeBadRequest, "unsupported version")
		return
	}
	if !s.checkToken(m.Auth) {
		s.reject(c, relayproto.CodeUnauthorized, "relay token required")
		return
	}
	if m.Target != id {
		s.reject(c, relayproto.CodeBadRequest, "target does not match id")
		return
	}

	now := s.opts.Now()
	s.mu.Lock()
	host := s.hosts[id]
	if host == nil {
		s.mu.Unlock()
		s.reject(c, relayproto.CodeHostOffline, "host is offline")
		return
	}
	if s.total >= s.opts.MaxStreams || s.byHost[id] >= s.opts.MaxStreamsPerHost {
		s.mu.Unlock()
		s.reject(c, relayproto.CodeBusy, "host is busy")
		return
	}
	st := &stream{
		id:      relayproto.NewStreamID(),
		key:     id,
		host:    host,
		dialer:  c,
		created: now,
		ticket:  relayproto.NewTicket(),
		done:    make(chan struct{}),
	}
	s.stream[st.id] = st
	s.byHost[id]++
	s.total++
	s.mu.Unlock()

	// If the host never attaches, the dialer is told the host did not
	// answer after the ticket TTL.
	st.setTimer(time.AfterFunc(s.opts.TicketTTL, func() {
		if st.takePending() {
			s.audit("relay.stream.timeout", "key "+shortKey(id))
			s.failDialer(st, relayproto.CodeTimeout, "host did not answer")
			s.finishStream(st)
		}
	}))

	// Tell the host to attach with the one-time ticket.
	if err := host.write(ctx, relayproto.Message{
		Type: relayproto.TypeIncoming, StreamID: st.id, Ticket: st.ticket,
	}); err != nil {
		if st.takePending() {
			s.failDialer(st, relayproto.CodeHostOffline, "host is offline")
		}
		s.finishStream(st)
		return
	}
	s.audit("relay.stream.dial", "key "+shortKey(id))

	// Forward the phone's frames until the stream ends.
	s.pumpDialer(ctx, st, c)
	s.finishStream(st)
}

// pumpDialer copies binary frames from the phone to the host data
// connection once the host has attached. Text frames are ignored; binary
// data before the host attached is a protocol violation and ends the stream.
func (s *Server) pumpDialer(ctx context.Context, st *stream, c *websocket.Conn) {
	for {
		typ, data, err := c.Read(ctx)
		if err != nil {
			return
		}
		if typ != websocket.MessageBinary {
			continue
		}
		hd, ok := st.hostConnFor()
		if !ok {
			return
		}
		wctx, cancel := context.WithTimeout(ctx, streamWriteTimeout)
		err = hd.Write(wctx, websocket.MessageBinary, data)
		cancel()
		if err != nil {
			return
		}
	}
}

// handleAttach runs one host data connection: it claims the one-time ticket
// handed to the host, pairs with the waiting dialer, tells both ends the
// stream is ready, then forwards the host's binary frames to the phone.
func (s *Server) handleAttach(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	if !relayproto.ValidKeyHash(id) {
		http.Error(w, "bad key hash", http.StatusBadRequest)
		return
	}
	c, err := accept(w, r)
	if err != nil {
		return
	}
	defer c.CloseNow()
	ctx := r.Context()

	m, err := readText(ctx, c, handshakeTimeout)
	if err != nil || m.Type != relayproto.TypeAttach {
		s.reject(c, relayproto.CodeBadRequest, "expected attach")
		return
	}
	if m.V != relayproto.Version {
		s.reject(c, relayproto.CodeBadRequest, "unsupported version")
		return
	}
	if m.StreamID == "" || m.Ticket == "" {
		s.reject(c, relayproto.CodeInvalidTicket, "missing ticket")
		return
	}
	s.mu.Lock()
	st := s.stream[m.StreamID]
	s.mu.Unlock()
	// The ticket is checked and consumed before anything is forwarded, so
	// a replayed attach finds it empty.
	if st == nil || !st.claim(id, m.Ticket, s.opts.Now(), s.opts.TicketTTL) {
		s.reject(c, relayproto.CodeInvalidTicket, "invalid or used ticket")
		return
	}
	if !st.markReady(c) {
		s.reject(c, relayproto.CodeInvalidTicket, "stream ended")
		return
	}
	ready := relayproto.Message{Type: relayproto.TypeReady, StreamID: st.id}
	if err := writeText(ctx, st.dialer, ready, controlWriteTimeout); err != nil {
		s.finishStream(st)
		return
	}
	if err := writeText(ctx, c, ready, controlWriteTimeout); err != nil {
		s.finishStream(st)
		return
	}
	s.audit("relay.stream.ready", "key "+shortKey(id))

	// Forward the host's frames until either side closes.
	s.pumpHost(ctx, st, c)
	s.finishStream(st)
}

// pumpHost copies binary frames from the host data connection to the phone.
func (s *Server) pumpHost(ctx context.Context, st *stream, c *websocket.Conn) {
	for {
		typ, data, err := c.Read(ctx)
		if err != nil {
			return
		}
		if typ != websocket.MessageBinary {
			continue
		}
		wctx, cancel := context.WithTimeout(ctx, streamWriteTimeout)
		err = st.dialer.Write(wctx, websocket.MessageBinary, data)
		cancel()
		if err != nil {
			return
		}
	}
}
