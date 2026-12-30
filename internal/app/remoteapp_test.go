package app

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"io"
	"math/big"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"yy/internal/remote"
)

type appRemoteRT struct {
	devID, token string
	n            *atomic.Int64
}

func (h *appRemoteRT) RoundTrip(r *http.Request) (*http.Response, error) {
	if h.token != "" {
		r.Header.Set("Authorization", "Bearer "+h.token)
		r.Header.Set("X-YY-Device", h.devID)
		r.Header.Set("X-YY-Time", itoa64(time.Now().Unix()))
		r.Header.Set("X-YY-Nonce", "appn"+itoa64(h.n.Add(1)))
	}
	return http.DefaultTransport.RoundTrip(r)
}

func itoa64(v int64) string {
	b, _ := json.Marshal(v)
	return string(b)
}

// pairAppRemote pairs a fresh phone key with the running server.
func pairAppRemote(t *testing.T, srv *remote.Server, addr, base string, insecure bool) (remote.Device, string) {
	t.Helper()
	code, _, _ := srv.PairingInfo()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	pubB64 := base64.StdEncoding.EncodeToString(pub)
	payload := "yy-pair-v1\n" + code + "\napp-test\nandroid\n" + pubB64
	sig := base64.StdEncoding.EncodeToString(ed25519.Sign(priv, []byte(payload)))
	body, _ := json.Marshal(map[string]string{"code": code, "name": "app-test", "platform": "android", "pubkey": pubB64, "sig": sig})
	client := &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: insecure}}}
	res, err := client.Post(base+"/pair", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatalf("pair: %v", err)
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		b, _ := io.ReadAll(res.Body)
		t.Fatalf("pair status %d: %s", res.StatusCode, b)
	}
	var out struct {
		DeviceID string `json:"device_id"`
		Token    string `json:"token"`
	}
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	for _, d := range srv.Devices() {
		if d.ID == out.DeviceID {
			return d, out.Token
		}
	}
	t.Fatalf("device %s not listed after pairing", out.DeviceID)
	return remote.Device{}, ""
}

func enableRemote(t *testing.T, a *app, listen string) {
	t.Helper()
	a.openSettings()
	a.fRemoteOn.Set(true)
	a.fRemoteListen.Set(listen)
	a.fRemoteWorkspace.Set("")
	a.fRemoteTimeout.Set("300")
	a.saveSettings()
}

// TestRemoteDefaultOffAndToggle checks that remote access is off by default,
// starts on save, serves /healthz, pairs a device, and stops when turned off.
func TestRemoteDefaultOffAndToggle(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "m", Theme: "dark"})
	if a.cfg.Remote.enabled() || a.remoteServer() != nil {
		t.Fatal("remote access is on by default")
	}
	if a.cfg.Remote.listen() != "0.0.0.0:8788" {
		t.Fatalf("default listen = %q", a.cfg.Remote.listen())
	}
	enableRemote(t, a, "127.0.0.1:0")
	srv := a.remoteServer()
	if srv == nil {
		t.Fatalf("remote server did not start: %s", a.remoteCard().info)
	}
	addr := srv.Listening()
	base := "http://" + addr
	res, err := http.Get(base + "/healthz")
	if err != nil {
		t.Fatalf("healthz: %v", err)
	}
	res.Body.Close()
	if res.StatusCode != 200 {
		t.Fatalf("healthz status = %d", res.StatusCode)
	}
	// Saved config keeps the setting.
	if cfg := loadConfig(); !cfg.Remote.enabled() || cfg.Remote.listen() != "127.0.0.1:0" {
		t.Fatalf("config.json remote = %+v", cfg.Remote)
	}
	// Pairing works and the device appears on the card.
	dev, token := pairAppRemote(t, srv, addr, base, false)
	if dev.ID == "" || token == "" {
		t.Fatal("pairing returned no device/token")
	}
	if got := len(a.remoteCard().devices); got != 1 {
		t.Fatalf("card lists %d devices, want 1", got)
	}
	// Turning it off stops the listener.
	a.openSettings()
	a.fRemoteOn.Set(false)
	a.saveSettings()
	if a.remoteServer() != nil {
		t.Fatal("remote server still running after turning it off")
	}
	if _, err := http.Get(base + "/healthz"); err == nil {
		t.Fatal("listener still answers after turning remote access off")
	}
}

