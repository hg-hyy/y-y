// Package relayclient is the desktop end of yy's blind relay: it keeps a
// control connection to the relay (proving it holds the Ed25519 identity
// behind its key hash, answering heartbeats), and for every incoming
// ticket it opens an attach connection and forwards the tunnel's bytes to
// the local yy remote listener. The relay never sees plaintext: the bytes
// it forwards are yy's own TLS session, pinned by the phone.
package relayclient

import (
	"context"
	"crypto/ed25519"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"

	"yy/internal/relayproto"
	"yy/internal/relaytunnel"
	"yy/internal/yyhome"
)

// Connection states reported through Options.OnState and State.
const (
	StateConnecting = "connecting"
	StateOnline     = "online"
	StateOffline    = "offline"
	StateReplaced   = "replaced"
	StateStopped    = "stopped"
)

const (
	handshakeTimeout    = 10 * time.Second
	controlWriteTimeout = 5 * time.Second
	defaultHeartbeat    = 25 * time.Second
	defaultBackoffMin   = 1 * time.Second
	defaultBackoffMax   = 30 * time.Second
	attachTimeout       = 10 * time.Second
	localDialTimeout    = 5 * time.Second
)

// errReplaced means another connection registered the same relay identity;
// reconnecting would only replace it in turn, so Run stops.
var errReplaced = errors.New("replaced by another connection using this relay identity")

// Options configures a Host.
type Options struct {
	// RelayURL is the relay's base URL, as https://relay.example.com or
	// http://127.0.0.1:8787 (ws and wss are accepted too).
	RelayURL string
	// Token is the relay's shared RELAY_TOKEN, when it has one.
	Token string
	// IdentityPath is the relay identity file; empty means
	// ~/.yy/relay.json.
	IdentityPath string
	// LocalAddr is the local yy remote tunnel listener (127.0.0.1:port)
	// that tunneled connections are forwarded to.
	LocalAddr string
	// Version is reported in audit lines.
	Version string
	// BackoffMin and BackoffMax bound the reconnect wait; defaults 1s and
	// 30s.
	BackoffMin, BackoffMax time.Duration
	// OnState is called whenever the connection state changes (never while
	// the Host's lock is held).
	OnState func(state, detail string)
	// Audit, when set, receives one line per host event (no secrets).
	Audit func(kind, detail string)
	// Now overrides the clock (tests).
	Now func() time.Time
}

// Host keeps one desktop registered on the relay and forwards its streams.
type Host struct {
	opts     Options
	id       Identity
	relayURL string
	now      func() time.Time

	mu     sync.Mutex
	state  string
	detail string
	active atomic.Int64
}

// NewHost validates the options, loads or creates the identity and returns
// a host that has not connected yet.
func NewHost(opts Options) (*Host, error) {
	relayURL, err := relayproto.NormalizeURL(opts.RelayURL)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(opts.LocalAddr) == "" {
		return nil, errors.New("relay: no local remote address to forward to")
	}
	if strings.TrimSpace(opts.IdentityPath) == "" {
		p, err := yyhome.Path("relay.json")
		if err != nil {
			return nil, err
		}
		opts.IdentityPath = p
	}
	id, err := LoadIdentity(opts.IdentityPath)
	if err != nil {
		return nil, err
	}
	if opts.BackoffMin <= 0 {
		opts.BackoffMin = defaultBackoffMin
	}
	if opts.BackoffMax < opts.BackoffMin {
		opts.BackoffMax = defaultBackoffMax
		if opts.BackoffMax < opts.BackoffMin {
			opts.BackoffMax = opts.BackoffMin
		}
	}
	if opts.Now == nil {
		opts.Now = time.Now
	}
	return &Host{
		opts:     opts,
		id:       id,
		relayURL: relayURL,
		now:      opts.Now,
		state:    StateConnecting,
	}, nil
}

// KeyHash is the host key phones dial: base64url(SHA256(public key)).
func (h *Host) KeyHash() string { return h.id.KeyHash }

// RelayURL is the normalized relay base URL.
func (h *Host) RelayURL() string { return h.relayURL }

// LocalAddr is the local remote address streams are forwarded to.
func (h *Host) LocalAddr() string { return h.opts.LocalAddr }

// State returns the connection state and its detail.
func (h *Host) State() (string, string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.state, h.detail
}

// ActiveStreams is how many tunneled streams are being forwarded right now.
func (h *Host) ActiveStreams() int { return int(h.active.Load()) }

