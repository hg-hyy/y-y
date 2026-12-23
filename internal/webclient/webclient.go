// Package webclient builds the HTTP client yy uses to read web pages.
//
// Go sends a post-quantum hybrid key share (X25519MLKEM768) in its
// ClientHello by default. Some hosts stall on it and never answer the
// handshake, so when a TLS handshake times out the client retries the GET
// once with classical curves only, and remembers that host: later requests
// to it (from any client built here) go straight to the classical transport.
// Every other failure is returned as is.
package webclient

import (
	"crypto/tls"
	"net/http"
	"strings"
	"sync"
	"time"
)

// hostSet remembers the hosts that needed the classical-curve transport.
type hostSet struct {
	mu sync.Mutex
	m  map[string]bool
}

func newHostSet() *hostSet { return &hostSet{m: map[string]bool{}} }

func (h *hostSet) has(host string) bool {
	if h == nil {
		return false
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.m[host]
}

func (h *hostSet) add(host string) {
	if h == nil {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.m[host] = true
}

// defaultHosts is shared by every client New builds in this process, so a
// host that once stalled is not asked again to try the default handshake.
var defaultHosts = newHostSet()

// newClient is the seam tests use to supply fake transports and an isolated
// host memory.
func newClient(primary, secondary http.RoundTripper) *http.Client {
	return newClientWithHosts(primary, secondary, newHostSet())
}

func newClientWithHosts(primary, secondary http.RoundTripper, hosts *hostSet) *http.Client {
	return &http.Client{Transport: &fallback{primary: primary, secondary: secondary, hosts: hosts}}
}

// New returns a client for page reads: timeout bounds the whole request and
// checkRedirect the redirect hops. On a TLS handshake timeout the request is
// retried once on a transport that offers classical curves only, and the host
// is remembered for the rest of the process.
func New(timeout time.Duration, checkRedirect func(req *http.Request, via []*http.Request) error) *http.Client {
	return &http.Client{
		Timeout:       timeout,
		CheckRedirect: checkRedirect,
		Transport:     &fallback{hosts: defaultHosts},
	}
}

// fallback runs requests on primary, except for hosts already known to stall
// or after a TLS handshake timeout: those go to secondary (the classical-curve
// clone of the default transport).
type fallback struct {
	primary   http.RoundTripper
	secondary http.RoundTripper
	hosts     *hostSet
	once      sync.Once
}

func (f *fallback) RoundTrip(req *http.Request) (*http.Response, error) {
	host := ""
	if req.URL != nil {
		host = strings.ToLower(req.URL.Hostname())
	}
	if host != "" && f.hosts.has(host) {
		return f.second().RoundTrip(req)
	}
	primary := f.primary
	if primary == nil {
		primary = http.DefaultTransport
	}
	resp, err := primary.RoundTrip(req)
	if err == nil || !isHandshakeTimeout(err) {
		return resp, err
	}
	if host != "" {
		f.hosts.add(host)
	}
	return f.second().RoundTrip(req.Clone(req.Context()))
}

// second returns the classical-curve transport, built on first use.
func (f *fallback) second() http.RoundTripper {
	f.once.Do(func() {
		if f.secondary == nil {
			f.secondary = classicalTransport()
		}
	})
	return f.secondary
}

// isHandshakeTimeout matches the error net/http reports when the peer never
// answers a TLS handshake ("net/http: TLS handshake timeout").
func isHandshakeTimeout(err error) bool {
	return err != nil && strings.Contains(strings.ToLower(err.Error()), "tls handshake timeout")
}

// classicalTransport clones the default transport with a TLS config that
// offers X25519, P-256 and P-384 only, leaving out the ML-KEM hybrid key
// share. Proxies and timeouts keep their defaults.
func classicalTransport() *http.Transport {
	var tr *http.Transport
	if base, ok := http.DefaultTransport.(*http.Transport); ok {
		tr = base.Clone()
	} else {
		tr = &http.Transport{Proxy: http.ProxyFromEnvironment}
	}
	tr.TLSClientConfig = &tls.Config{CurvePreferences: []tls.CurveID{tls.X25519, tls.CurveP256, tls.CurveP384}}
	return tr
}
