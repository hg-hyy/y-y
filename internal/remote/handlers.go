package remote

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io/fs"
	"net"
	"net/http"
	"strings"

	"yy/internal/packed"
)

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}

func (s *Server) handleHealthz(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeErr(w, http.StatusMethodNotAllowed, errors.New("method not allowed"))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "version": s.opts.Version})
}

type pairRequest struct {
	Code     string `json:"code"`
	Name     string `json:"name"`
	Platform string `json:"platform"`
	PubKey   string `json:"pubkey"`
	Sig      string `json:"sig"`
}

type pairResponse struct {
	DeviceID string   `json:"device_id"`
	Token    string   `json:"token"`
	Scopes   []string `json:"scopes"`
	// RelayURL and RelayHostKey let the phone reach this desktop through
	// yy's blind relay when it is off the local network; both are empty
	// when relay access is not configured.
	RelayURL     string `json:"relay_url,omitempty"`
	RelayHostKey string `json:"host_key,omitempty"`
}

func (s *Server) handlePair(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, errors.New("method not allowed"))
		return
	}
	var in pairRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&in); err != nil {
		writeErr(w, http.StatusBadRequest, errors.New("bad request body"))
		return
	}
	in.Code = strings.TrimSpace(in.Code)
	in.Name = strings.TrimSpace(in.Name)
	in.Platform = strings.TrimSpace(in.Platform)
	if in.Name == "" || len(in.Name) > 64 {
		writeErr(w, http.StatusBadRequest, errors.New("name is required"))
		return
	}
	if !verifyPairSig(in.PubKey, in.Sig, pairPayload(in.Code, in.Name, in.Platform, in.PubKey)) {
		writeErr(w, http.StatusBadRequest, ErrBadSignature)
		return
	}
	if err := s.pair.reserve(in.Code); err != nil {
		status := http.StatusForbidden
		switch {
		case errors.Is(err, ErrPairLocked):
			status = http.StatusTooManyRequests
		case errors.Is(err, ErrPairBusy):
			status = http.StatusConflict
		}
		writeErr(w, status, err)
		return
	}
	token := newToken()
	dev, updated, err := s.devices.upsertPair(Device{
		ID:        "dev_" + randomHex(4),
		Name:      in.Name,
		Platform:  in.Platform,
		PubKey:    in.PubKey,
		TokenHash: hashToken(token),
		Scopes:    DefaultScopes(),
		PairedAt:  s.opts.Now(),
	})
	if err != nil {
		s.pair.release()
		status := http.StatusServiceUnavailable
		if errors.Is(err, ErrDeviceLimit) {
			status = http.StatusConflict
		}
		writeErr(w, status, err)
		return
	}
	s.pair.consume()
	action := "remote.pair"
	if updated {
		action = "remote.pair.update"
	}
	s.audit(action, "device "+dev.ID+" ("+dev.Name+")")
	s.changed()
	writeJSON(w, http.StatusOK, pairResponse{
		DeviceID: dev.ID, Token: token, Scopes: dev.Scopes,
		RelayURL: s.opts.RelayURL, RelayHostKey: s.opts.RelayHostKey,
	})
}

// remoteIsLoopback reports whether the request came straight from this
// machine. It trusts r.RemoteAddr, so it assumes the server listens directly
// with no reverse proxy in front: behind a local proxy every proxied request
// would look like loopback. Loopback alone is not enough for the management
// endpoints: a sandboxed local process can reach a loopback listener too, so
// handleDevices and loopback handleDevice also require the per-process admin
// token (see adminOK).
func remoteIsLoopback(r *http.Request) bool {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return false
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// adminHeader carries the per-process admin token on loopback management
// requests.
const adminHeader = "X-YY-Admin"

// adminOK reports whether the request carries the server's admin token. An
// unset token never matches, so a failed random draw fails closed.
func (s *Server) adminOK(r *http.Request) bool {
	got := r.Header.Get(adminHeader)
	if s.adminToken == "" || got == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(got), []byte(s.adminToken)) == 1
}

func (s *Server) handleDevices(w http.ResponseWriter, r *http.Request) {
	if !remoteIsLoopback(r) || !s.adminOK(r) {
		writeErr(w, http.StatusForbidden, ErrForbidden)
		return
	}
	if r.Method != http.MethodGet {
		writeErr(w, http.StatusMethodNotAllowed, errors.New("method not allowed"))
		return
	}
	writeJSON(w, http.StatusOK, s.devices.list())
}

func (s *Server) handleDevice(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimPrefix(r.URL.Path, "/devices/")
	if id == "" || strings.Contains(id, "/") {
		writeErr(w, http.StatusNotFound, ErrNotFound)
		return
	}
	if r.Method != http.MethodDelete {
		writeErr(w, http.StatusMethodNotAllowed, errors.New("method not allowed"))
		return
	}
	if !remoteIsLoopback(r) || !s.adminOK(r) {
		// A phone may only remove itself.
		dev, ok := s.authDevice(r)
		if !ok || dev.ID != id {
			if remoteIsLoopback(r) {
				writeErr(w, http.StatusForbidden, ErrForbidden)
			} else {
				writeErr(w, http.StatusUnauthorized, ErrUnauthorized)
			}
			return
		}
	}
	ok, err := s.Revoke(id)
	if err != nil {
		writeErr(w, http.StatusServiceUnavailable, err)
		return
	}
	if !ok {
		writeErr(w, http.StatusNotFound, ErrNotFound)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// authDevice validates the same headers as requireDevice without wrapping a
// handler (used by DELETE /devices/<self>).
func (s *Server) authDevice(r *http.Request) (Device, bool) {
	auth := r.Header.Get("Authorization")
	if !strings.HasPrefix(auth, "Bearer ") {
		return Device{}, false
	}
	dev, ok := s.devices.byToken(strings.TrimSpace(strings.TrimPrefix(auth, "Bearer ")))
	if !ok || dev.ID != strings.TrimSpace(r.Header.Get("X-YY-Device")) {
		return Device{}, false
	}
	if !s.checkDeviceReplay(r, dev.ID) {
		return Device{}, false
	}
	return dev, true
}

func (s *Server) handleStatic(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		writeErr(w, http.StatusMethodNotAllowed, errors.New("method not allowed"))
		return
	}
	name := strings.TrimPrefix(r.URL.Path, "/")
	if name == "" {
		name = "index.html"
	}
	if strings.Contains(name, "..") || strings.ContainsAny(name, `\/`) {
		writeErr(w, http.StatusNotFound, ErrNotFound)
		return
	}
	raw, err := fs.ReadFile(webFS, "web/"+name+".gz")
	if err != nil {
		writeErr(w, http.StatusNotFound, ErrNotFound)
		return
	}
	data := []byte(packed.Text("web/"+name+".gz", raw))
	switch {
	case strings.HasSuffix(name, ".html"):
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self'; connect-src 'self'; img-src 'self' data:; base-uri 'none'; frame-ancestors 'none'")
	case strings.HasSuffix(name, ".js"):
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
	case strings.HasSuffix(name, ".css"):
		w.Header().Set("Content-Type", "text/css; charset=utf-8")
	default:
		w.Header().Set("Content-Type", "application/octet-stream")
	}
	_, _ = w.Write(data)
}
