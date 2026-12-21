package relay

import (
	"context"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"

	"yy/internal/relayproto"
)

// hostConn is one registered desktop control connection. The relay sends
// it pings and incoming tickets and nothing else; a newer registration for
// the same key replaces it.
type hostConn struct {
	key  string
	conn *websocket.Conn
	wmu  sync.Mutex // coder/websocket allows one writer at a time
	// lastRecv is the unix nano of the last frame read from the host; the
	// heartbeat counts a missing pong against it.
	lastRecv atomic.Int64
}

func (h *hostConn) touch() { h.lastRecv.Store(time.Now().UnixNano()) }

// write sends one text control frame to the host.
func (h *hostConn) write(ctx context.Context, m relayproto.Message) error {
	data, err := relayproto.Encode(m)
	if err != nil {
		return err
	}
	wctx, cancel := context.WithTimeout(ctx, controlWriteTimeout)
	defer cancel()
	h.wmu.Lock()
	defer h.wmu.Unlock()
	return h.conn.Write(wctx, websocket.MessageText, data)
}

// handleHost runs one host control connection: register, challenge, prove,
// register in the map (replacing any older connection for the same key),
// then heartbeat and read control frames until the connection ends.
func (s *Server) handleHost(w http.ResponseWriter, r *http.Request) {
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

	// 1. register: the key must hash to the id the host is claiming.
	m, err := readText(ctx, c, handshakeTimeout)
	if err != nil || m.Type != relayproto.TypeRegister {
		s.reject(c, relayproto.CodeBadRequest, "expected register")
		return
	}
	if m.V != relayproto.Version {
		s.reject(c, relayproto.CodeBadRequest, "unsupported version")
		return
	}
	pub, ok := relayproto.DecodeKey(m.PublicKey)
	if !ok {
		s.reject(c, relayproto.CodeBadRequest, "bad public key")
		return
	}
	if relayproto.KeyHash(pub) != id {
		s.reject(c, relayproto.CodeUnauthorized, "public key does not match id")
		return
	}
	if !s.checkToken(m.Auth) {
		s.reject(c, relayproto.CodeUnauthorized, "relay token required")
		return
	}

	// 2. challenge, 3. prove: the host must sign the relay's nonce with the
	// private key behind the public key it registered.
	nonce := relayproto.NewNonce()
	if err := writeText(ctx, c, relayproto.Message{Type: relayproto.TypeChallenge, Nonce: nonce}, controlWriteTimeout); err != nil {
		return
	}
	m, err = readText(ctx, c, handshakeTimeout)
	if err != nil || m.Type != relayproto.TypeProve {
		s.reject(c, relayproto.CodeAuthFailed, "expected prove")
		return
	}
	if !relayproto.VerifyProof(pub, nonce, m.Proof) {
		s.reject(c, relayproto.CodeAuthFailed, "bad proof")
		return
	}

	// 4. register the host; an older connection for the same key is closed
	// with replaced after the map has switched to the new one.
	hc := &hostConn{key: id, conn: c}
	hc.touch()
	s.mu.Lock()
	old := s.hosts[id]
	s.hosts[id] = hc
	s.mu.Unlock()
	if old != nil {
		s.audit("relay.host.replaced", "key "+shortKey(id))
		// Tell the old host why, then close it in the background: Close waits
		// for the peer's close frame, which must not hold up this new
		// connection's registered frame.
		_ = old.write(context.Background(), relayproto.Message{
			Type: relayproto.TypeError, Code: relayproto.CodeReplaced, Message: "replaced by a newer connection",
		})
		go func() { _ = old.conn.Close(websocket.StatusCode(relayproto.CloseReplaced), "replaced") }()
	}
	s.audit("relay.host.online", "key "+shortKey(id))

	// 5. registered: tell the host how often the relay pings.
	if err := hc.write(ctx, relayproto.Message{
		Type:        relayproto.TypeRegistered,
		V:           relayproto.Version,
		HeartbeatMS: int(s.opts.Heartbeat / time.Millisecond),
	}); err != nil {
		s.dropHost(hc)
		return
	}

	// 6. heartbeat + read loop until either ends.
	stop := make(chan struct{})
	go s.heartbeat(hc, stop)
	_ = s.hostRead(ctx, hc)
	close(stop)
	s.dropHost(hc)
}

// heartbeat pings the host every Heartbeat and closes the connection when
// two intervals pass without any frame from it (normally a pong).
func (s *Server) heartbeat(hc *hostConn, stop <-chan struct{}) {
	interval := s.opts.Heartbeat
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-stop:
			return
		case <-t.C:
			last := time.Unix(0, hc.lastRecv.Load())
			if s.opts.Now().Sub(last) >= 2*interval {
				_ = hc.write(context.Background(), relayproto.Message{
					Type: relayproto.TypeError, Code: relayproto.CodeHeartbeat, Message: "heartbeat timeout",
				})
				_ = hc.conn.Close(websocket.StatusCode(relayproto.CloseTimeout), "heartbeat timeout")
				return
			}
			if err := hc.write(context.Background(), relayproto.Message{
				Type: relayproto.TypePing, T: s.opts.Now().UnixMilli(),
			}); err != nil {
				_ = hc.conn.CloseNow()
				return
			}
		}
	}
}

// hostRead reads the host's control frames: pong answers are noted, a host
// ping is answered with pong, and anything else is ignored.
func (s *Server) hostRead(ctx context.Context, hc *hostConn) error {
	for {
		typ, data, err := hc.conn.Read(ctx)
		if err != nil {
			return err
		}
		hc.touch()
		if typ != websocket.MessageText {
			continue
		}
		m, err := relayproto.Decode(data)
		if err != nil {
			continue
		}
		if m.Type == relayproto.TypePing {
			_ = hc.write(ctx, relayproto.Message{Type: relayproto.TypePong, T: m.T})
		}
	}
}

// dropHost removes the host when it is still the registered one, then ends
// every stream it owns: waiting dialers are told the host did not answer,
// attached streams are closed.
func (s *Server) dropHost(hc *hostConn) {
	s.mu.Lock()
	removed := false
	if s.hosts[hc.key] == hc {
		delete(s.hosts, hc.key)
		removed = true
	}
	var all []*stream
	for _, st := range s.stream {
		if st.host == hc {
			all = append(all, st)
		}
	}
	s.mu.Unlock()
	_ = hc.conn.CloseNow()
	if removed {
		s.audit("relay.host.offline", "key "+shortKey(hc.key))
	}
	for _, st := range all {
		if st.takePending() {
			s.failDialer(st, relayproto.CodeTimeout, "host did not answer")
		}
		s.finishStream(st)
	}
}
