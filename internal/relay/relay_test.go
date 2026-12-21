package relay

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"yy/internal/relayproto"
)

// startRelay runs a relay on an ephemeral httptest server.
func startRelay(t *testing.T, opts Options) (*Server, string) {
	t.Helper()
	if opts.Now == nil {
		opts.Now = time.Now
	}
	s := New(opts)
	ts := httptest.NewServer(s.Handler())
	t.Cleanup(ts.Close)
	return s, ts.URL
}

func wsBase(httpURL string) string {
	return "ws" + strings.TrimPrefix(httpURL, "http")
}

// newHostKey makes a host identity and its key hash.
func newHostKey(t *testing.T) (ed25519.PrivateKey, string) {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return priv, relayproto.KeyHash(pub)
}

// dialWS opens a WebSocket to the relay and closes it when the test ends.
func dialWS(t *testing.T, u string) *websocket.Conn {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	c, _, err := websocket.Dial(ctx, u, nil)
	if err != nil {
		t.Fatalf("dial %s: %v", u, err)
	}
	c.SetReadLimit(readLimit)
	t.Cleanup(func() { _ = c.CloseNow() })
	return c
}

func sendMsg(t *testing.T, c *websocket.Conn, m relayproto.Message) {
	t.Helper()
	data, err := relayproto.Encode(m)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := c.Write(ctx, websocket.MessageText, data); err != nil {
		t.Fatalf("write %s: %v", m.Type, err)
	}
}

func recvMsg(t *testing.T, c *websocket.Conn) relayproto.Message {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	typ, data, err := c.Read(ctx)
	if err != nil {
		t.Fatalf("read control frame: %v", err)
	}
	if typ != websocket.MessageText {
		t.Fatalf("read message type %d, want text", typ)
	}
	m, err := relayproto.Decode(data)
	if err != nil {
		t.Fatalf("decode control frame: %v", err)
	}
	return m
}

// expectError reads an error frame with the given code and then the close
// frame carrying the matching close code.
func expectError(t *testing.T, c *websocket.Conn, code string) {
	t.Helper()
	m := recvMsg(t, c)
	if m.Type != relayproto.TypeError || m.Code != code {
		t.Fatalf("got frame %+v, want error %q", m, code)
	}
	expectClose(t, c, relayproto.CodeFor(code))
}

// expectClose reads until the connection ends and checks the close code.
func expectClose(t *testing.T, c *websocket.Conn, want relayproto.CloseCode) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	for {
		_, _, err := c.Read(ctx)
		if err == nil {
			continue
		}
		if got := websocket.CloseStatus(err); got != websocket.StatusCode(want) {
			t.Fatalf("close code %d (%v), want %d", got, err, want)
		}
		return
	}
}

// registerHost runs the full register/challenge/prove handshake and returns
// the control connection.
func registerHost(t *testing.T, base string, priv ed25519.PrivateKey, keyHash, token string) *websocket.Conn {
	t.Helper()
	c := dialWS(t, wsBase(base)+"/v1/host?id="+keyHash)
	sendMsg(t, c, relayproto.Message{
		Type: relayproto.TypeRegister, V: 1,
		PublicKey: relayproto.EncodeKey(priv.Public().(ed25519.PublicKey)), Auth: token,
	})
	ch := recvMsg(t, c)
	if ch.Type != relayproto.TypeChallenge || ch.Nonce == "" {
		t.Fatalf("want challenge, got %+v", ch)
	}
	sendMsg(t, c, relayproto.Message{Type: relayproto.TypeProve, Proof: relayproto.SignProof(priv, ch.Nonce)})
	reg := recvMsg(t, c)
	if reg.Type != relayproto.TypeRegistered || reg.V != 1 || reg.HeartbeatMS <= 0 {
		t.Fatalf("want registered, got %+v", reg)
	}
	return c
}

// dialPhone opens a dial connection and sends dial, stopping before ready.
func dialPhone(t *testing.T, base, keyHash, token string) *websocket.Conn {
	t.Helper()
	c := dialWS(t, wsBase(base)+"/v1/dial?id="+keyHash)
	sendMsg(t, c, relayproto.Message{Type: relayproto.TypeDial, V: 1, Target: keyHash, Auth: token})
	return c
}

// attachHost opens an attach connection and sends attach, stopping before
// ready.
func attachHost(t *testing.T, base, keyHash, streamID, ticket string) *websocket.Conn {
	t.Helper()
	c := dialWS(t, wsBase(base)+"/v1/attach?id="+keyHash)
	sendMsg(t, c, relayproto.Message{Type: relayproto.TypeAttach, V: 1, StreamID: streamID, Ticket: ticket})
	return c
}

func TestHealthz(t *testing.T) {
	_, base := startRelay(t, Options{})
	res, err := http.Get(base + "/healthz")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var out struct {
		OK       bool   `json:"ok"`
		Protocol string `json:"protocol"`
	}
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	if !out.OK || out.Protocol != relayproto.Protocol {
		t.Fatalf("healthz = %+v", out)
	}
	if res.Header.Get("Cache-Control") != "no-store" {
		t.Errorf("cache-control = %q, want no-store", res.Header.Get("Cache-Control"))
	}
}

