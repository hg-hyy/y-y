package remoteclient

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// errorText pulls the desktop's {"error": "..."} message out of a failed
// answer, falling back to the HTTP status.
func errorText(data []byte, status int) string {
	var out struct {
		Error string `json:"error"`
	}
	if json.Unmarshal(data, &out) == nil && out.Error != "" {
		return out.Error
	}
	return fmt.Sprintf("desktop answered HTTP %d", status)
}

// pairError maps a failed /pair answer to the reason the phone can act on:
// an expired or used code, a lockout after wrong codes, a pairing already in
// progress, else the desktop's own message.
func pairError(status int, data []byte) error {
	msg := errorText(data, status)
	low := strings.ToLower(msg)
	switch {
	case status == http.StatusTooManyRequests:
		return fmt.Errorf("%w (%s)", ErrPairLocked, msg)
	case status == http.StatusConflict && !strings.Contains(low, "device"):
		return fmt.Errorf("%w (%s)", ErrPairBusy, msg)
	case status == http.StatusForbidden && strings.Contains(low, "wrong"):
		return fmt.Errorf("%w (%s)", ErrPairBadCode, msg)
	case status == http.StatusForbidden:
		return fmt.Errorf("%w (%s)", ErrPairExpired, msg)
	}
	return errors.New(msg)
}

// friendlyNetErr adds a hint to connection failures the phone commonly
// meets: not on the same network, the desktop not listening, the firewall
// blocking the port, or the relay route being down.
func friendlyNetErr(err error) error {
	if err == nil {
		return nil
	}
	msg := err.Error()
	low := strings.ToLower(msg)
	if strings.Contains(low, "relay") {
		return fmt.Errorf("%w (check the relay address, that the desktop is online and connected to the relay, and that the relay token matches)", err)
	}
	for _, key := range []string{"connection refused", "actively refused", "no route to host", "network is unreachable", "i/o timeout", "deadline exceeded", "no such host"} {
		if strings.Contains(low, key) {
			return fmt.Errorf("%w (check that the phone and the desktop are on the same Wi-Fi or hotspot, remote access is on, and the desktop firewall allows the port)", err)
		}
	}
	return err
}

// authRT adds the device headers to every request to the desktop: the
// bearer token, the device id, the current unix time and a fresh nonce.
type authRT struct {
	c          *Client
	base       http.RoundTripper
	dev, token string
}

func randomHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func (t *authRT) RoundTrip(r *http.Request) (*http.Response, error) {
	r2 := r.Clone(r.Context())
	r2.Header.Set("Authorization", "Bearer "+t.token)
	r2.Header.Set("X-YY-Device", t.dev)
	r2.Header.Set("X-YY-Time", fmt.Sprintf("%d", time.Now().Unix()))
	r2.Header.Set("X-YY-Nonce", randomHex(16))
	res, err := t.base.RoundTrip(r2)
	if res != nil {
		t.c.lastSt.Store(int32(res.StatusCode))
	}
	return res, err
}
