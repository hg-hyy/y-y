// Package relay is yy's blind relay ("yy-relay/1"): a small server that
// pairs a phone with a desktop by the hash of the desktop's Ed25519 public
// key and then forwards binary frames verbatim between the two ends. It
// never sees plaintext: yy's TLS session, certificate pinning and device
// tokens run end to end inside the tunnel. It keeps no database — hosts,
// tickets and streams live in memory only.
//
// Endpoints:
//
//	GET /healthz              {"ok":true,"protocol":"yy-relay/1"}
//	WS  /v1/host?id=<keyHash> the desktop control connection (register,
//	                          prove, heartbeat, incoming tickets)
//	WS  /v1/dial?id=<keyHash> the phone data connection (dial, then bytes)
//	WS  /v1/attach?id=<keyHash> the desktop data connection (attach with
//	                          the one-time ticket, then bytes)
package relay

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"net/http"
	"sync"
	"time"

	"github.com/coder/websocket"

	"yy/internal/relayproto"
)

const (
	defaultHeartbeat  = 25 * time.Second
	defaultTicketTTL  = 20 * time.Second
	defaultMaxPerHost = 64
	defaultMaxStreams = 1024
	// readLimit bounds one forwarded message: a TLS record is at most about
	// 16 KiB, so a megabyte is a generous ceiling that still stops a peer
	// from making the relay buffer without bound.
	readLimit = relayproto.MaxFrame
	// handshakeTimeout bounds the control frames before a connection is
	// paired or registered.
	handshakeTimeout = 10 * time.Second
	// controlWriteTimeout bounds one control-frame write.
	controlWriteTimeout = 5 * time.Second
)

// Options configures a relay Server.
type Options struct {
	// Token, when set, must be sent as auth by every host and dialer
	// (RELAY_TOKEN for a private relay).
	Token string
	// Heartbeat is how often the relay pings a host control connection;
	// two missed intervals close it with heartbeat-timeout. Default 25s.
	Heartbeat time.Duration
	// TicketTTL is how long a dialer waits for the host to attach before
	// the stream fails with timeout. Default 20s.
	TicketTTL time.Duration
	// MaxStreamsPerHost and MaxStreams bound pending plus active streams;
	// past either the dial is refused with busy.
	MaxStreamsPerHost int
	MaxStreams        int
	// Now overrides the clock in tests.
	Now func() time.Time
	// Audit, when set, receives one line per relay event (no secrets).
	Audit func(kind, detail string)
}

// Server is the relay's HTTP handler and its in-memory state.
type Server struct {
	opts Options

	mu     sync.Mutex
	hosts  map[string]*hostConn
	stream map[string]*stream
	byHost map[string]int
	total  int
}

// New builds a relay server with defaults filled in.
func New(opts Options) *Server {
	if opts.Heartbeat <= 0 {
		opts.Heartbeat = defaultHeartbeat
	}
	if opts.TicketTTL <= 0 {
		opts.TicketTTL = defaultTicketTTL
	}
	if opts.MaxStreamsPerHost <= 0 {
		opts.MaxStreamsPerHost = defaultMaxPerHost
	}
	if opts.MaxStreams <= 0 {
		opts.MaxStreams = defaultMaxStreams
	}
	if opts.Now == nil {
		opts.Now = time.Now
	}
	return &Server{
		opts:   opts,
		hosts:  map[string]*hostConn{},
		stream: map[string]*stream{},
		byHost: map[string]int{},
	}
}

// Handler returns the relay's HTTP routes. The server is stateless outside
// its own memory, so one Handler can be mounted anywhere.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", s.handleHealthz)
	mux.HandleFunc("/v1/host", s.handleHost)
	mux.HandleFunc("/v1/dial", s.handleDial)
	mux.HandleFunc("/v1/attach", s.handleAttach)
	return mux
}

// ServeHTTP lets a *Server be used directly as an http.Handler.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.Handler().ServeHTTP(w, r)
}

func (s *Server) handleHealthz(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "protocol": relayproto.Protocol})
}

// checkToken accepts every connection when no relay token is configured.
func (s *Server) checkToken(auth string) bool {
	if s.opts.Token == "" {
		return true
	}
	return subtle.ConstantTimeCompare([]byte(auth), []byte(s.opts.Token)) == 1
}

func (s *Server) audit(kind, detail string) {
	if s.opts.Audit != nil {
		s.opts.Audit(kind, detail)
	}
}

// shortKey is the first eight characters of a key hash, for audit lines.
func shortKey(id string) string {
	if len(id) > 8 {
		return id[:8]
	}
	return id
}

// accept upgrades a request to a WebSocket with the relay's read limit.
func accept(w http.ResponseWriter, r *http.Request) (*websocket.Conn, error) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return nil, errors.New("relay: method not allowed")
	}
	c, err := websocket.Accept(w, r, nil)
	if err != nil {
		return nil, err
	}
	c.SetReadLimit(readLimit)
	return c, nil
}

// readText reads one text control frame, waiting at most timeout.
func readText(ctx context.Context, c *websocket.Conn, timeout time.Duration) (relayproto.Message, error) {
	rctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	typ, data, err := c.Read(rctx)
	if err != nil {
		return relayproto.Message{}, err
	}
	if typ != websocket.MessageText {
		return relayproto.Message{}, errors.New("relay: expected a text control frame")
	}
	return relayproto.Decode(data)
}

// writeText writes one text control frame, waiting at most timeout.
func writeText(ctx context.Context, c *websocket.Conn, m relayproto.Message, timeout time.Duration) error {
	data, err := relayproto.Encode(m)
	if err != nil {
		return err
	}
	wctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	return c.Write(wctx, websocket.MessageText, data)
}

// reject tells the peer why with an error frame and then closes the
// connection with the matching application close code.
func (s *Server) reject(c *websocket.Conn, code, msg string) {
	_ = writeText(context.Background(), c, relayproto.Message{
		Type: relayproto.TypeError, Code: code, Message: msg,
	}, controlWriteTimeout)
	_ = c.Close(websocket.StatusCode(relayproto.CodeFor(code)), msg)
}
