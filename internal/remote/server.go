package remote

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	neturl "net/url"
	"strings"
	"sync"
	"time"

	"yy/internal/relayproto"
	"yy/internal/yyhome"
)

// Options configures a remote Server.
type Options struct {
	// Listen is host:port; empty means 127.0.0.1:8765.
	Listen string
	// TLSCert and TLSKey are PEM files. A non-loopback listen address needs
	// them (or AutoCertDir to generate a self-signed pair).
	TLSCert, TLSKey string
	// AutoCertDir, when set, is where a self-signed cert/key are written
	// (tls.crt, tls.key) for a non-loopback listen without explicit files.
	AutoCertDir string
	// Workspace is the one folder remote chats and tools are limited to.
	Workspace string
	// ApprovalTimeout bounds a pending approval or question; 0 waits forever.
	ApprovalTimeout time.Duration
	// Host runs turns, lists chats, reads transcripts and captures the screen.
	Host Host
	// DevicesPath is devices.json; empty means ~/.yy/devices.json.
	DevicesPath string
	// Version is reported by /healthz.
	Version string
	// Audit, when set, receives one line per remote event (no secrets).
	Audit func(kind, detail string)
	// Now overrides the clock in tests.
	Now func() time.Time
	// OnChange, when set, is called after a device is paired, revoked or
	// has its scopes changed (the settings card refreshes itself).
	OnChange func()
	// ForceTLS makes the server use TLS even on a loopback listen: the
	// relay path needs the inner session encrypted so the relay stays blind.
	ForceTLS bool
	// RelayURL and RelayHostKey advertise yy's blind relay in the pairing
	// answer and pairing URL so a phone off the local network can reach
	// this desktop. RelayURL also makes Start open a loopback-only tunnel
	// listener (see TunnelAddr) whose requests never count as loopback.
	RelayURL     string
	RelayHostKey string
}

// Server is the remote-control surface of one yy window process.
type Server struct {
	opts      Options
	hub       *hub
	wait      *waiter
	devices   *deviceStore
	pair      *pairState
	nonces    map[string]time.Time
	tools     map[string]*toolEntry
	dedupe    map[string]string
	mu        sync.Mutex
	httpSrv   *http.Server
	ln        net.Listener
	tunnelSrv *http.Server
	tunnelLn  net.Listener
	fp        string
	tlsOn     bool
	// adminToken guards the loopback-only management endpoints (/devices and
	// DELETE /devices/<id>). It is minted per process, kept in memory only
	// and never passed to child processes, so a sandboxed local process
	// cannot reach them through the loopback listener. The desktop UI calls
	// the Server methods directly and never needs it.
	adminToken string
	mcpOnce    sync.Once
	mcpHTTP    http.Handler
}

// New builds a server; nothing listens until Start.
func New(opts Options) (*Server, error) {
	if strings.TrimSpace(opts.Listen) == "" {
		opts.Listen = "127.0.0.1:8765"
	}
	if opts.Now == nil {
		opts.Now = time.Now
	}
	opts.RelayURL = strings.TrimSpace(opts.RelayURL)
	opts.RelayHostKey = strings.TrimSpace(opts.RelayHostKey)
	if opts.RelayURL != "" {
		u, err := relayproto.NormalizeURL(opts.RelayURL)
		if err != nil {
			return nil, err
		}
		opts.RelayURL = u
		if !relayproto.ValidKeyHash(opts.RelayHostKey) {
			return nil, errors.New("remote: relay access needs a valid relay host key")
		}
	}
	if opts.ForceTLS && opts.AutoCertDir == "" {
		p, err := yyhome.Path("remote")
		if err != nil {
			return nil, err
		}
		opts.AutoCertDir = p
	}
	if opts.DevicesPath == "" {
		p, err := defaultDevicesPath()
		if err != nil {
			return nil, err
		}
		opts.DevicesPath = p
	}
	s := &Server{
		opts:    opts,
		hub:     newHub(),
		wait:    newWaiter(),
		devices: newDeviceStore(opts.DevicesPath),
		pair:    newPairState(),
		nonces:  map[string]time.Time{},
		tools:   map[string]*toolEntry{},
		dedupe:  map[string]string{},

		adminToken: randomHex(32),
	}
	s.pair.now = opts.Now
	return s, nil
}

