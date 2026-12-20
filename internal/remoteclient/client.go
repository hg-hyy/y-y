// Package remoteclient is the phone side of yy's remote control: pairing
// with a desktop yy, calling its MCP tools over HTTPS and reading a turn's
// events. It has no dependency on the desktop packages, so a small mobile
// app can carry it without the agent, the tools or the UI.
package remoteclient

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Errors the client answers with.
var (
	ErrNotPaired    = errors.New("not paired yet")
	ErrUnauthorized = errors.New("this device was removed or its token expired: pair again")
	ErrBadBaseURL   = errors.New("the desktop address must be host:port, as 192.168.1.3:8765")
)

// Options configures a Client.
type Options struct {
	// BaseURL is the desktop's address, as https://192.168.1.3:8765 or
	// 192.168.1.3:8765 (https is assumed).
	BaseURL string
	// Fingerprint, when set, pins the desktop's certificate (the SHA-256 of
	// its DER, as hex groups separated by colons, as the desktop card shows).
	Fingerprint string
	// DeviceID and Token are what Pair returned.
	DeviceID string
	Token    string
	// Key is the phone's Ed25519 private key. Reusing it when pairing again
	// lets the desktop recognise the same phone and update its existing
	// device entry instead of adding another one; nil makes Pair generate a
	// new key.
	Key ed25519.PrivateKey
	// HTTPClient overrides the HTTP client (tests).
	HTTPClient *http.Client
}

// Client talks to one desktop yy.
type Client struct {
	base string

	mu      sync.Mutex
	devID   string
	token   string
	priv    ed25519.PrivateKey
	fp      string
	gotFP   string
	http    *http.Client
	tr      *http.Transport
	cs      *mcp.ClientSession
	lastSt  atomic.Int32
	timeout time.Duration
}

// NormalizeBase turns what the person typed into the desktop's base URL:
// https is assumed (the remote surface is HTTPS except on loopback), a path
// or trailing slash is dropped.
func NormalizeBase(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", ErrBadBaseURL
	}
	if !strings.Contains(s, "://") {
		s = "https://" + s
	}
	s = strings.TrimRight(s, "/")
	u, err := url.Parse(s)
	if err != nil || u.Host == "" {
		return "", ErrBadBaseURL
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return "", ErrBadBaseURL
	}
	return u.Scheme + "://" + u.Host, nil
}

// New builds a client; nothing connects until a call.
func New(opts Options) (*Client, error) {
	base, err := NormalizeBase(opts.BaseURL)
	if err != nil {
		return nil, err
	}
	c := &Client{
		base:    base,
		devID:   strings.TrimSpace(opts.DeviceID),
		token:   strings.TrimSpace(opts.Token),
		fp:      strings.TrimSpace(opts.Fingerprint),
		timeout: 30 * time.Second,
	}
	if len(opts.Key) == ed25519.PrivateKeySize {
		c.priv = opts.Key
	}
	if opts.HTTPClient != nil {
		c.http = opts.HTTPClient
		return c, nil
	}
	c.tr = &http.Transport{
		TLSClientConfig: &tls.Config{
			// The desktop's certificate is self-signed by default: the
			// handshake itself proves nothing, the fingerprint pin below
			// does (the card shows the same string to compare by eye).
			InsecureSkipVerify: true,
			VerifyPeerCertificate: func(rawCerts [][]byte, _ [][]*x509.Certificate) error {
				if len(rawCerts) == 0 {
					return errors.New("the desktop sent no certificate")
				}
				got := Fingerprint(rawCerts[0])
				c.mu.Lock()
				c.gotFP = got
				want := c.fp
				c.mu.Unlock()
				if want != "" && !strings.EqualFold(got, want) {
					return fmt.Errorf("certificate fingerprint mismatch: expected %s, got %s", want, got)
				}
				return nil
			},
		},
	}
	c.http = &http.Client{Transport: c.tr, Timeout: c.timeout}
	return c, nil
}

// Fingerprint is the SHA-256 of the desktop certificate seen in the last
// connection, as hex groups separated by colons.
func Fingerprint(der []byte) string {
	sum := sha256.Sum256(der)
	h := hex.EncodeToString(sum[:])
	var b strings.Builder
	for i := 0; i < len(h); i += 2 {
		if i > 0 {
			b.WriteByte(':')
		}
		b.WriteString(h[i : i+2])
	}
	return b.String()
}

