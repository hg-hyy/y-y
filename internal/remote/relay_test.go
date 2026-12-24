package remote

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
)

// testRelayHostKey is a syntactically valid host key (43 URL-safe chars).
const testRelayHostKey = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"

func TestRelayOptionsAreValidated(t *testing.T) {
	base := Options{Listen: "127.0.0.1:0", DevicesPath: filepath.Join(t.TempDir(), "d.json"), Host: &fakeHost{}}
	bad := base
	bad.RelayURL = "ftp://relay.example.com"
	bad.RelayHostKey = testRelayHostKey
	if _, err := New(bad); err == nil {
		t.Fatal("bad relay URL accepted")
	}
	noKey := base
	noKey.RelayURL = "https://relay.example.com"
	if _, err := New(noKey); err == nil {
		t.Fatal("relay URL without a host key accepted")
	}
	good := base
	good.RelayURL = "wss://relay.example.com/"
	good.RelayHostKey = testRelayHostKey
	s, err := New(good)
	if err != nil {
		t.Fatalf("valid relay options: %v", err)
	}
	if s.opts.RelayURL != "https://relay.example.com" {
		t.Fatalf("relay URL = %q", s.opts.RelayURL)
	}
}

func TestRelayPairingAdvertisesRelay(t *testing.T) {
	s, _, rt := newTestServer(t, &fakeHost{}, func(o *Options) {
		o.RelayURL = "wss://relay.example.com/"
		o.RelayHostKey = testRelayHostKey
	})
	code, _, u := s.PairingInfo()
	if !strings.Contains(u, "relay=https%3A%2F%2Frelay.example.com") || !strings.Contains(u, "host="+testRelayHostKey) {
		t.Fatalf("pairing URL = %q", u)
	}
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	pubB64 := base64.StdEncoding.EncodeToString(pub)
	payload := pairPayload(code, "Pixel", "android", pubB64)
	body, _ := json.Marshal(pairRequest{
		Code: code, Name: "Pixel", Platform: "android", PubKey: pubB64,
		Sig: base64.StdEncoding.EncodeToString(ed25519.Sign(priv, payload)),
	})
	res, err := (&http.Client{Transport: rt}).Post("http://"+s.Listening()+"/pair", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(res.Body)
		t.Fatalf("pair status %d: %s", res.StatusCode, b)
	}
	var out pairResponse
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	if out.RelayURL != "https://relay.example.com" || out.RelayHostKey != testRelayHostKey {
		t.Fatalf("pair answer relay = %q %q", out.RelayURL, out.RelayHostKey)
	}
}

func TestRelayTunnelListenerIsNeverLoopback(t *testing.T) {
	s, _, rt := newTestServer(t, &fakeHost{}, func(o *Options) {
		o.RelayURL = "https://relay.example.com"
		o.RelayHostKey = testRelayHostKey
	})
	tun := s.TunnelAddr()
	if tun == "" || tun == s.Listening() {
		t.Fatalf("tunnel addr = %q, listening = %q", tun, s.Listening())
	}
	hc := &http.Client{Transport: rt}
	// Direct loopback access to /devices needs the per-process admin token;
	// without it even a local caller is refused.
	noTok, err := hc.Get("http://" + s.Listening() + "/devices")
	if err != nil {
		t.Fatal(err)
	}
	_ = noTok.Body.Close()
	if noTok.StatusCode != http.StatusForbidden {
		t.Fatalf("loopback /devices without token = %d, want 403", noTok.StatusCode)
	}
	req, _ := http.NewRequest(http.MethodGet, "http://"+s.Listening()+"/devices", nil)
	req.Header.Set("X-YY-Admin", s.AdminToken())
	res, err := hc.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("loopback /devices with admin token = %d", res.StatusCode)
	}
	// The same request arriving through the tunnel listener comes from a
	// phone: it must be refused, never treated as loopback.
	res2, err := hc.Get("http://" + tun + "/devices")
	if err != nil {
		t.Fatal(err)
	}
	_ = res2.Body.Close()
	if res2.StatusCode != http.StatusForbidden {
		t.Fatalf("tunnel /devices = %d, want 403", res2.StatusCode)
	}
	// The tunnel listener still serves the rest of the surface.
	res3, err := hc.Get("http://" + tun + "/healthz")
	if err != nil {
		t.Fatal(err)
	}
	_ = res3.Body.Close()
	if res3.StatusCode != http.StatusOK {
		t.Fatalf("tunnel /healthz = %d", res3.StatusCode)
	}
	// Pairing over the tunnel works like any other remote request.
	dev, _, _ := pairDevice(t, s, rt, tun, "Pixel")
	if dev.Name != "Pixel" {
		t.Fatalf("device paired over tunnel = %+v", dev)
	}
}

func TestForceTLSUsesSelfSignedCertOnLoopback(t *testing.T) {
	s, err := New(Options{
		Listen:      "127.0.0.1:0",
		ForceTLS:    true,
		AutoCertDir: t.TempDir(),
		DevicesPath: filepath.Join(t.TempDir(), "d.json"),
		Host:        &fakeHost{},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Stop)
	if s.Fingerprint() == "" {
		t.Fatal("ForceTLS produced no fingerprint")
	}
	_, _, u := s.PairingInfo()
	if !strings.HasPrefix(u, "https://") || !strings.Contains(u, "fp=") {
		t.Fatalf("pairing URL = %q", u)
	}
	hc := &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}}
	res, err := hc.Get("https://" + s.Listening() + "/healthz")
	if err != nil {
		t.Fatalf("healthz over forced TLS: %v", err)
	}
	_ = res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("healthz = %d", res.StatusCode)
	}
}
