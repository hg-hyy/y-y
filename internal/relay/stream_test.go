package relay

import (
	"bytes"
	"context"
	"testing"
	"time"

	"github.com/coder/websocket"

	"yy/internal/relayproto"
)

func writeBinary(t *testing.T, c *websocket.Conn, data []byte) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := c.Write(ctx, websocket.MessageBinary, data); err != nil {
		t.Fatalf("write binary: %v", err)
	}
}

func readBinary(t *testing.T, c *websocket.Conn) []byte {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	typ, data, err := c.Read(ctx)
	if err != nil {
		t.Fatalf("read binary: %v", err)
	}
	if typ != websocket.MessageBinary {
		t.Fatalf("read message type %d, want binary", typ)
	}
	return data
}

// expectReadError waits for the connection to end and returns the error.
func expectReadError(t *testing.T, c *websocket.Conn) error {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	for {
		_, _, err := c.Read(ctx)
		if err != nil {
			return err
		}
	}
}

// openStream runs dial + incoming + attach + ready and returns both data
// connections.
func openStream(t *testing.T, base, keyHash string, host *websocket.Conn) (dialer, data *websocket.Conn) {
	t.Helper()
	dialer = dialPhone(t, base, keyHash, "")
	inc := recvMsg(t, host)
	if inc.Type != relayproto.TypeIncoming || inc.StreamID == "" || inc.Ticket == "" {
		t.Fatalf("want incoming, got %+v", inc)
	}
	data = attachHost(t, base, keyHash, inc.StreamID, inc.Ticket)
	for name, c := range map[string]*websocket.Conn{"dialer": dialer, "host data": data} {
		ready := recvMsg(t, c)
		if ready.Type != relayproto.TypeReady || ready.StreamID != inc.StreamID {
			t.Fatalf("%s: want ready %s, got %+v", name, inc.StreamID, ready)
		}
	}
	return dialer, data
}