// writeSelfSignedCert writes a self-signed certificate and its key under t's
// temp dir and returns both paths.
func writeSelfSignedCert(t *testing.T) (certFile, keyFile string) {
	t.Helper()
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber:          serial,
		Subject:               pkix.Name{CommonName: "yy remote test"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		KeyUsage:              x509.KeyUsageDigitalSignature,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		DNSNames:              []string{"localhost"},
		IPAddresses:           []net.IP{net.ParseIP("127.0.0.1")},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, priv.Public(), priv)
	if err != nil {
		t.Fatal(err)
	}
	keyDER, err := x509.MarshalPKCS8PrivateKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	certFile = filepath.Join(dir, "tls.crt")
	keyFile = filepath.Join(dir, "tls.key")
	if err := os.WriteFile(certFile, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(keyFile, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER}), 0o600); err != nil {
		t.Fatal(err)
	}
	return certFile, keyFile
}

// TestRemoteTLSCertServesHTTPSWithFingerprint checks the app wires explicit
// TLS certificate files into the remote server: it serves HTTPS on the
// loopback listener with the certificate's fingerprint on the card and
// refuses plain HTTP. The listener stays on loopback so the test never
// triggers a Windows firewall prompt; the policy that a non-loopback listen
// without cert files gets an auto-generated self-signed certificate is
// covered by the remote package's tests, and TLS forced on loopback by
// TestRemoteRelayEndToEnd.
func TestRemoteTLSCertServesHTTPSWithFingerprint(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "m", Theme: "dark"})
	certFile, keyFile := writeSelfSignedCert(t)
	a.openSettings()
	a.fRemoteOn.Set(true)
	a.fRemoteListen.Set("127.0.0.1:0")
	a.fRemoteWorkspace.Set("")
	a.fRemoteTimeout.Set("300")
	a.fRemoteTLSCert.Set(certFile)
	a.fRemoteTLSKey.Set(keyFile)
	a.saveSettings()
	srv := a.remoteServer()
	if srv == nil {
		t.Fatalf("remote server did not start with the TLS certificate: %s", a.remoteCard().info)
	}
	if srv.Fingerprint() == "" {
		t.Fatal("TLS server has no certificate fingerprint")
	}
	addr := srv.Listening()
	_, port, err := net.SplitHostPort(addr)
	if err != nil {
		t.Fatal(err)
	}
	base := "https://127.0.0.1:" + port
	client := &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}}
	res, err := client.Get(base + "/healthz")
	if err != nil {
		t.Fatalf("https healthz: %v", err)
	}
	res.Body.Close()
	if res.StatusCode != 200 {
		t.Fatalf("https healthz status = %d", res.StatusCode)
	}
	if res.TLS == nil || res.TLS.Version < tls.VersionTLS13 {
		t.Fatalf("TLS version = %v, want TLS 1.3+", res.TLS)
	}
	if res, err := http.Get("http://127.0.0.1:" + port + "/healthz"); err == nil {
		res.Body.Close()
		if res.StatusCode == http.StatusOK {
			t.Fatal("plain HTTP answered 200 on a TLS listener")
		}
	}
	if fp := a.remoteCard().fp; fp == "" || fp != srv.Fingerprint() {
		t.Fatalf("card fingerprint = %q, want %q", fp, srv.Fingerprint())
	}
}

