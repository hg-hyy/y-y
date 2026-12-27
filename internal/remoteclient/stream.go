package remoteclient

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// StreamItem is one item read from the desktop's /events stream: an Event,
// or Reset when the desktop's event buffer no longer holds everything
// after the cursor (reload the chat from yy_read_session before applying
// what follows).
type StreamItem struct {
	Event Event
	Reset bool
}

// streamIdle is how long a stream may stay silent before it is dropped:
// the desktop sends a heartbeat comment every 20 s. A variable so tests can
// shorten it.
var streamIdle = 45 * time.Second

// ErrStreamIdle reports that an event stream went silent past the
// heartbeat and was closed so the caller can reconnect.
var ErrStreamIdle = errors.New("event stream timed out")

// Events follows a turn's or a chat's events over the desktop's /events
// server-sent stream, calling fn for each item until ctx ends, the stream
// ends, or fn returns false. A turnID stream replays that turn after since;
// a chat stream (turnID empty, sessionID set) replays its running turn and
// then follows the chat. It returns nil when the desktop closes the stream,
// ErrUnauthorized when the device was revoked, ErrStreamIdle when the
// stream went silent, and the read error otherwise; callers reconnect with
// the last sequence number they saw.
func (c *Client) Events(ctx context.Context, turnID, sessionID string, since int, fn func(StreamItem) bool) error {
	q := url.Values{}
	if turnID != "" {
		q.Set("turn", turnID)
	}
	if sessionID != "" {
		q.Set("session", sessionID)
	}
	if since > 0 {
		q.Set("since", strconv.Itoa(since))
	}
	target := c.base + "/events"
	if enc := q.Encode(); enc != "" {
		target += "?" + enc
	}
	c.mu.Lock()
	dev, tok := c.devID, c.token
	c.mu.Unlock()
	if tok == "" || dev == "" {
		return ErrNotPaired
	}
	rctx, cancel := context.WithCancel(ctx)
	defer cancel()
	req, err := http.NewRequestWithContext(rctx, http.MethodGet, target, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "text/event-stream")
	hc := &http.Client{Transport: &authRT{c: c, base: c.roundTripper(), dev: dev, token: tok}}
	res, err := hc.Do(req)
	if err != nil {
		return friendlyNetErr(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		data, _ := io.ReadAll(io.LimitReader(res.Body, 4<<10))
		switch res.StatusCode {
		case http.StatusUnauthorized:
			return ErrUnauthorized
		case http.StatusForbidden:
			return errors.New("this device is not allowed to follow chats: " + errorText(data, res.StatusCode))
		default:
			return fmt.Errorf("event stream: %s", errorText(data, res.StatusCode))
		}
	}
	// A silent stream is dropped so a dead connection reconnects.
	idle := time.AfterFunc(streamIdle, cancel)
	defer idle.Stop()
	rd := bufio.NewReaderSize(res.Body, 64<<10)
	var name string
	var data strings.Builder
	for {
		line, rerr := rd.ReadString('\n')
		if rerr != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if rctx.Err() != nil {
				return ErrStreamIdle
			}
			if errors.Is(rerr, io.EOF) {
				return nil
			}
			return friendlyNetErr(rerr)
		}
		idle.Reset(streamIdle)
		line = strings.TrimRight(line, "\r\n")
		switch {
		case line == "":
			if data.Len() == 0 {
				name = ""
				continue
			}
			payload := data.String()
			data.Reset()
			evName := name
			name = ""
			if evName == "reset" {
				if !fn(StreamItem{Reset: true}) {
					return nil
				}
				continue
			}
			var ev Event
			if json.Unmarshal([]byte(payload), &ev) != nil {
				continue
			}
			if ev.Type == "" {
				ev.Type = evName
			}
			if !fn(StreamItem{Event: ev}) {
				return nil
			}
		case strings.HasPrefix(line, ":"):
			// comment, including the desktop's heartbeat
		case strings.HasPrefix(line, "event:"):
			name = strings.TrimSpace(strings.TrimPrefix(line, "event:"))
		case strings.HasPrefix(line, "data:"):
			if data.Len() > 0 {
				data.WriteByte('\n')
			}
			data.WriteString(strings.TrimPrefix(strings.TrimPrefix(line, "data:"), " "))
		case strings.HasPrefix(line, "id:"):
			// the sequence number travels inside the event JSON
		}
	}
}

// roundTripper is the transport under every client request: the pinned TLS
// transport, or the override HTTP client's.
func (c *Client) roundTripper() http.RoundTripper {
	if c.tr != nil {
		return c.tr
	}
	if c.http != nil && c.http.Transport != nil {
		return c.http.Transport
	}
	return http.DefaultTransport
}
