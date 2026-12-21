package app

import (
	"context"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"yy/internal/relay"
	"yy/internal/relayclient"
	"yy/internal/remoteclient"
	"yy/internal/yyhome"
)

// TestRemoteRelayEndToEnd drives the settings card's relay fields: saving a
// relay URL and token starts the remote server with TLS forced on loopback,
// the relay host connection registers, a phone that knows only the relay
// reaches the desktop and pins its certificate, the token lives sealed in
// auth.json (never in config.json), and turning remote access off stops the
// host connection too.
func TestRemoteRelayEndToEnd(t *testing.T) {
	isolateProfile(t)
	const token = "relay-token-app-test"
	rts := httptest.NewServer(relay.New(relay.Options{Token: token}).Handler())
	t.Cleanup(rts.Close)

	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "m", Theme: "dark"})
	a.openSettings()
	a.fRemoteOn.Set(true)
	a.fRemoteListen.Set("127.0.0.1:0")
	a.fRemoteRelayURL.Set(rts.URL)
	a.fRemoteRelayToken.Set(token)
	a.saveSettings()

	srv := a.remoteServer()
	if srv == nil {
		t.Fatalf("remote server did not start: %s", a.remoteInfo.Peek())
	}
	if srv.Fingerprint() == "" {
		t.Fatal("relay configured but loopback listener is not TLS")
	}
	host := a.remoteRelayHost()
	if host == nil {
		t.Fatal("relay configured but no host connection started")
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		st, detail := host.State()
		if st == relayclient.StateOnline {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("relay host state = %q (%s), want online", st, detail)
		}
		time.Sleep(10 * time.Millisecond)
	}
	code, _, url := srv.PairingInfo()
	if code == "" || !strings.Contains(url, "relay=") || !strings.Contains(url, "host="+host.KeyHash()) {
		t.Fatalf("pairing URL = %q, want relay and host key", url)
	}

	// A phone on another network: the direct address is a dead port, so the
	// connection has to take the relay tunnel, and the pinned fingerprint
	// still has to be the desktop's own certificate.
	phone, err := remoteclient.New(remoteclient.Options{
		BaseURL:      "https://127.0.0.1:1",
		RelayURL:     rts.URL,
		RelayHostKey: host.KeyHash(),
		RelayToken:   token,
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if ver, err := phone.Health(ctx); err != nil || ver != Version {
		t.Fatalf("Health through relay = %q, %v", ver, err)
	}
	if got := phone.ServerFingerprint(); !strings.EqualFold(got, srv.Fingerprint()) {
		t.Fatalf("pinned fingerprint = %q, desktop has %q", got, srv.Fingerprint())
	}

	// The card's relay line names the state and the host key.
	a.refreshRemoteInfo()
	if line := a.remoteUI.relay.Peek(); !strings.Contains(line, relayclient.StateOnline) || !strings.Contains(line, host.KeyHash()) {
		t.Fatalf("card relay line = %q", line)
	}

	// The token is kept out of config.json and sealed in auth.json; loading
	// the config brings it back in memory for the next start.
	cfgPath, err := yyhome.Resolve("config.json")
	if err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(cfgPath); err == nil {
		if strings.Contains(string(data), token) || strings.Contains(string(data), "relay_token") {
			t.Fatal("config.json holds the relay token")
		}
	}
	authFile, err := yyhome.Resolve("auth.json")
	if err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(authFile); err != nil || strings.Contains(string(data), token) {
		t.Fatalf("auth.json = %q, %v; want the token sealed, not plaintext", data, err)
	}
	loaded := loadConfig()
	if loaded.Remote.relayURL() != rts.URL || loaded.Remote.relayToken() != token {
		t.Fatalf("loaded relay = %q / %q", loaded.Remote.relayURL(), loaded.Remote.relayToken())
	}

	// Turning remote access off stops the host connection as well.
	a.openSettings()
	a.fRemoteOn.Set(false)
	a.saveSettings()
	if a.remoteServer() != nil || a.remoteRelayHost() != nil {
		t.Fatal("relay host still running after turning remote access off")
	}
}

// TestRemoteRelayBadURLFailsStart checks a relay address that is not an
// http(s)/ws(s) URL fails the start and says why on the card.
func TestRemoteRelayBadURLFailsStart(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "m", Theme: "dark"})
	a.openSettings()
	a.fRemoteOn.Set(true)
	a.fRemoteListen.Set("127.0.0.1:0")
	a.fRemoteRelayURL.Set("ftp://relay.example.com")
	a.saveSettings()
	if a.remoteServer() != nil || a.remoteRelayHost() != nil {
		t.Fatal("server started with an invalid relay URL")
	}
	if info := a.remoteInfo.Peek(); info == "" {
		t.Fatal("card does not say why remote access could not start")
	}
}
