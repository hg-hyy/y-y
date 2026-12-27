package remote

import (
	"net/url"
	"strings"
	"testing"
)

// TestAdvertiseHostKeepsSpecificAddressAndMapsWildcard checks a pairing URL
// never carries 0.0.0.0/:: (the phone cannot dial them) and keeps a specific
// listen address as typed.
func TestAdvertiseHostKeepsSpecificAddressAndMapsWildcard(t *testing.T) {
	if got := AdvertiseHost("192.168.1.3:8765"); got != "192.168.1.3" {
		t.Fatalf("specific host = %q, want 192.168.1.3", got)
	}
	for _, listen := range []string{"0.0.0.0:8765", "[::]:8765", ":8765"} {
		got := AdvertiseHost(listen)
		if got == "" || got == "0.0.0.0" || got == "::" {
			t.Fatalf("wildcard %q advertised %q, want a dialable host", listen, got)
		}
	}
	if got := AdvertiseHost("127.0.0.1:8765"); got != "127.0.0.1" {
		t.Fatalf("loopback host = %q, want 127.0.0.1", got)
	}
}

// TestPairingURLUsesLANAddressForWildcardListen checks PairingInfo builds a
// URL the phone can reach when the server listens on all interfaces, and
// keeps the explicit host otherwise.
func TestPairingURLUsesLANAddressForWildcardListen(t *testing.T) {
	dir := t.TempDir()
	s, err := New(Options{
		Listen:      "0.0.0.0:8765",
		AutoCertDir: dir,
		DevicesPath: dir + "/devices.json",
		Host:        &fakeHost{},
	})
	if err != nil {
		t.Fatal(err)
	}
	code, _, raw := s.PairingInfo()
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatalf("pairing url %q: %v", raw, err)
	}
	if u.Hostname() == "0.0.0.0" || u.Hostname() == "" || u.Port() != "8765" {
		t.Fatalf("pairing url host = %q, want a LAN host on port 8765: %q", u.Hostname(), raw)
	}
	if u.Scheme != "https" || !strings.Contains(u.Fragment, "code="+code) {
		t.Fatalf("pairing url = %q, want https with code %s", raw, code)
	}

	explicit, err := New(Options{Listen: "192.168.1.9:8770", AutoCertDir: dir, DevicesPath: dir + "/d.json", Host: &fakeHost{}})
	if err != nil {
		t.Fatal(err)
	}
	_, _, raw = explicit.PairingInfo()
	if !strings.HasPrefix(raw, "https://192.168.1.9:8770/pair#code=") {
		t.Fatalf("explicit host pairing url = %q", raw)
	}
}

// TestPairingURLWithRelayKeepsLoopbackListen checks the relay path still works
// with a loopback listen: the URL keeps the loopback base and carries the
// relay plus host key.
func TestPairingURLWithRelayKeepsLoopbackListen(t *testing.T) {
	dir := t.TempDir()
	key := testRelayHostKey
	s, err := New(Options{
		Listen:       "127.0.0.1:8765",
		AutoCertDir:  dir,
		DevicesPath:  dir + "/devices.json",
		Host:         &fakeHost{},
		RelayURL:     "https://relay.example.com",
		RelayHostKey: key,
	})
	if err != nil {
		t.Fatal(err)
	}
	_, _, raw := s.PairingInfo()
	if !strings.Contains(raw, "127.0.0.1:8765/pair#") || !strings.Contains(raw, "relay=https%3A%2F%2Frelay.example.com") || !strings.Contains(raw, "host="+key) {
		t.Fatalf("relay pairing url = %q", raw)
	}
}
