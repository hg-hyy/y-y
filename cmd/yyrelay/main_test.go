package main

import (
	"os"
	"testing"
)

// TestRunRejectsBadFlags checks the argument-validation branches of run
// before it ever listens: help exits 0, bad flags, extra arguments, an
// unmatched TLS pair and non-positive limits exit 2.
func TestRunRejectsBadFlags(t *testing.T) {
	cases := []struct {
		name string
		args []string
		want int
	}{
		{"help", []string{"-h"}, 0},
		{"unknown flag", []string{"-bogus"}, 2},
		{"extra argument", []string{"extra"}, 2},
		{"cert without key", []string{"-tls-cert", "cert.pem"}, 2},
		{"key without cert", []string{"-tls-key", "key.pem"}, 2},
		{"zero heartbeat", []string{"-heartbeat", "0"}, 2},
		{"zero ticket ttl", []string{"-ticket-ttl", "0"}, 2},
		{"zero per-host limit", []string{"-max-streams-per-host", "0"}, 2},
		{"zero stream limit", []string{"-max-streams", "0"}, 2},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := run(tc.args); got != tc.want {
				t.Errorf("run(%v) = %d, want %d", tc.args, got, tc.want)
			}
		})
	}
}

// TestRunListenFailure checks an unusable listen address exits 1 rather than
// hanging in the serve loop.
func TestRunListenFailure(t *testing.T) {
	if got := run([]string{"-listen", "127.0.0.1:99999", "-quiet"}); got != 1 {
		t.Errorf("run with an invalid listen address = %d, want 1", got)
	}
}

// TestRunBadTLSPairFile checks a cert/key pair that cannot be loaded exits 1
// and closes the listener.
func TestRunBadTLSPairFile(t *testing.T) {
	dir := t.TempDir()
	cert := dir + string(os.PathSeparator) + "missing-cert.pem"
	key := dir + string(os.PathSeparator) + "missing-key.pem"
	if got := run([]string{"-listen", "127.0.0.1:0", "-tls-cert", cert, "-tls-key", key, "-quiet"}); got != 1 {
		t.Errorf("run with missing TLS files = %d, want 1", got)
	}
}

// TestIsLoopback checks which listen addresses count as loopback.
func TestIsLoopback(t *testing.T) {
	cases := map[string]bool{
		"127.0.0.1:8787": true,
		"localhost:8787": true,
		"[::1]:8787":     true,
		"0.0.0.0:8787":   false,
		":8787":          false,
		"not-an-address": false,
	}
	for in, want := range cases {
		if got := isLoopback(in); got != want {
			t.Errorf("isLoopback(%q) = %v, want %v", in, got, want)
		}
	}
}