// TestRemoteAskWithoutKeyPublishesErrorAndDone drives yy_ask through the MCP
// tool face of the app host: with no API key the turn fails, the phone sees
// an error event and turn_done, the chat is created in the remote workspace
// and opened on the desktop (a chat the phone starts is the desktop's chat).
func TestRemoteAskWithoutKeyPublishesErrorAndDone(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "m", Theme: "dark"})
	before := len(a.convs.Peek())
	enableRemote(t, a, "127.0.0.1:0")
	srv := a.remoteServer()
	if srv == nil {
		t.Fatalf("remote server did not start: %s", a.remoteCard().info)
	}
	addr := srv.Listening()
	base := "http://" + addr
	dev, token := pairAppRemote(t, srv, addr, base, false)

	var nonce atomic.Int64
	hc := &http.Client{Transport: &appRemoteRT{devID: dev.ID, token: token, n: &nonce}}
	tr := &mcp.StreamableClientTransport{Endpoint: base + "/mcp", HTTPClient: hc}
	c := mcp.NewClient(&mcp.Implementation{Name: "app-test", Version: "1"}, nil)
	cs, err := c.Connect(context.Background(), tr, nil)
	if err != nil {
		t.Fatalf("mcp connect: %v", err)
	}
	defer cs.Close()

	call := func(name string, args map[string]any) (string, error) {
		res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
		if err != nil {
			return "", err
		}
		text := ""
		if len(res.Content) > 0 {
			if tc, ok := res.Content[0].(*mcp.TextContent); ok {
				text = tc.Text
			}
		}
		if res.IsError {
			return text, io.EOF
		}
		return text, nil
	}
	text, err := call("yy_ask", map[string]any{"prompt": "hello remote", "client_msg_id": "c1"})
	if err != nil {
		t.Fatalf("yy_ask: %v (%s)", err, text)
	}
	var started struct {
		TurnID    string `json:"turn_id"`
		SessionID string `json:"session_id"`
	}
	if err := json.Unmarshal([]byte(text), &started); err != nil || started.TurnID == "" || started.SessionID == "" {
		t.Fatalf("yy_ask result = %s (%v)", text, err)
	}
	// Wait for the turn to end and inspect its events.
	since := 0
	var kinds []string
	deadline := time.Now().Add(5 * time.Second)
	done := false
	for !done && time.Now().Before(deadline) {
		pt, err := call("yy_turn", map[string]any{"turn_id": started.TurnID, "since": since})
		if err != nil {
			t.Fatalf("yy_turn: %v (%s)", err, pt)
		}
		var page remote.TurnPage
		if err := json.Unmarshal([]byte(pt), &page); err != nil {
			t.Fatalf("yy_turn result: %s", pt)
		}
		for _, ev := range page.Events {
			kinds = append(kinds, ev.Type)
		}
		since = page.Next
		done = page.Done
		if !done {
			time.Sleep(30 * time.Millisecond)
		}
	}
	if !done {
		t.Fatalf("turn did not finish; events=%v", kinds)
	}
	hasError, hasDone, hasUser := false, false, false
	for _, k := range kinds {
		switch k {
		case remote.EventError:
			hasError = true
		case remote.EventTurnDone:
			hasDone = true
		case remote.EventUser:
			hasUser = true
		}
	}
	if !hasError || !hasDone || !hasUser {
		t.Fatalf("events = %v, want user_message, an error event and turn_done", kinds)
	}
	// The chat was created in the remote workspace and is the desktop's chat.
	if got := len(a.convs.Peek()); got != before+1 {
		t.Fatalf("conversations = %d, want %d", got, before+1)
	}
	if a.cur == nil || a.cur.sid != started.SessionID {
		t.Fatalf("desktop current chat = %v, want the chat the phone started (%s)", a.cur, started.SessionID)
	}
	// Revoking the device makes the token answer 401.
	if ok, err := srv.Revoke(dev.ID); err != nil || !ok {
		t.Fatalf("Revoke = %v, %v", ok, err)
	}
	req, _ := http.NewRequest(http.MethodPost, base+"/mcp", strings.NewReader(`{}`))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("X-YY-Device", dev.ID)
	req.Header.Set("X-YY-Time", itoa64(time.Now().Unix()))
	req.Header.Set("X-YY-Nonce", "revoke-check")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("revoked token status = %d, want 401", res.StatusCode)
	}
}
