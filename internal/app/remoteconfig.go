package app

import (
	"strings"
	"time"
)

// defaultRemoteListen is what the remote server binds when the listen field
// is empty: every interface on the default port, so a phone on the same
// network can reach it. Remote access itself stays off by default; a fresh
// config only listens after the person turns it on. A loopback address is
// still allowed when typed on purpose (this computer only, or through the
// relay). The port is 8788, clear of the common 8765 dev/demo server port
// (a walkthrough on 8765 cannot collide with yy's own listener again).
const defaultRemoteListen = "0.0.0.0:8788"

// legacyRemoteListen is the loopback default older versions filled in and
// saved; loadConfig treats it as unset so the pairing QR stops pointing the
// phone at its own loopback.
const legacyRemoteListen = "127.0.0.1:8765"

// legacyDefaultRemoteListen is the all-interfaces default earlier versions
// saved into config.json when the remote card was saved. It clears to unset
// so those configs move to the current default port.
const legacyDefaultRemoteListen = "0.0.0.0:8765"

// migrateRemoteListen clears the old listen addresses saved by older
// versions: the 127.0.0.1:8765 loopback default (a pairing QR built from it
// sent the phone to its own loopback) and the 0.0.0.0:8765 all-interfaces
// default (it moved to port 8788). A loopback or other address picked on
// purpose on another port is left alone. It reports whether config.json has
// to be rewritten.
func migrateRemoteListen(cfg *config, rewrite bool) bool {
	switch strings.TrimSpace(cfg.Remote.Listen) {
	case legacyRemoteListen, legacyDefaultRemoteListen:
		cfg.Remote.Listen = ""
		return true
	}
	return rewrite
}

// remoteConfig is the remote-control setting: off by default; a non-loopback
// listen address needs a certificate or the auto-generated self-signed one.
type remoteConfig struct {
	Enabled *bool `json:"enabled,omitempty"`
	// Listen is host:port; empty means 0.0.0.0:8788.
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
	return defaultRemoteListen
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
