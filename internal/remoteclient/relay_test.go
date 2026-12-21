package remoteclient

import (
	"context"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"yy/internal/relay"
	"yy/internal/relayclient"
	"yy/internal/remote"
)

// waitHostOnline waits for a relay host agent to register.
func waitHostOnline(t *testing.T, h *relayclient.Host) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		st, detail := h.State()
		if st == relayclient.StateOnline {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("host state = %q (%s), want online", st, detail)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestPhoneReachesDesktopThroughRelay(t *testing.T) {
	// A relay on an ephemeral port.
	rts := httptest.NewServer(relay.New(relay.Options{}).Handler())
	t.Cleanup(rts.Close)

	// The desktop's relay identity; the host key the phone dials is its hash.
	idPath := filepath.Join(t.TempDir(), "relay.json")
	id, err := relayclient.LoadIdentity(idPath)
	if err != nil {
		t.Fatal(err)
	}

	// The desktop remote server: TLS forced even on loopback (so the relay
	// stays blind), relay advertised, tunnel listener opened.
	s, _ := startServer(t, func(o *remote.Options) {
		o.AutoCertDir = t.TempDir()
		o.ForceTLS = true
		o.RelayURL = rts.URL
		o.RelayHostKey = id.KeyHash
	})
	if s.TunnelAddr() == "" {
		t.Fatal("relay configured but no tunnel listener")
	}

	// The host agent registers on the relay and forwards streams to the
	// desktop's tunnel listener.
	host, err := relayclient.NewHost(relayclient.Options{
		RelayURL:     rts.URL,
		IdentityPath: idPath,
		LocalAddr:    s.TunnelAddr(),
	})
	if err != nil {
		t.Fatal(err)
	}
	hctx, hcancel := context.WithCancel(context.Background())
	hdone := make(chan struct{})
	go func() {
		host.Run(hctx)
		close(hdone)
	}()
	t.Cleanup(func() {
		hcancel()
		select {
		case <-hdone:
		case <-time.After(3 * time.Second):
		}
	})
	waitHostOnline(t, host)

	// The phone knows only the relay: the direct address is a dead port, so
	// every connection has to take the tunnel.
	c, err := New(Options{
		BaseURL:      "https://127.0.0.1:1",
		RelayURL:     rts.URL,
		RelayHostKey: id.KeyHash,
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	ver, err := c.Health(ctx)
	if err != nil || ver != "test-version" {
		t.Fatalf("Health through relay = %q, %v", ver, err)
	}
	// The TLS session ran end to end inside the tunnel: the pinned
	// fingerprint is the desktop's own certificate.
	if got := c.ServerFingerprint(); got == "" || !strings.EqualFold(got, s.Fingerprint()) {
		t.Fatalf("fingerprint through relay = %q, desktop has %q", got, s.Fingerprint())
	}

	// Pairing over the relay adopts the relay the desktop advertises.
	code, _, _ := s.PairingInfo()
	pr, err := c.Pair(ctx, code, "Pixel", "android")
	if err != nil {
		t.Fatalf("Pair through relay: %v", err)
	}
	if pr.DeviceID == "" || pr.Token == "" || pr.RelayURL != rts.URL || pr.HostKey != id.KeyHash {
		t.Fatalf("pair result = %+v", pr)
	}
	if c.DeviceID() != pr.DeviceID || c.Token() != pr.Token {
		t.Fatal("client did not keep the paired identity")
	}

	// A tool call and its turn run over the same tunnel.
	res, err := c.Ask(ctx, "hello from outside", "", "msg-relay-1")
	if err != nil {
		t.Fatalf("Ask through relay: %v", err)
	}
	done := false
	since := 0
	deadline := time.Now().Add(8 * time.Second)
	for !done && time.Now().Before(deadline) {
		page, err := c.Turn(ctx, res.TurnID, since)
		if err != nil {
			t.Fatalf("Turn through relay: %v", err)
		}
		since = page.Next
		done = page.Done
		if !done {
			time.Sleep(20 * time.Millisecond)
		}
	}
	if !done {
		t.Fatal("turn did not finish through the relay")
	}
}

func TestRelayOptionsNeedBothParts(t *testing.T) {
	if _, err := New(Options{BaseURL: "https://127.0.0.1:8765", RelayURL: "https://relay.example.com"}); err == nil {
		t.Fatal("relay URL without host key accepted")
	}
	if _, err := New(Options{BaseURL: "https://127.0.0.1:8765", RelayHostKey: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}); err == nil {
		t.Fatal("host key without relay URL accepted")
	}
	if _, err := New(Options{BaseURL: "https://127.0.0.1:8765", RelayURL: "ftp://x", RelayHostKey: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}); err == nil {
		t.Fatal("bad relay URL accepted")
	}
	c, err := New(Options{BaseURL: "https://127.0.0.1:8765", RelayURL: "wss://relay.example.com/", RelayHostKey: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"})
	if err != nil {
		t.Fatal(err)
	}
	if u, _, _ := c.relayInfo(); u != "https://relay.example.com" {
		t.Fatalf("normalized relay URL = %q", u)
	}
}