// Fingerprint is the SHA-256 of the certificate in use, as hex groups.
func (s *Server) Fingerprint() string { return s.fp }

// PairingInfo returns the active code, when it expires, and the pairing URL.
func (s *Server) PairingInfo() (code string, expires time.Time, url string) {
	code, expires = s.pair.info()
	host := s.opts.Listen
	scheme := "http"
	if s.tlsOn || s.opts.TLSCert != "" || (s.fp != "") {
		scheme = "https"
	}
	if !s.tlsOn {
		// Before Start we cannot know; a non-loopback address always uses TLS.
		if !IsLoopbackListen(s.opts.Listen) {
			scheme = "https"
		}
	}
	url = scheme + "://" + host + "/pair#code=" + code
	if s.fp != "" {
		url += "&fp=" + s.fp
	}
	if s.opts.RelayURL != "" {
		url += "&relay=" + neturl.QueryEscape(s.opts.RelayURL) + "&host=" + s.opts.RelayHostKey
	}
	return code, expires, url
}

// RegeneratePairingCode replaces the pairing code and clears a lockout.
func (s *Server) RegeneratePairingCode() (string, time.Time) { return s.pair.regenerate() }

// Devices returns the paired devices (for the desktop settings card).
func (s *Server) Devices() []Device { return s.devices.list() }

// AdminToken returns the per-process token that loopback HTTP callers must
// send in the X-YY-Admin header to list or revoke devices. It exists only in
// memory; the desktop UI does not need it because it calls the Server
// methods directly.
func (s *Server) AdminToken() string { return s.adminToken }

// Revoke removes a device: its token answers 401 from the next request on
// and its open streams are closed. The removal is written to disk before it
// takes effect in memory; a write error leaves the device paired and is
// returned to the caller.
func (s *Server) Revoke(id string) (bool, error) {
	ok, err := s.devices.revoke(id)
	if err != nil {
		return false, err
	}
	if ok {
		s.audit("remote.revoke", "device "+id)
		s.changed()
	}
	return ok, nil
}

// SetScopes replaces a device's scopes (desktop only). A failed write leaves
// the stored scopes unchanged and is returned to the caller.
func (s *Server) SetScopes(id string, scopes []string) (bool, error) {
	ok, err := s.devices.setScopes(id, scopes)
	if err != nil {
		return false, err
	}
	if ok {
		s.audit("remote.scope", "device "+id+" scopes "+strings.Join(NormalizeScopes(scopes), ","))
		s.changed()
	}
	return ok, nil
}

// Tampered reports whether devices.json failed its signature check.
func (s *Server) Tampered() bool { return s.devices.Tampered() }

// Workspace is the folder remote chats and tools are limited to.
func (s *Server) Workspace() string { return s.opts.Workspace }

// Listening reports the address the server bound (empty before Start).
func (s *Server) Listening() string {
	if s.ln == nil {
		return ""
	}
	return s.ln.Addr().String()
}

