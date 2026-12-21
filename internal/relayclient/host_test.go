package relayclient

import (
	"bufio"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"yy/internal/relay"
	"yy/internal/relaytunnel"
)

// startTestRelay runs a relay on an ephemeral httptest server.
func startTestRelay(t *testing.T, opts relay.Options) string {
	t.Helper()
	s := relay.New(opts)
	ts := httptest.NewServer(s.Handler())
	t.Cleanup(ts.Close)
	return ts.URL
}

// waitState polls a host until it reaches want.
func waitState(t *testing.T, h *Host, want string, d time.Duration) (string, string) {
	t.Helper()
	deadline := time.Now().Add(d)
	for {
		st, detail := h.State()
		if st == want {
			return st, detail
		}
		if time.Now().After(deadline) {
			t.Fatalf("host state = %q (%s), want %q", st, detail, want)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// startHost runs a host in the background and waits until it is online.
func startHost(t *testing.T, opts Options) (*Host, context.CancelFunc) {
	t.Helper()
	h, err := NewHost(opts)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		h.Run(ctx)
		close(done)
	}()
	t.Cleanup(func() {
		cancel()
		select {
		case <-done:
		case <-time.After(3 * time.Second):
		}
	})
	waitState(t, h, StateOnline, 3*time.Second)
	return h, cancel
}

func TestLoadIdentityCreatesAndPersists(t *testing.T) {
	path := filepath.Join(t.TempDir(), "relay.json")
	first, err := LoadIdentity(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(first.KeyHash) != 43 {
		t.Fatalf("key hash = %q", first.KeyHash)
	}
	second, err := LoadIdentity(path)
	if err != nil {
		t.Fatal(err)
	}
	if second.KeyHash != first.KeyHash {
		t.Fatalf("key hash changed: %s vs %s", second.KeyHash, first.KeyHash)
	}
	// A tampered identity file is refused, not silently replaced.
	if err := os.WriteFile(path, []byte(`{"version":1,"key":"AAAA","public_key":"x"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadIdentity(path); err == nil {
		t.Fatal("tampered identity file was accepted")
	}
}

func TestNewHostValidatesOptions(t *testing.T) {
	idPath := filepath.Join(t.TempDir(), "relay.json")
	if _, err := NewHost(Options{RelayURL: "", IdentityPath: idPath, LocalAddr: "127.0.0.1:1"}); err == nil {
		t.Fatal("empty relay URL accepted")
	}
	if _, err := NewHost(Options{RelayURL: "ftp://x", IdentityPath: idPath, LocalAddr: "127.0.0.1:1"}); err == nil {
		t.Fatal("ftp relay URL accepted")
	}
	if _, err := NewHost(Options{RelayURL: "https://relay.example.com", IdentityPath: idPath}); err == nil {
		t.Fatal("missing local address accepted")
	}
	h, err := NewHost(Options{RelayURL: "wss://relay.example.com/", IdentityPath: idPath, LocalAddr: "127.0.0.1:8765"})
	if err != nil {
		t.Fatal(err)
	}
	if h.RelayURL() != "https://relay.example.com" {
		t.Fatalf("relay URL = %q", h.RelayURL())
	}
}

func TestHostForwardsTunnelToLocal(t *testing.T) {
	base := startTestRelay(t, relay.Options{Heartbeat: 150 * time.Millisecond})
	local := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "hello from local")
	}))
	t.Cleanup(local.Close)

	h, _ := startHost(t, Options{
		RelayURL:     base,
		IdentityPath: filepath.Join(t.TempDir(), "relay.json"),
		LocalAddr:    strings.TrimPrefix(local.URL, "http://"),
	})
	if h.ActiveStreams() != 0 {
		t.Fatalf("active streams = %d before any dial", h.ActiveStreams())
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn, err := relaytunnel.Phone(ctx, base, h.KeyHash(), "")
	if err != nil {
		t.Fatalf("phone: %v", err)
	}
	defer conn.Close()
	if _, err := io.WriteString(conn, "GET / HTTP/1.1\r\nHost: local\r\nConnection: close\r\n\r\n"); err != nil {
		t.Fatalf("write request: %v", err)
	}
	res, err := http.ReadResponse(bufio.NewReader(conn), nil)
	if err != nil {
		t.Fatalf("read response: %v", err)
	}
	body, err := io.ReadAll(res.Body)
	_ = res.Body.Close()
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	if res.StatusCode != http.StatusOK || string(body) != "hello from local" {
		t.Fatalf("response = %d %q", res.StatusCode, body)
	}
	// The stream ends and the host's counter returns to zero.
	_ = conn.Close()
	deadline := time.Now().Add(2 * time.Second)
	for h.ActiveStreams() != 0 {
		if time.Now().After(deadline) {
			t.Fatalf("active streams = %d after close", h.ActiveStreams())
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestHostStopsWhenReplaced(t *testing.T) {
	base := startTestRelay(t, relay.Options{})
	idPath := filepath.Join(t.TempDir(), "relay.json")

	first, _ := startHost(t, Options{RelayURL: base, IdentityPath: idPath, LocalAddr: "127.0.0.1:1"})
	second, _ := startHost(t, Options{RelayURL: base, IdentityPath: idPath, LocalAddr: "127.0.0.1:1"})
	if first.KeyHash() != second.KeyHash() {
		t.Fatalf("same identity file gave different key hashes")
	}
	waitState(t, first, StateReplaced, 3*time.Second)
	if st, _ := second.State(); st != StateOnline {
		t.Fatalf("second host state = %q, want online", st)
	}
}

func TestHostOfflineWhenRelayUnreachable(t *testing.T) {
	h, err := NewHost(Options{
		RelayURL:     "http://127.0.0.1:1",
		IdentityPath: filepath.Join(t.TempDir(), "relay.json"),
		LocalAddr:    "127.0.0.1:1",
		BackoffMin:   30 * time.Millisecond,
		BackoffMax:   60 * time.Millisecond,
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		h.Run(ctx)
		close(done)
	}()
	_, detail := waitState(t, h, StateOffline, 3*time.Second)
	if !strings.Contains(detail, "relay unreachable") {
		t.Fatalf("offline detail = %q", detail)
	}
	cancel()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("Run did not stop after cancel")
	}
	if st, _ := h.State(); st != StateStopped {
		t.Fatalf("state = %q, want stopped", st)
	}
}

func TestHostRefusedWithWrongRelayToken(t *testing.T) {
	base := startTestRelay(t, relay.Options{Token: "right-token"})
	h, err := NewHost(Options{
		RelayURL:     base,
		Token:        "wrong-token",
		IdentityPath: filepath.Join(t.TempDir(), "relay.json"),
		LocalAddr:    "127.0.0.1:1",
		BackoffMin:   30 * time.Millisecond,
		BackoffMax:   60 * time.Millisecond,
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go h.Run(ctx)
	_, detail := waitState(t, h, StateOffline, 3*time.Second)
	if !strings.Contains(detail, "refused") {
		t.Fatalf("offline detail = %q", detail)
	}
}
