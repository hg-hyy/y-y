package app

import (
	"strings"
	"time"
)

// remoteConfig is the remote-control setting: off by default; a non-loopback
// listen address needs a certificate or the auto-generated self-signed one.
type remoteConfig struct {
	Enabled *bool `json:"enabled,omitempty"`
	// Listen is host:port; empty means 127.0.0.1:8765.
	Listen string `json:"listen,omitempty"`
	// Workspace is the one folder remote chats and tools are limited to;
	// empty means the default workspace (~/.yy/workspace).
	Workspace string `json:"workspace,omitempty"`
	// TLSCert and TLSKey are optional PEM files; empty means a self-signed
	// certificate generated under ~/.yy/remote for a non-loopback address.
	TLSCert string `json:"tls_cert,omitempty"`
	TLSKey  string `json:"tls_key,omitempty"`
	// ApprovalTimeoutSeconds bounds a remote approval (60-900, default 300);
	// 0 waits until someone answers. Unset means 300.
	ApprovalTimeoutSeconds *int `json:"approval_timeout_seconds,omitempty"`
	// KeepAwake stops the system from sleeping while a remote connection or
	// turn is active; unset means on.
	KeepAwake *bool `json:"keep_awake,omitempty"`
	// RelayURL is yy's blind relay (https://relay.example.com). When set,
	// the remote server also listens over TLS on loopback and advertises
	// the relay in its pairing URL, and the desktop keeps a relay host
	// connection so phones outside this network can reach it.
	RelayURL string `json:"relay_url,omitempty"`
	// RelayToken is the relay's shared RELAY_TOKEN, when it has one. It is
	// kept sealed in auth.json, never in config.json (save strips it).
	RelayToken string `json:"relay_token,omitempty"`
}

func (r remoteConfig) enabled() bool { return r.Enabled != nil && *r.Enabled }

func (r remoteConfig) listen() string {
	if v := strings.TrimSpace(r.Listen); v != "" {
		return v
	}
	return "127.0.0.1:8765"
}

func (r remoteConfig) workspace() string { return strings.TrimSpace(r.Workspace) }

func (r remoteConfig) relayURL() string { return strings.TrimSpace(r.RelayURL) }

func (r remoteConfig) relayToken() string { return strings.TrimSpace(r.RelayToken) }

func (r remoteConfig) keepAwake() bool { return r.KeepAwake == nil || *r.KeepAwake }

// approvalTimeout is how long a remote approval or question waits; 0 waits
// until someone answers.
func (r remoteConfig) approvalTimeout() time.Duration {
	if r.ApprovalTimeoutSeconds == nil {
		return 300 * time.Second
	}
	s := *r.ApprovalTimeoutSeconds
	if s <= 0 {
		return 0
	}
	if s > 900 {
		s = 900
	}
	return time.Duration(s) * time.Second
}