func (h *Host) setState(state, detail string) {
	h.mu.Lock()
	changed := h.state != state || h.detail != detail
	h.state, h.detail = state, detail
	h.mu.Unlock()
	if changed && h.opts.OnState != nil {
		h.opts.OnState(state, detail)
	}
}

func (h *Host) audit(kind, detail string) {
	if h.opts.Audit != nil {
		h.opts.Audit(kind, detail)
	}
}

func shortKey(id string) string {
	if len(id) > 8 {
		return id[:8]
	}
	return id
}

// Run keeps the host registered until ctx ends. It reconnects with
// exponential backoff after network failures, and returns when the relay
// says another connection took over this identity.
func (h *Host) Run(ctx context.Context) {
	backoff := h.opts.BackoffMin
	for {
		if ctx.Err() != nil {
			h.setState(StateStopped, "")
			return
		}
		h.setState(StateConnecting, h.relayURL)
		online, err := h.serveOnce(ctx)
		if ctx.Err() != nil {
			h.setState(StateStopped, "")
			return
		}
		if errors.Is(err, errReplaced) {
			h.audit("relay.host.replaced", "key "+shortKey(h.id.KeyHash))
			h.setState(StateReplaced, err.Error())
			return
		}
		if err != nil {
			h.audit("relay.host.offline", "key "+shortKey(h.id.KeyHash)+": "+err.Error())
			h.setState(StateOffline, err.Error())
		}
		if online {
			backoff = h.opts.BackoffMin
		}
		t := time.NewTimer(backoff)
		select {
		case <-ctx.Done():
			t.Stop()
			h.setState(StateStopped, "")
			return
		case <-t.C:
		}
		backoff *= 2
		if backoff > h.opts.BackoffMax {
			backoff = h.opts.BackoffMax
		}
	}
}

// controlConn serializes writes on one WebSocket: coder/websocket allows
// only one writer at a time, and pongs, pings and handshake frames can all
// come from different goroutines.
type controlConn struct {
	c   *websocket.Conn
	wmu sync.Mutex
}

func (cc *controlConn) write(ctx context.Context, m relayproto.Message) error {
	data, err := relayproto.Encode(m)
	if err != nil {
		return err
	}
	wctx, cancel := context.WithTimeout(ctx, controlWriteTimeout)
	defer cancel()
	cc.wmu.Lock()
	defer cc.wmu.Unlock()
	return cc.c.Write(wctx, websocket.MessageText, data)
}

// readControl waits up to timeout for one text control frame.
func readControl(ctx context.Context, c *websocket.Conn, timeout time.Duration) (relayproto.Message, error) {
	rctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	for {
		typ, data, err := c.Read(rctx)
		if err != nil {
			return relayproto.Message{}, err
		}
		if typ != websocket.MessageText {
			continue
		}
		return relayproto.Decode(data)
	}
}

