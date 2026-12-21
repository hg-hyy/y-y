// Package relaytunnel opens the data end of a yy-relay/1 stream and hands
// back a net.Conn: the phone side dials the desktop's key hash and waits
// for ready, the desktop host attaches with the one-time ticket its control
// connection was handed. The relay only forwards binary frames; yy's TLS
// session, certificate pinning and device tokens run end to end inside the
// tunnel, so the relay never sees plaintext.
package relaytunnel

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strings"
	"time"

	"github.com/coder/websocket"

	"yy/internal/relayproto"
)

const (
	// dialTimeout bounds the WebSocket dial itself.
	dialTimeout = 15 * time.Second
	// controlWriteTimeout bounds writing the dial or attach frame.
	controlWriteTimeout = 5 * time.Second
)

// RelayError is a refusal the relay explained with an error frame (or a
// close code carrying the same class).
type RelayError struct {
	Code    string
	Message string
}

// Error renders the refusal in words a person can act on.
func (e *RelayError) Error() string {
	switch e.Code {
	case relayproto.CodeHostOffline:
		return "the desktop is not connected to the relay (check that yy is running there and relay access is on)"
	case relayproto.CodeBusy:
		return "the relay is busy (too many open streams), try again shortly"
	case relayproto.CodeTimeout:
		return "the desktop did not answer through the relay in time"
	case relayproto.CodeReplaced:
		return "another connection replaced this one"
	case relayproto.CodeUnauthorized, relayproto.CodeAuthFailed, relayproto.CodeInvalidTicket:
		if e.Message != "" {
			return "the relay refused the connection: " + e.Message
		}
		return "the relay refused the connection (check the relay token and the host key)"
	default:
		if e.Message != "" {
			return "relay error: " + e.Message
		}
		return "relay error: " + e.Code
	}
}

// ErrorCode returns the relay error code carried by err, or "" when err is
// not a relay refusal.
func ErrorCode(err error) string {
	var re *RelayError
	if errors.As(err, &re) {
		return re.Code
	}
	return ""
}

// Phone dials a desktop through the relay: it sends dial for the host key,
// waits for ready and returns a net.Conn carrying binary frames. The
// caller's ctx bounds the wait for ready only; cancelling it later does not
// close the returned connection.
func Phone(ctx context.Context, relayURL, hostKey, token string) (net.Conn, error) {
	return open(ctx, relayURL, "/v1/dial", hostKey, relayproto.Message{
		Type: relayproto.TypeDial, V: relayproto.Version, Target: hostKey, Auth: token,
	})
}

// Attach claims a pending stream on the desktop side with the one-time
// ticket from the incoming control frame, waits for ready and returns a
// net.Conn carrying binary frames.
func Attach(ctx context.Context, relayURL, hostKey, streamID, ticket string) (net.Conn, error) {
	if strings.TrimSpace(streamID) == "" || strings.TrimSpace(ticket) == "" {
		return nil, errors.New("relay: missing stream id or ticket")
	}
	return open(ctx, relayURL, "/v1/attach", hostKey, relayproto.Message{
		Type: relayproto.TypeAttach, V: relayproto.Version, StreamID: streamID, Ticket: ticket,
	})
}

// open dials one relay data endpoint, sends the first control frame and
// waits for ready or an error frame.
func open(ctx context.Context, relayURL, path, hostKey string, first relayproto.Message) (net.Conn, error) {
	if !relayproto.ValidKeyHash(hostKey) {
		return nil, errors.New("relay: the host key must be 43 URL-safe characters")
	}
	u, err := relayproto.WSURL(relayURL, path, url.Values{"id": {hostKey}})
	if err != nil {
		return nil, err
	}
	dctx, cancel := context.WithTimeout(ctx, dialTimeout)
	defer cancel()
	c, _, err := websocket.Dial(dctx, u, nil)
	if err != nil {
		return nil, fmt.Errorf("relay unreachable: %w", err)
	}
	c.SetReadLimit(relayproto.MaxFrame)
	data, err := relayproto.Encode(first)
	if err != nil {
		c.CloseNow()
		return nil, err
	}
	wctx, wcancel := context.WithTimeout(dctx, controlWriteTimeout)
	err = c.Write(wctx, websocket.MessageText, data)
	wcancel()
	if err != nil {
		c.CloseNow()
		return nil, fmt.Errorf("relay: %w", err)
	}
	for {
		typ, data, err := c.Read(ctx)
		if err != nil {
			c.CloseNow()
			return nil, readErr(err)
		}
		if typ != websocket.MessageText {
			c.CloseNow()
			return nil, errors.New("relay: data arrived before the stream was ready")
		}
		m, err := relayproto.Decode(data)
		if err != nil {
			c.CloseNow()
			return nil, err
		}
		switch m.Type {
		case relayproto.TypeReady:
			nc := websocket.NetConn(context.Background(), c, websocket.MessageBinary)
			// NetConn disables the read limit; put the relay's bound back so
			// a peer cannot make this end buffer without bound.
			c.SetReadLimit(relayproto.MaxFrame)
			return nc, nil
		case relayproto.TypeError:
			c.CloseNow()
			return nil, &RelayError{Code: m.Code, Message: m.Message}
		}
	}
}

// readErr turns a WebSocket close carrying one of the relay's application
// codes into a RelayError, and leaves other errors wrapped.
func readErr(err error) error {
	if st := websocket.CloseStatus(err); st >= 4000 && st < 5000 {
		code := relayproto.CodeFromClose(relayproto.CloseCode(st))
		if code != "" {
			return &RelayError{Code: code, Message: fmt.Sprintf("relay closed the stream (%d)", st)}
		}
	}
	return fmt.Errorf("relay: %w", err)
}
