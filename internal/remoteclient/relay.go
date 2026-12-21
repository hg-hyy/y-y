package remoteclient

import (
	"context"
	"fmt"
	"net"
	"time"

	"yy/internal/relaytunnel"
)

const (
	// directProbeTimeout is how long a new connection tries the desktop's
	// own address before falling back to the relay: at home on the same
	// Wi-Fi the direct path wins in milliseconds, and away from home the
	// probe fails or times out quickly.
	directProbeTimeout = 800 * time.Millisecond
	// relayDialTimeout bounds waiting for the desktop to answer through the
	// relay (the relay's ticket TTL is 20 s).
	relayDialTimeout = 25 * time.Second
)

// relayInfo returns the relay route, if one is configured. It takes relayMu
// rather than mu: the HTTP transport calls it from dialContext while
// session holds mu.
func (c *Client) relayInfo() (relayURL, hostKey, token string) {
	c.relayMu.Lock()
	defer c.relayMu.Unlock()
	return c.relayURL, c.hostKey, c.relayToken
}

// dialContext opens the TCP connection the HTTP transport runs on. With no
// relay configured it is a plain dial. With one, it tries the direct
// address briefly and then dials the desktop through the relay, so the same
// saved pairing works at home and away. The TLS session (with its
// fingerprint pin) then runs end to end over whichever path won.
func (c *Client) dialContext(ctx context.Context, network, addr string) (net.Conn, error) {
	relayURL, hostKey, token := c.relayInfo()
	if relayURL == "" || hostKey == "" {
		var d net.Dialer
		return d.DialContext(ctx, network, addr)
	}
	dctx, cancel := context.WithTimeout(ctx, directProbeTimeout)
	conn, derr := (&net.Dialer{}).DialContext(dctx, network, addr)
	cancel()
	if derr == nil {
		return conn, nil
	}
	if ctx.Err() != nil {
		return nil, derr
	}
	rctx, rcancel := context.WithTimeout(ctx, relayDialTimeout)
	defer rcancel()
	tun, rerr := relaytunnel.Phone(rctx, relayURL, hostKey, token)
	if rerr != nil {
		return nil, fmt.Errorf("relay route failed: %w", rerr)
	}
	return tun, nil
}