// serveOnce registers once, then runs the heartbeat and read loop until the
// connection ends. online reports whether registration succeeded.
func (h *Host) serveOnce(ctx context.Context) (online bool, err error) {
	u, err := relayproto.WSURL(h.relayURL, "/v1/host", url.Values{"id": {h.id.KeyHash}})
	if err != nil {
		return false, err
	}
	dctx, cancel := context.WithTimeout(ctx, attachTimeout)
	c, _, err := websocket.Dial(dctx, u, nil)
	cancel()
	if err != nil {
		return false, fmt.Errorf("relay unreachable: %w", err)
	}
	defer c.CloseNow()
	c.SetReadLimit(relayproto.MaxFrame)
	cc := &controlConn{c: c}

	// register -> challenge -> prove -> registered.
	pub := h.id.Key.Public().(ed25519.PublicKey)
	if err := cc.write(ctx, relayproto.Message{
		Type: relayproto.TypeRegister, V: relayproto.Version,
		PublicKey: relayproto.EncodeKey(pub), Auth: h.opts.Token,
	}); err != nil {
		return false, fmt.Errorf("relay: register: %w", err)
	}
	m, err := readControl(ctx, c, handshakeTimeout)
	if err != nil {
		return false, fmt.Errorf("relay: waiting for challenge: %w", err)
	}
	if m.Type == relayproto.TypeError {
		return false, &relaytunnel.RelayError{Code: m.Code, Message: m.Message}
	}
	if m.Type != relayproto.TypeChallenge || m.Nonce == "" {
		return false, errors.New("relay: expected a challenge")
	}
	if err := cc.write(ctx, relayproto.Message{
		Type: relayproto.TypeProve, Proof: relayproto.SignProof(h.id.Key, m.Nonce),
	}); err != nil {
		return false, fmt.Errorf("relay: prove: %w", err)
	}
	m, err = readControl(ctx, c, handshakeTimeout)
	if err != nil {
		return false, fmt.Errorf("relay: waiting for registered: %w", err)
	}
	if m.Type == relayproto.TypeError {
		return false, &relaytunnel.RelayError{Code: m.Code, Message: m.Message}
	}
	if m.Type != relayproto.TypeRegistered {
		return false, errors.New("relay: expected registered")
	}
	hb := time.Duration(m.HeartbeatMS) * time.Millisecond
	if hb <= 0 {
		hb = defaultHeartbeat
	}
	online = true
	h.audit("relay.host.online", "key "+shortKey(h.id.KeyHash)+" via "+h.relayURL)
	h.setState(StateOnline, h.relayURL)

	runCtx, cancelRun := context.WithCancel(ctx)
	defer cancelRun()
	var replaced atomic.Bool
	errCh := make(chan error, 1)
	go func() {
		for {
			typ, data, err := c.Read(runCtx)
			if err != nil {
				errCh <- err
				return
			}
			if typ != websocket.MessageText {
				continue
			}
			m, err := relayproto.Decode(data)
			if err != nil {
				continue
			}
			switch m.Type {
			case relayproto.TypePing:
				if err := cc.write(runCtx, relayproto.Message{Type: relayproto.TypePong, T: m.T}); err != nil {
					errCh <- err
					return
				}
			case relayproto.TypePong:
				// The relay answered our ping: the link is alive.
			case relayproto.TypeIncoming:
				if m.StreamID == "" || m.Ticket == "" {
					continue
				}
				go h.attach(runCtx, m.StreamID, m.Ticket)
			case relayproto.TypeError:
				if m.Code == relayproto.CodeReplaced {
					replaced.Store(true)
				}
			}
		}
	}()

	tick := time.NewTicker(hb)
	defer tick.Stop()
	var loopErr error
	for loopErr == nil {
		select {
		case <-runCtx.Done():
			loopErr = runCtx.Err()
		case loopErr = <-errCh:
		case <-tick.C:
			if err := cc.write(runCtx, relayproto.Message{
				Type: relayproto.TypePing, T: h.now().UnixMilli(),
			}); err != nil {
				loopErr = err
			}
		}
	}
	cancelRun()
	_ = c.CloseNow()
	if replaced.Load() || websocket.CloseStatus(loopErr) == websocket.StatusCode(relayproto.CloseReplaced) {
		return online, errReplaced
	}
	if ctx.Err() != nil {
		return online, ctx.Err()
	}
	return online, fmt.Errorf("relay connection lost: %w", loopErr)
}

// attach claims one stream with its ticket and forwards it to the local
// remote listener until either side closes.
func (h *Host) attach(ctx context.Context, streamID, ticket string) {
	actx, cancel := context.WithTimeout(ctx, attachTimeout)
	tun, err := relaytunnel.Attach(actx, h.relayURL, h.id.KeyHash, streamID, ticket)
	cancel()
	if err != nil {
		h.audit("relay.stream.failed", "key "+shortKey(h.id.KeyHash)+": "+err.Error())
		return
	}
	local, err := net.DialTimeout("tcp", h.opts.LocalAddr, localDialTimeout)
	if err != nil {
		_ = tun.Close()
		h.audit("relay.stream.failed", "local remote not reachable: "+err.Error())
		return
	}
	h.active.Add(1)
	defer h.active.Add(-1)
	h.audit("relay.stream.open", "key "+shortKey(h.id.KeyHash))
	proxy(tun, local)
	h.audit("relay.stream.closed", "key "+shortKey(h.id.KeyHash))
}

// proxy copies bytes both ways between the tunnel and the local remote
// listener, closing both when either direction finishes.
func proxy(tun, local net.Conn) {
	done := make(chan struct{}, 2)
	go func() {
		_, _ = io.Copy(tun, local)
		// Local side closed: tell the phone the stream is over.
		_ = tun.Close()
		done <- struct{}{}
	}()
	go func() {
		_, _ = io.Copy(local, tun)
		if tc, ok := local.(*net.TCPConn); ok {
			_ = tc.CloseWrite()
		}
		done <- struct{}{}
	}()
	<-done
	_ = tun.Close()
	_ = local.Close()
	<-done
}
