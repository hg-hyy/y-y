package relayproto

import (
	"net/url"
	"testing"
)

func TestNormalizeURL(t *testing.T) {
	cases := []struct {
		in, want string
		bad      bool
	}{
		{"relay.example.com", "https://relay.example.com", false},
		{"https://relay.example.com/", "https://relay.example.com", false},
		{"http://127.0.0.1:8787/path", "http://127.0.0.1:8787", false},
		{"ws://127.0.0.1:8787", "http://127.0.0.1:8787", false},
		{"wss://relay.example.com", "https://relay.example.com", false},
		{"  https://relay.example.com  ", "https://relay.example.com", false},
		{"", "", true},
		{"ftp://relay.example.com", "", true},
		{"https://", "", true},
	}
	for _, c := range cases {
		got, err := NormalizeURL(c.in)
		if c.bad {
			if err == nil {
				t.Errorf("NormalizeURL(%q) = %q, want error", c.in, got)
			}
			continue
		}
		if err != nil || got != c.want {
			t.Errorf("NormalizeURL(%q) = %q, %v; want %q", c.in, got, err, c.want)
		}
	}
}

func TestWSURL(t *testing.T) {
	u, err := WSURL("https://relay.example.com", "/v1/dial", url.Values{"id": {"abc"}})
	if err != nil || u != "wss://relay.example.com/v1/dial?id=abc" {
		t.Fatalf("WSURL = %q, %v", u, err)
	}
	u, err = WSURL("http://127.0.0.1:8787/", "/v1/host", url.Values{"id": {"x"}})
	if err != nil || u != "ws://127.0.0.1:8787/v1/host?id=x" {
		t.Fatalf("WSURL = %q, %v", u, err)
	}
	if _, err := WSURL("ftp://x", "/v1/host", nil); err == nil {
		t.Fatal("bad scheme accepted")
	}
}