func TestHostRegistrationRejectsBadClaims(t *testing.T) {
	_, base := startRelay(t, Options{})
	priv, keyHash := newHostKey(t)
	pub := priv.Public().(ed25519.PublicKey)

	// A public key that does not hash to the claimed id.
	otherPub, _, _ := ed25519.GenerateKey(rand.Reader)
	c := dialWS(t, wsBase(base)+"/v1/host?id="+keyHash)
	sendMsg(t, c, relayproto.Message{Type: relayproto.TypeRegister, V: 1, PublicKey: relayproto.EncodeKey(otherPub)})
	expectError(t, c, relayproto.CodeUnauthorized)

	// A bad proof is refused with auth-failed.
	c2 := dialWS(t, wsBase(base)+"/v1/host?id="+keyHash)
	sendMsg(t, c2, relayproto.Message{Type: relayproto.TypeRegister, V: 1, PublicKey: relayproto.EncodeKey(pub)})
	ch := recvMsg(t, c2)
	if ch.Type != relayproto.TypeChallenge {
		t.Fatalf("want challenge, got %+v", ch)
	}
	sendMsg(t, c2, relayproto.Message{Type: relayproto.TypeProve, Proof: relayproto.SignProof(priv, "wrong-nonce")})
	expectError(t, c2, relayproto.CodeAuthFailed)

	// A bad version is a bad request.
	c3 := dialWS(t, wsBase(base)+"/v1/host?id="+keyHash)
	sendMsg(t, c3, relayproto.Message{Type: relayproto.TypeRegister, V: 2, PublicKey: relayproto.EncodeKey(pub)})
	expectError(t, c3, relayproto.CodeBadRequest)

	// A malformed key hash never upgrades.
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_, resp, err := websocket.Dial(ctx, wsBase(base)+"/v1/host?id=short", nil)
	if err == nil || resp == nil || resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("short key hash: err=%v resp=%v", err, resp)
	}
}

func TestRelayTokenRequired(t *testing.T) {
	_, base := startRelay(t, Options{Token: "s3cret"})
	priv, keyHash := newHostKey(t)
	pub := priv.Public().(ed25519.PublicKey)

	c := dialWS(t, wsBase(base)+"/v1/host?id="+keyHash)
	sendMsg(t, c, relayproto.Message{Type: relayproto.TypeRegister, V: 1, PublicKey: relayproto.EncodeKey(pub)})
	expectError(t, c, relayproto.CodeUnauthorized)

	host := registerHost(t, base, priv, keyHash, "s3cret")
	defer host.CloseNow()

	// Dialing without the token is refused.
	d := dialPhone(t, base, keyHash, "")
	expectError(t, d, relayproto.CodeUnauthorized)

	// With the token the dial reaches the host.
	d2 := dialPhone(t, base, keyHash, "s3cret")
	inc := recvMsg(t, host)
	if inc.Type != relayproto.TypeIncoming || inc.StreamID == "" || inc.Ticket == "" {
		t.Fatalf("want incoming, got %+v", inc)
	}
	_ = d2
}

func TestReplacedHostIsClosedWithReplaced(t *testing.T) {
	_, base := startRelay(t, Options{})
	priv, keyHash := newHostKey(t)

	first := registerHost(t, base, priv, keyHash, "")
	second := registerHost(t, base, priv, keyHash, "")
	defer second.CloseNow()
	// The older control connection is told it was replaced.
	expectClose(t, first, relayproto.CloseReplaced)

	// The new connection is the one that receives incoming tickets.
	d := dialPhone(t, base, keyHash, "")
	inc := recvMsg(t, second)
	if inc.Type != relayproto.TypeIncoming {
		t.Fatalf("want incoming on the new host, got %+v", inc)
	}
	_ = d
}

func TestHostHeartbeatPingPongAndTimeout(t *testing.T) {
	_, base := startRelay(t, Options{Heartbeat: 80 * time.Millisecond})
	priv, keyHash := newHostKey(t)
	c := registerHost(t, base, priv, keyHash, "")
	// The first registered frame may be followed by a ping right away.
	// Answer pings with pongs for a few intervals; the connection stays up.
	deadline := time.Now().Add(300 * time.Millisecond)
	for time.Now().Before(deadline) {
		m := recvMsg(t, c)
		if m.Type == relayproto.TypePing {
			sendMsg(t, c, relayproto.Message{Type: relayproto.TypePong, T: m.T})
		}
	}
	// A host-initiated ping is answered with a pong carrying its timestamp.
	sendMsg(t, c, relayproto.Message{Type: relayproto.TypePing, T: 12345})
	got := recvMsg(t, c)
	if got.Type != relayproto.TypePong || got.T != 12345 {
		t.Fatalf("want pong 12345, got %+v", got)
	}
	// Now stay silent: two missed intervals close the connection.
	expectClose(t, c, relayproto.CloseTimeout)
}

func TestHostPingGetsPong(t *testing.T) {
	_, base := startRelay(t, Options{Heartbeat: time.Hour})
	priv, keyHash := newHostKey(t)
	c := registerHost(t, base, priv, keyHash, "")
	sendMsg(t, c, relayproto.Message{Type: relayproto.TypePing, T: 99})
	got := recvMsg(t, c)
	if got.Type != relayproto.TypePong || got.T != 99 {
		t.Fatalf("want pong 99, got %+v", got)
	}
}