// Start validates the binding policy, opens the listener and serves in the
// background.
func (s *Server) Start() error {
	if err := ValidateListen(s.opts.Listen, s.opts.TLSCert, s.opts.TLSKey, s.opts.AutoCertDir); err != nil {
		return err
	}
	ln, err := net.Listen("tcp", s.opts.Listen)
	if err != nil {
		return err
	}
	var tlsCfg *tls.Config
	if s.opts.TLSCert != "" && s.opts.TLSKey != "" {
		cert, err := tls.LoadX509KeyPair(s.opts.TLSCert, s.opts.TLSKey)
		if err != nil {
			ln.Close()
			return fmt.Errorf("remote: load certificate: %w", err)
		}
		if len(cert.Certificate) > 0 {
			s.fp = certFingerprint(cert.Certificate[0])
		}
		tlsCfg = &tls.Config{MinVersion: tls.VersionTLS13, Certificates: []tls.Certificate{cert}}
	} else if s.opts.ForceTLS || !IsLoopbackListen(s.opts.Listen) {
		cert, fp, err := ensureSelfSigned(s.opts.AutoCertDir)
		if err != nil {
			ln.Close()
			return err
		}
		s.fp = fp
		tlsCfg = &tls.Config{MinVersion: tls.VersionTLS13, Certificates: []tls.Certificate{cert}}
	}
	mux := s.routes()
	srv := &http.Server{Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	tunnelLn, tunnelSrv, err := s.openTunnel(mux)
	if err != nil {
		ln.Close()
		return err
	}
	s.mu.Lock()
	s.httpSrv = srv
	s.ln = ln
	s.tunnelSrv = tunnelSrv
	s.tunnelLn = tunnelLn
	s.tlsOn = tlsCfg != nil
	s.mu.Unlock()
	serveListener(srv, ln, tlsCfg)
	if tunnelLn != nil {
		serveListener(tunnelSrv, tunnelLn, tlsCfg)
	}
	return nil
}

// Stop closes the listeners and every open connection.
func (s *Server) Stop() {
	s.mu.Lock()
	srv := s.httpSrv
	tsrv := s.tunnelSrv
	tl := s.tunnelLn
	s.httpSrv, s.ln, s.tunnelSrv, s.tunnelLn = nil, nil, nil, nil
	s.mu.Unlock()
	stopTunnel(tsrv, tl)
	if srv != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = srv.Shutdown(ctx)
		_ = srv.Close()
	}
}

func (s *Server) audit(kind, detail string) {
	if s.opts.Audit != nil {
		s.opts.Audit(kind, detail)
	}
}

func (s *Server) changed() {
	if s.opts.OnChange != nil {
		s.opts.OnChange()
	}
}

func (s *Server) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", s.handleHealthz)
	mux.HandleFunc("/pair", s.handlePair)
	mux.Handle("/mcp", s.requireDevice(http.HandlerFunc(s.handleMCP)))
	mux.Handle("/events", s.requireDevice(http.HandlerFunc(s.handleEvents)))
	mux.HandleFunc("/devices", s.handleDevices)
	mux.HandleFunc("/devices/", s.handleDevice)
	mux.HandleFunc("/", s.handleStatic)
	return securityHeaders(mux)
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		next.ServeHTTP(w, r)
	})
}

type deviceCtxKey struct{}

func deviceFrom(r *http.Request) (Device, bool) {
	d, ok := r.Context().Value(deviceCtxKey{}).(Device)
	return d, ok
}

// requireDevice authenticates a request: Bearer token, X-YY-Device, a
// timestamp within 60 s and a nonce not seen before.
func (s *Server) requireDevice(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization")
		token := ""
		if strings.HasPrefix(auth, "Bearer ") {
			token = strings.TrimSpace(strings.TrimPrefix(auth, "Bearer "))
		}
		if token == "" {
			writeErr(w, http.StatusUnauthorized, ErrUnauthorized)
			return
		}
		dev, ok := s.devices.byToken(token)
		if !ok {
			writeErr(w, http.StatusUnauthorized, ErrUnauthorized)
			return
		}
		if id := strings.TrimSpace(r.Header.Get("X-YY-Device")); id == "" || id != dev.ID {
			writeErr(w, http.StatusUnauthorized, ErrUnauthorized)
			return
		}
		ts := strings.TrimSpace(r.Header.Get("X-YY-Time"))
		nonce := strings.TrimSpace(r.Header.Get("X-YY-Nonce"))
		if ts == "" || nonce == "" {
			writeErr(w, http.StatusUnauthorized, ErrReplay)
			return
		}
		var unix int64
		if _, err := fmt.Sscanf(ts, "%d", &unix); err != nil {
			writeErr(w, http.StatusUnauthorized, ErrReplay)
			return
		}
		now := s.opts.Now()
		delta := now.Sub(time.Unix(unix, 0))
		if delta < -60*time.Second || delta > 60*time.Second {
			writeErr(w, http.StatusUnauthorized, ErrReplay)
			return
		}
		if !s.useNonce(nonce, now) {
			writeErr(w, http.StatusUnauthorized, ErrReplay)
			return
		}
		s.devices.touch(dev.ID, now)
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), deviceCtxKey{}, dev)))
	})
}