// BaseURL is the normalized desktop address.
func (c *Client) BaseURL() string { return c.base }

// DeviceID and Token are the paired identity (empty before Pair).
func (c *Client) DeviceID() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.devID
}

// Token returns the bearer token.
func (c *Client) Token() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.token
}

// PrivateKey is the phone's Ed25519 key, the one Pair signed with (nil
// before Pair when none was given). Its Seed is what the app keeps to pair
// again as the same phone.
func (c *Client) PrivateKey() ed25519.PrivateKey {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.priv
}

// ServerFingerprint is the certificate fingerprint the desktop presented on
// the last connection.
func (c *Client) ServerFingerprint() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.gotFP
}

// Health checks that the desktop answers and returns its version.
func (c *Client) Health(ctx context.Context) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+"/healthz", nil)
	if err != nil {
		return "", err
	}
	res, err := c.http.Do(req)
	if err != nil {
		return "", friendlyNetErr(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return "", fmt.Errorf("desktop answered HTTP %d", res.StatusCode)
	}
	var out struct {
		OK      bool   `json:"ok"`
		Version string `json:"version"`
	}
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil {
		return "", err
	}
	return out.Version, nil
}

// PairResult is what pairing returns: the device identity and the token,
// plus the desktop's certificate fingerprint to show and pin.
type PairResult struct {
	DeviceID    string
	Token       string
	Scopes      []string
	Fingerprint string
}