func TestDialHostOffline(t *testing.T) {
	_, base := startRelay(t, Options{})
	_, keyHash := newHostKey(t)
	d := dialPhone(t, base, keyHash, "")
	expectError(t, d, relayproto.CodeHostOffline)

	// A target that does not match the query id is a bad request.
	d2 := dialWS(t, wsBase(base)+"/v1/dial?id="+keyHash)
	sendMsg(t, d2, relayproto.Message{Type: relayproto.TypeDial, V: 1, Target: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"})
	expectError(t, d2, relayproto.CodeBadRequest)
}

func TestDialAttachForwardsBinaryFrames(t *testing.T) {
	_, base := startRelay(t, Options{})
	priv, keyHash := newHostKey(t)
	host := registerHost(t, base, priv, keyHash, "")
	dialer, data := openStream(t, base, keyHash, host)

	// Phone to host.
	writeBinary(t, dialer, []byte("hello host"))
	if got := string(readBinary(t, data)); got != "hello host" {
		t.Fatalf("host got %q", got)
	}
	// Host to phone.
	writeBinary(t, data, []byte("hello phone"))
	if got := string(readBinary(t, dialer)); got != "hello phone" {
		t.Fatalf("phone got %q", got)
	}
	// A TLS-record-sized payload survives in one piece, in order.
	big := bytes.Repeat([]byte("0123456789abcdef"), 4096)
	writeBinary(t, dialer, big)
	if got := readBinary(t, data); !bytes.Equal(got, big) {
		t.Fatalf("big payload changed: got %d bytes", len(got))
	}
	writeBinary(t, data, big)
	if got := readBinary(t, dialer); !bytes.Equal(got, big) {
		t.Fatalf("big payload back changed: got %d bytes", len(got))
	}

	// Closing the phone ends the host side too.
	_ = dialer.Close(websocket.StatusNormalClosure, "bye")
	expectReadError(t, data)
}

func TestAttachRejectsBadOrReplayedTicket(t *testing.T) {
	_, base := startRelay(t, Options{})
	priv, keyHash := newHostKey(t)
	host := registerHost(t, base, priv, keyHash, "")

	// Wrong ticket.
	d := dialPhone(t, base, keyHash, "")
	inc := recvMsg(t, host)
	if inc.Type != relayproto.TypeIncoming {
		t.Fatalf("want incoming, got %+v", inc)
	}
	bad := attachHost(t, base, keyHash, inc.StreamID, inc.Ticket+"x")
	expectError(t, bad, relayproto.CodeInvalidTicket)

	// Unknown stream.
	unknown := attachHost(t, base, keyHash, "no-such-stream", inc.Ticket)
	expectError(t, unknown, relayproto.CodeInvalidTicket)

	// Wrong host key.
	_, otherKey := newHostKey(t)
	wrongKey := attachHost(t, base, otherKey, inc.StreamID, inc.Ticket)
	expectError(t, wrongKey, relayproto.CodeInvalidTicket)

	// The real ticket still works once.
	good := attachHost(t, base, keyHash, inc.StreamID, inc.Ticket)
	if ready := recvMsg(t, good); ready.Type != relayproto.TypeReady {
		t.Fatalf("want ready, got %+v", ready)
	}
	if ready := recvMsg(t, d); ready.Type != relayproto.TypeReady {
		t.Fatalf("dialer: want ready, got %+v", ready)
	}
	// Replaying the used ticket is refused.
	replay := attachHost(t, base, keyHash, inc.StreamID, inc.Ticket)
	expectError(t, replay, relayproto.CodeInvalidTicket)
}

func TestDialTimeoutWhenHostNeverAttaches(t *testing.T) {
	_, base := startRelay(t, Options{TicketTTL: 80 * time.Millisecond})
	priv, keyHash := newHostKey(t)
	host := registerHost(t, base, priv, keyHash, "")

	d := dialPhone(t, base, keyHash, "")
	if inc := recvMsg(t, host); inc.Type != relayproto.TypeIncoming {
		t.Fatalf("want incoming, got %+v", inc)
	}
	// The host never attaches: the dialer is told the host did not answer.
	expectError(t, d, relayproto.CodeTimeout)
	// The stream is released: the next dial reaches the host again.
	d2 := dialPhone(t, base, keyHash, "")
	if inc := recvMsg(t, host); inc.Type != relayproto.TypeIncoming {
		t.Fatalf("want second incoming, got %+v", inc)
	}
	_ = d2
}

func TestDialBusyQuota(t *testing.T) {
	_, base := startRelay(t, Options{TicketTTL: 120 * time.Millisecond, MaxStreamsPerHost: 1})
	priv, keyHash := newHostKey(t)
	host := registerHost(t, base, priv, keyHash, "")

	d1 := dialPhone(t, base, keyHash, "")
	if inc := recvMsg(t, host); inc.Type != relayproto.TypeIncoming {
		t.Fatalf("want incoming, got %+v", inc)
	}
	// One pending stream already fills the per-host quota.
	d2 := dialPhone(t, base, keyHash, "")
	expectError(t, d2, relayproto.CodeBusy)
	// The first dial times out and frees the slot.
	expectError(t, d1, relayproto.CodeTimeout)
	d3 := dialPhone(t, base, keyHash, "")
	if inc := recvMsg(t, host); inc.Type != relayproto.TypeIncoming {
		t.Fatalf("want incoming after release, got %+v", inc)
	}
	_ = d3
}

func TestHostDropFailsPendingDial(t *testing.T) {
	_, base := startRelay(t, Options{})
	priv, keyHash := newHostKey(t)
	host := registerHost(t, base, priv, keyHash, "")

	d := dialPhone(t, base, keyHash, "")
	if inc := recvMsg(t, host); inc.Type != relayproto.TypeIncoming {
		t.Fatalf("want incoming, got %+v", inc)
	}
	// The host control connection goes away before attaching.
	_ = host.CloseNow()
	expectError(t, d, relayproto.CodeTimeout)
}

func TestBinaryBeforeReadyEndsStream(t *testing.T) {
	_, base := startRelay(t, Options{})
	priv, keyHash := newHostKey(t)
	host := registerHost(t, base, priv, keyHash, "")

	d := dialPhone(t, base, keyHash, "")
	inc := recvMsg(t, host)
	if inc.Type != relayproto.TypeIncoming {
		t.Fatalf("want incoming, got %+v", inc)
	}
	// Sending data before the host attached is a protocol violation: the
	// stream ends and the ticket no longer works.
	writeBinary(t, d, []byte("too early"))
	expectReadError(t, d)
	late := attachHost(t, base, keyHash, inc.StreamID, inc.Ticket)
	expectError(t, late, relayproto.CodeInvalidTicket)
}