func (s *Server) useNonce(nonce string, now time.Time) bool {
	if len(nonce) > 128 {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for k, exp := range s.nonces {
		if now.After(exp) {
			delete(s.nonces, k)
		}
	}
	if _, seen := s.nonces[nonce]; seen {
		return false
	}
	if len(s.nonces) >= 20000 {
		return false
	}
	s.nonces[nonce] = now.Add(2 * time.Minute)
	return true
}

func (s *Server) handleMCP(w http.ResponseWriter, r *http.Request) {
	dev, ok := deviceFrom(r)
	if !ok {
		writeErr(w, http.StatusUnauthorized, ErrUnauthorized)
		return
	}
	s.mcpOnce.Do(func() { s.mcpHTTP = s.mcpHandler() })
	s.mcpHTTP.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), mcpDeviceKey{}, dev.ID)))
}

func (s *Server) handleEvents(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeErr(w, http.StatusMethodNotAllowed, errors.New("method not allowed"))
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeErr(w, http.StatusInternalServerError, errors.New("streaming unsupported"))
		return
	}
	turn := strings.TrimSpace(r.URL.Query().Get("turn"))
	session := strings.TrimSpace(r.URL.Query().Get("session"))
	if turn == "" && session != "" {
		if latest, ok := s.hub.latestTurn(session); ok {
			turn = latest
		}
	}
	since := 0
	if v := r.URL.Query().Get("since"); v != "" {
		_, _ = fmt.Sscanf(v, "%d", &since)
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Connection", "keep-alive")
	// A chat subscription hears every turn bound to the chat; a turn
	// subscription hears only that turn.
	sub, cancel := s.hub.subscribe(turn, session)
	defer cancel()
	writeEvent := func(ev Event) bool {
		data, err := json.Marshal(ev)
		if err != nil {
			return true
		}
		if _, err := fmt.Fprintf(w, "id: %d\nevent: %s\ndata: %s\n\n", ev.Seq, ev.Type, data); err != nil {
			return false
		}
		flusher.Flush()
		return true
	}
	// A chat stream replays its latest turn while that turn is still running
	// (a finished turn is already in the transcript the client loaded), and
	// replays from since on a reconnect.
	if turn != "" && (session == "" || since > 0) {
		if page, found := s.hub.page(turn, since); found {
			if page.Reset && session == "" {
				// The buffer no longer holds everything after since: tell the
				// client to reload the chat, as yy_turn's reset does.
				if _, err := fmt.Fprintf(w, "event: reset\ndata: {\"type\":\"reset\"}\n\n"); err != nil {
					return
				}
				flusher.Flush()
			}
			for _, ev := range page.Events {
				if !writeEvent(ev) {
					return
				}
			}
		}
	} else if turn != "" && session != "" {
		// Opening a chat: replay the running turn only.
		if page, found := s.hub.page(turn, since); found && !page.Done {
			for _, ev := range page.Events {
				if !writeEvent(ev) {
					return
				}
			}
		}
	}
	heartbeat := time.NewTicker(20 * time.Second)
	defer heartbeat.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case ev := <-sub.ch:
			if !writeEvent(ev) {
				return
			}
		case <-heartbeat.C:
			if _, err := fmt.Fprint(w, ": ping\n\n"); err != nil {
				return
			}
			flusher.Flush()
		}
	}
}
