package relaytunnel

import (
	"context"
	"net/http/httptest"
	"testing"
	"time"

	"yy/internal/relay"
)

func TestPhoneRefusalsAreTyped(t *testing.T) {
	s := relay.New(relay.Options{Token: "tok"})
	ts := httptest.NewServer(s.Handler())
	t.Cleanup(ts.Close)

	// A host that never registered is offline.
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_, err := Phone(ctx, ts.URL, "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", "tok")
	if ErrorCode(err) != "host-offline" {
		t.Fatalf("offline dial error = %v (code %q)", err, ErrorCode(err))
	}
	// A wrong relay token is refused.
	_, err = Phone(ctx, ts.URL, "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", "bad")
	if ErrorCode(err) != "unauthorized" {
		t.Fatalf("bad token error = %v (code %q)", err, ErrorCode(err))
	}
	// A bad host key is rejected before any connection.
	_, err = Phone(ctx, ts.URL, "short", "tok")
	if err == nil || ErrorCode(err) != "" {
		t.Fatalf("short key error = %v", err)
	}
	// An unreachable relay is wrapped, not typed.
	_, err = Phone(ctx, "http://127.0.0.1:1", "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", "tok")
	if err == nil || ErrorCode(err) != "" {
		t.Fatalf("unreachable relay error = %v", err)
	}
}