// Pair exchanges the one-time code for a device token. The phone makes a
// fresh Ed25519 key and signs the pairing payload with it, as the desktop
// verifies.
func (c *Client) Pair(ctx context.Context, code, name, platform string) (PairResult, error) {
	code = strings.TrimSpace(code)
	name = strings.TrimSpace(name)
	if name == "" {
		name = "Android"
	}
	c.mu.Lock()
	priv := c.priv
	c.mu.Unlock()
	if len(priv) != ed25519.PrivateKeySize {
		var err error
		_, priv, err = ed25519.GenerateKey(rand.Reader)
		if err != nil {
			return PairResult{}, err
		}
	}
	pub := priv.Public().(ed25519.PublicKey)
	pubB64 := base64.StdEncoding.EncodeToString(pub)
	payload := "yy-pair-v1\n" + code + "\n" + name + "\n" + platform + "\n" + pubB64
	sig := base64.StdEncoding.EncodeToString(ed25519.Sign(priv, []byte(payload)))
	body, _ := json.Marshal(map[string]string{
		"code": code, "name": name, "platform": platform, "pubkey": pubB64, "sig": sig,
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+"/pair", bytes.NewReader(body))
	if err != nil {
		return PairResult{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := c.http.Do(req)
	if err != nil {
		return PairResult{}, friendlyNetErr(err)
	}
	defer res.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(res.Body, 1<<16))
	if res.StatusCode != http.StatusOK {
		return PairResult{}, errors.New(errorText(data, res.StatusCode))
	}
	var out struct {
		DeviceID string   `json:"device_id"`
		Token    string   `json:"token"`
		Scopes   []string `json:"scopes"`
	}
	if err := json.Unmarshal(data, &out); err != nil {
		return PairResult{}, fmt.Errorf("unexpected pairing answer: %v", err)
	}
	if out.DeviceID == "" || out.Token == "" {
		return PairResult{}, errors.New("the desktop returned no device token")
	}
	c.mu.Lock()
	c.devID, c.token, c.priv = out.DeviceID, out.Token, priv
	c.mu.Unlock()
	// A new pairing replaces the identity: drop any old MCP session.
	c.reset()
	return PairResult{DeviceID: out.DeviceID, Token: out.Token, Scopes: out.Scopes, Fingerprint: c.ServerFingerprint()}, nil
}

// errorText pulls the desktop's {"error": "..."} message out of a failed
// answer, falling back to the HTTP status.
func errorText(data []byte, status int) string {
	var out struct {
		Error string `json:"error"`
	}
	if json.Unmarshal(data, &out) == nil && out.Error != "" {
		return out.Error
	}
	return fmt.Sprintf("desktop answered HTTP %d", status)
}

// friendlyNetErr adds a hint to connection failures the phone commonly
// meets: not on the same network, the desktop not listening, or the
// firewall blocking the port.
func friendlyNetErr(err error) error {
	if err == nil {
		return nil
	}
	msg := err.Error()
	for _, key := range []string{"connection refused", "actively refused", "no route to host", "network is unreachable", "i/o timeout", "deadline exceeded", "no such host"} {
		if strings.Contains(strings.ToLower(msg), key) {
			return fmt.Errorf("%w (check that the phone and the desktop are on the same Wi-Fi or hotspot, remote access is on, and the desktop firewall allows the port)", err)
		}
	}
	return err
}

// authRT adds the device headers to every request to the desktop: the
// bearer token, the device id, the current unix time and a fresh nonce.
type authRT struct {
	c          *Client
	base       http.RoundTripper
	dev, token string
}

func randomHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func (t *authRT) RoundTrip(r *http.Request) (*http.Response, error) {
	r2 := r.Clone(r.Context())
	r2.Header.Set("Authorization", "Bearer "+t.token)
	r2.Header.Set("X-YY-Device", t.dev)
	r2.Header.Set("X-YY-Time", fmt.Sprintf("%d", time.Now().Unix()))
	r2.Header.Set("X-YY-Nonce", randomHex(16))
	res, err := t.base.RoundTrip(r2)
	if res != nil {
		t.c.lastSt.Store(int32(res.StatusCode))
	}
	return res, err
}

// session returns the MCP client session, connecting on first use.
func (c *Client) session(ctx context.Context) (*mcp.ClientSession, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.cs != nil {
		return c.cs, nil
	}
	if c.token == "" || c.devID == "" {
		return nil, ErrNotPaired
	}
	base := http.RoundTripper(c.tr)
	if c.tr == nil {
		base = c.http.Transport
		if base == nil {
			base = http.DefaultTransport
		}
	}
	rt := &authRT{c: c, base: base, dev: c.devID, token: c.token}
	hc := &http.Client{Transport: rt}
	tr := &mcp.StreamableClientTransport{Endpoint: c.base + "/mcp", HTTPClient: hc}
	cl := mcp.NewClient(&mcp.Implementation{Name: "yy-remote-android", Version: "0.2.0"}, nil)
	cs, err := cl.Connect(ctx, tr, nil)
	if err != nil {
		if c.lastSt.Load() == http.StatusUnauthorized {
			return nil, ErrUnauthorized
		}
		return nil, friendlyNetErr(err)
	}
	c.cs = cs
	return cs, nil
}

// reset drops the MCP session so the next call reconnects.
func (c *Client) reset() {
	c.mu.Lock()
	cs := c.cs
	c.cs = nil
	c.mu.Unlock()
	if cs != nil {
		go func() { _ = cs.Close() }()
	}
}

// Call runs one remote MCP tool and returns its text result.
func (c *Client) Call(ctx context.Context, name string, args map[string]any) (string, error) {
	if args == nil {
		args = map[string]any{}
	}
	cs, err := c.session(ctx)
	if err != nil {
		return "", err
	}
	res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		c.reset()
		if c.lastSt.Load() == http.StatusUnauthorized {
			return "", ErrUnauthorized
		}
		return "", friendlyNetErr(err)
	}
	text := ""
	if len(res.Content) > 0 {
		if tc, ok := res.Content[0].(*mcp.TextContent); ok {
			text = tc.Text
		}
	}
	if res.IsError {
		if strings.Contains(text, "unauthorized") {
			return "", ErrUnauthorized
		}
		return "", errors.New(text)
	}
	return text, nil
}

// RevokeSelf removes this device from the desktop: the token stops working
// at once.
func (c *Client) RevokeSelf(ctx context.Context) error {
	id := c.DeviceID()
	if id == "" {
		return ErrNotPaired
	}
	base := http.RoundTripper(c.tr)
	if base == nil {
		base = c.http.Transport
		if base == nil {
			base = http.DefaultTransport
		}
	}
	c.mu.Lock()
	dev, tok := c.devID, c.token
	c.mu.Unlock()
	hc := &http.Client{Transport: &authRT{c: c, base: base, dev: dev, token: tok}, Timeout: c.timeout}
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, c.base+"/devices/"+id, nil)
	if err != nil {
		return err
	}
	res, err := hc.Do(req)
	if err != nil {
		return friendlyNetErr(err)
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusOK {
		return nil
	}
	if res.StatusCode == http.StatusUnauthorized {
		return ErrUnauthorized
	}
	return fmt.Errorf("desktop answered HTTP %d", res.StatusCode)
}
