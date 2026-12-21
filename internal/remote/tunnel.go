package remote

import (
	"context"
	"crypto/tls"
	"fmt"
	"net"
	"net/http"
	"time"
)

// TunnelAddr is the loopback address of the relay tunnel listener, or ""
// when relay access is not configured. The desktop's relay host agent
// forwards tunneled streams there; requests arriving on it are marked so
// they never inherit loopback-only trust.
func (s *Server) TunnelAddr() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.tunnelLn == nil {
		return ""
	}
	return s.tunnelLn.Addr().String()
}

// tunnelHandler marks requests that arrive through the relay tunnel
// listener: they come from a phone, so /devices and DELETE /devices/<id>
// must refuse them exactly as they refuse any other non-loopback client.
func tunnelHandler(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r2 := r.Clone(r.Context())
		r2.RemoteAddr = "relay-tunnel"
		next.ServeHTTP(w, r2)
	})
}

// openTunnel opens the loopback-only listener the desktop's relay host
// agent forwards streams to, when relay access is configured. It returns
// nils when there is no relay.
func (s *Server) openTunnel(mux http.Handler) (net.Listener, *http.Server, error) {
	if s.opts.RelayURL == "" {
		return nil, nil, nil
	}
	tl, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, nil, fmt.Errorf("remote: tunnel listener: %w", err)
	}
	return tl, &http.Server{Handler: tunnelHandler(mux), ReadHeaderTimeout: 10 * time.Second}, nil
}

// serveListener serves ln with srv in the background, wrapping it in TLS
// when tlsCfg is set.
func serveListener(srv *http.Server, ln net.Listener, tlsCfg *tls.Config) {
	go func() {
		if tlsCfg != nil {
			_ = srv.Serve(tls.NewListener(ln, tlsCfg))
			return
		}
		_ = srv.Serve(ln)
	}()
}

// stopTunnel closes the relay tunnel listener and its HTTP server.
func stopTunnel(tsrv *http.Server, tl net.Listener) {
	if tl != nil {
		_ = tl.Close()
	}
	if tsrv != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		_ = tsrv.Shutdown(ctx)
		cancel()
		_ = tsrv.Close()
	}
}
