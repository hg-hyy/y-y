package main

import (
	"context"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo"

	"yy/internal/relay"
	"yy/internal/relayclient"
	"yy/internal/remote"
)

// TestPairThroughRelay drives the app the way an outside phone pairs: the
// form holds a dead desktop address plus the relay URL, host key and token;
// the connection takes the relay tunnel, the phone pins the desktop's
// certificate, keeps the relay route, and reconnects with it on the next
// run.
func TestPairThroughRelay(t *testing.T) {
	mygo.App.SetPath(mygo.PathUserData, t.TempDir())
	const token = "mobile-relay-token"
	rts := httptest.NewServer(relay.New(relay.Options{Token: token}).Handler())
	defer rts.Close()
	idPath := filepath.Join(t.TempDir(), "relay.json")
	id, err := relayclient.LoadIdentity(idPath)
	if err != nil {
		t.Fatal(err)
	}
	srv, err := remote.New(remote.Options{
		Listen:       "127.0.0.1:0",
		Workspace:    t.TempDir(),
		DevicesPath:  filepath.Join(t.TempDir(), "devices.json"),
		AutoCertDir:  t.TempDir(),
		ForceTLS:     true,
		RelayURL:     rts.URL,
		RelayHostKey: id.KeyHash,
		Host:         testHost{},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := srv.Start(); err != nil {
		t.Fatal(err)
	}
	defer srv.Stop()
	host, err := relayclient.NewHost(relayclient.Options{
		RelayURL:     rts.URL,
		Token:        token,
		IdentityPath: idPath,
		LocalAddr:    srv.TunnelAddr(),
	})
	if err != nil {
		t.Fatal(err)
	}
	hctx, hcancel := context.WithCancel(context.Background())
	defer hcancel()
	go host.Run(hctx)
	waitFor(t, "relay host online", func() bool {
		st, _ := host.State()
		return st == relayclient.StateOnline
	})

	a := newApp()
	a.fAddr.Set("https://127.0.0.1:1")
	code, _, _ := srv.PairingInfo()
	a.fCode.Set(code)
	a.fName.Set("outside phone")
	a.fRelayURL.Set(rts.URL)
	a.fRelayHostKey.Set(id.KeyHash)
	a.fRelayToken.Set(token)
	a.doPair()
	waitFor(t, "pairing through relay", func() bool {
		return a.client() != nil && a.screen.Peek() == "sessions"
	})
	if a.save.RelayURL != rts.URL || a.save.RelayHostKey != id.KeyHash || a.save.RelayToken != token {
		t.Fatalf("saved relay = %q / %q / %q", a.save.RelayURL, a.save.RelayHostKey, a.save.RelayToken)
	}
	if !strings.EqualFold(a.save.Fingerprint, srv.Fingerprint()) {
		t.Fatalf("saved fingerprint = %q, desktop has %q", a.save.Fingerprint, srv.Fingerprint())
	}
	waitFor(t, "sessions loaded through relay", func() bool { return a.status.Peek() == "" })

	// Next run: the state reloaded from disk prefills the relay route and
	// reconnects through the same relay without the form.
	b := newApp()
	b.loadState()
	if b.fRelayURL.Peek() != rts.URL || b.fRelayHostKey.Peek() != id.KeyHash || b.fRelayToken.Peek() != token {
		t.Fatalf("reloaded relay form = %q / %q / %q", b.fRelayURL.Peek(), b.fRelayHostKey.Peek(), b.fRelayToken.Peek())
	}
	if !b.connectSaved() {
		t.Fatal("connectSaved returned false after a relay pairing")
	}
	waitFor(t, "reconnect through relay", func() bool { return b.status.Peek() == "" })
}
