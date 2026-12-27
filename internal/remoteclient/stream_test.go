package remoteclient

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"yy/internal/remote"
)

func pairTestClient(t *testing.T, s *remote.Server) *Client {
	t.Helper()
	c, err := New(Options{BaseURL: "http://" + s.Listening()})
	if err != nil {
		t.Fatal(err)
	}
	code, _, _ := s.PairingInfo()
	if _, err := c.Pair(context.Background(), code, "Pixel", "android"); err != nil {
		t.Fatalf("Pair: %v", err)
	}
	return c
}

func TestEventsStreamTurnAndCursor(t *testing.T) {
	s, _ := startServer(t, nil)
	c := pairTestClient(t, s)
	ctx := context.Background()
	res, err := c.Ask(ctx, "hello desktop", "", "msg-stream-1")
	if err != nil {
		t.Fatalf("Ask: %v", err)
	}
	var kinds []string
	var seqs []int
	err = c.Events(ctx, res.TurnID, "", 0, func(it StreamItem) bool {
		if it.Reset {
			t.Error("unexpected reset for a fresh turn")
			return false
		}
		ev := it.Event
		seqs = append(seqs, ev.Seq)
		kinds = append(kinds, ev.Type)
		if ev.Type == EventApprovalRequest {
			if err := c.Approve(ctx, ev.ApprovalID, true); err != nil {
				t.Errorf("Approve: %v", err)
			}
		}
		return ev.Type != EventTurnDone
	})
	if err != nil {
		t.Fatalf("Events: %v", err)
	}
	want := []string{EventUser, EventText, EventApprovalRequest, "approval_answer", EventText, EventTurnDone}
	if strings.Join(kinds, ",") != strings.Join(want, ",") {
		t.Fatalf("events = %v, want %v", kinds, want)
	}
	// Reconnecting with the cursor replays only what came after it.
	var after []string
	err = c.Events(ctx, res.TurnID, "", seqs[2], func(it StreamItem) bool {
		if it.Reset {
			t.Error("unexpected reset inside the retained window")
			return false
		}
		after = append(after, it.Event.Type)
		return it.Event.Type != EventTurnDone
	})
	if err != nil {
		t.Fatalf("Events since: %v", err)
	}
	if strings.Join(after, ",") != strings.Join(want[3:], ",") {
		t.Fatalf("events after cursor = %v, want %v", after, want[3:])
	}
}

func TestEventsStreamChatFollowsRunningTurn(t *testing.T) {
	s, h := startServer(t, nil)
	h.askFn = func(ctx context.Context, req remote.AskRequest, io remote.TurnIO) (remote.AskResult, error) {
		go func() {
			io.Publish(remote.Event{Type: remote.EventUser, Text: req.Prompt})
			io.Publish(remote.Event{Type: remote.EventText, Text: "working"})
			allow, _ := io.AskApproval(ctx, remote.ApprovalRequest{Tool: "yy_bash", Summary: "echo hi"})
			if allow {
				io.Publish(remote.Event{Type: remote.EventText, Text: "allowed"})
			}
			io.Publish(remote.Event{Type: remote.EventTurnDone})
		}()
		return remote.AskResult{SessionID: "s1"}, nil
	}
	c := pairTestClient(t, s)
	ctx := context.Background()
	res, err := c.Ask(ctx, "hello chat", "", "msg-stream-chat")
	if err != nil {
		t.Fatalf("Ask: %v", err)
	}
	var kinds []string
	err = c.Events(ctx, "", res.SessionID, 0, func(it StreamItem) bool {
		if it.Reset {
			t.Error("unexpected reset for a chat stream")
			return false
		}
		ev := it.Event
		kinds = append(kinds, ev.Type)
		if ev.Type == EventApprovalRequest {
			if err := c.Approve(ctx, ev.ApprovalID, true); err != nil {
				t.Errorf("Approve: %v", err)
			}
		}
		return ev.Type != EventTurnDone
	})
	if err != nil {
		t.Fatalf("Events: %v", err)
	}
	want := []string{EventUser, EventText, EventApprovalRequest, "approval_answer", EventText, EventTurnDone}
	if strings.Join(kinds, ",") != strings.Join(want, ",") {
		t.Fatalf("chat events = %v, want %v", kinds, want)
	}
}

func TestEventsStreamResetWhenCursorBehind(t *testing.T) {
	s, h := startServer(t, nil)
	h.askFn = func(ctx context.Context, req remote.AskRequest, io remote.TurnIO) (remote.AskResult, error) {
		go func() {
			io.Publish(remote.Event{Type: remote.EventText, Text: "quick"})
			io.Publish(remote.Event{Type: remote.EventTurnDone})
		}()
		return remote.AskResult{SessionID: "s1"}, nil
	}
	c := pairTestClient(t, s)
	ctx := context.Background()
	// The first turn moves the global sequence past 1, so a cursor of 1 is
	// behind the second turn's first retained event.
	if _, err := c.Ask(ctx, "one", "", "msg-reset-1"); err != nil {
		t.Fatalf("Ask 1: %v", err)
	}
	time.Sleep(50 * time.Millisecond)
	res, err := c.Ask(ctx, "two", "", "msg-reset-2")
	if err != nil {
		t.Fatalf("Ask 2: %v", err)
	}
	gotReset := false
	err = c.Events(ctx, res.TurnID, "", 1, func(it StreamItem) bool {
		if it.Reset {
			gotReset = true
			return false
		}
		return true
	})
	if err != nil {
		t.Fatalf("Events: %v", err)
	}
	if !gotReset {
		t.Fatal("a cursor behind the retained window did not produce reset")
	}
}

func TestTurnSessionReadsLatestTurn(t *testing.T) {
	s, _ := startServer(t, nil)
	c := pairTestClient(t, s)
	ctx := context.Background()
	res, err := c.Ask(ctx, "session turn", "", "msg-session-turn")
	if err != nil {
		t.Fatalf("Ask: %v", err)
	}
	since := 0
	var kinds []string
	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		page, err := c.TurnSession(ctx, res.SessionID, since)
		if err != nil {
			t.Fatalf("TurnSession: %v", err)
		}
		for _, ev := range page.Events {
			kinds = append(kinds, ev.Type)
			if ev.Type == EventApprovalRequest {
				if err := c.Approve(ctx, ev.ApprovalID, true); err != nil {
					t.Fatalf("Approve: %v", err)
				}
			}
		}
		since = page.Next
		if page.Done {
			break
		}
		time.Sleep(30 * time.Millisecond)
	}
	if len(kinds) == 0 || kinds[len(kinds)-1] != EventTurnDone {
		t.Fatalf("TurnSession events = %v", kinds)
	}
}

func TestEventsStreamNotPaired(t *testing.T) {
	c, err := New(Options{BaseURL: "http://127.0.0.1:1"})
	if err != nil {
		t.Fatal(err)
	}
	err = c.Events(context.Background(), "t1", "", 0, func(StreamItem) bool { return true })
	if !errors.Is(err, ErrNotPaired) {
		t.Fatalf("Events before pairing = %v, want ErrNotPaired", err)
	}
}

func TestEventsStreamStatusErrors(t *testing.T) {
	cases := []struct {
		status int
		body   string
		want   string
		is     error
	}{
		{http.StatusUnauthorized, `{"error":"unauthorized"}`, "", ErrUnauthorized},
		{http.StatusForbidden, `{"error":"forbidden"}`, "not allowed to follow chats: forbidden", nil},
		{http.StatusInternalServerError, `{"error":"boom"}`, "event stream: boom", nil},
	}
	for _, tc := range cases {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(tc.status)
			_, _ = w.Write([]byte(tc.body))
		}))
		c, err := New(Options{BaseURL: srv.URL, DeviceID: "d1", Token: "tok", HTTPClient: srv.Client()})
		if err != nil {
			srv.Close()
			t.Fatal(err)
		}
		err = c.Events(context.Background(), "t1", "", 0, func(StreamItem) bool { return true })
		srv.Close()
		if tc.is != nil {
			if !errors.Is(err, tc.is) {
				t.Errorf("status %d: err = %v, want %v", tc.status, err, tc.is)
			}
			continue
		}
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("status %d: err = %v, want %q", tc.status, err, tc.want)
		}
	}
}

func TestEventsStreamParsesFrames(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Bearer tok" {
			t.Errorf("Authorization = %q", got)
		}
		if got := r.URL.Query().Get("turn"); got != "t1" {
			t.Errorf("turn query = %q", got)
		}
		if got := r.URL.Query().Get("since"); got != "3" {
			t.Errorf("since query = %q", got)
		}
		if r.URL.Query().Get("session") != "" {
			t.Errorf("unexpected session query: %v", r.URL.Query())
		}
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = fmt.Fprint(w, ": ping\n\n")
		_, _ = fmt.Fprint(w, "event: reset\ndata: {\"type\":\"reset\"}\n\n")
		_, _ = fmt.Fprint(w, "id: 4\nevent: text_delta\ndata: {\"seq\":4,\"type\":\"text_delta\",\"text\":\"hi\"}\n\n")
		_, _ = fmt.Fprint(w, "event: tool_call\ndata: {\"seq\":5,\"tool\":\"yy_bash\",\"lead\":\"bash\"}\n\n")
		_, _ = fmt.Fprint(w, "event: status\ndata: {\"seq\":6,\"type\":\"status\",\"phase\":\"retrying\",\"text\":\"retrying in 2s\"}\n\n")
		_, _ = fmt.Fprint(w, "event: artifact\ndata: {\"seq\":7,\"type\":\"artifact\",\"tool\":\"write_file\",\"path\":\"/w/a.md\",\"name\":\"a.md\",\"action\":\"Created\",\"size\":12,\"preview\":\"# hi\"}\n\n")
		_, _ = fmt.Fprint(w, "event: error\ndata: {\"seq\":8,\"type\":\"error\",\"error\":\"HTTP 429\",\"code\":\"rate_limit\",\"retryable\":true}\n\n")
		_, _ = fmt.Fprint(w, "event: text_delta\ndata: not json\n\n")
	}))
	defer srv.Close()
	c, err := New(Options{BaseURL: srv.URL, DeviceID: "d1", Token: "tok", HTTPClient: srv.Client()})
	if err != nil {
		t.Fatal(err)
	}
	var items []StreamItem
	err = c.Events(context.Background(), "t1", "", 3, func(it StreamItem) bool {
		items = append(items, it)
		return true
	})
	if err != nil {
		t.Fatalf("Events: %v", err)
	}
	if len(items) != 6 {
		t.Fatalf("items = %+v", items)
	}
	if !items[0].Reset {
		t.Errorf("first item is not reset: %+v", items[0])
	}
	if items[1].Event.Type != EventText || items[1].Event.Seq != 4 || items[1].Event.Text != "hi" {
		t.Errorf("text event = %+v", items[1].Event)
	}
	if items[2].Event.Type != EventToolCall || items[2].Event.Tool != "yy_bash" || items[2].Event.Lead != "bash" {
		t.Errorf("tool event = %+v", items[2].Event)
	}
	if ev := items[3].Event; ev.Type != EventStatus || ev.Phase != "retrying" || ev.Text != "retrying in 2s" {
		t.Errorf("status event = %+v", ev)
	}
	if ev := items[4].Event; ev.Type != EventArtifact || ev.Path != "/w/a.md" || ev.Name != "a.md" ||
		ev.Action != "Created" || ev.Size != 12 || ev.Preview != "# hi" || ev.Tool != "write_file" {
		t.Errorf("artifact event = %+v", ev)
	}
	if ev := items[5].Event; ev.Type != EventError || ev.Code != ErrCodeRateLimit || !ev.Retryable || ev.Err != "HTTP 429" {
		t.Errorf("error event = %+v", ev)
	}
}

func TestEventsStreamIdleAndCancel(t *testing.T) {
	old := streamIdle
	streamIdle = 60 * time.Millisecond
	defer func() { streamIdle = old }()
	block := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = fmt.Fprint(w, ": ping\n\n")
		w.(http.Flusher).Flush()
		select {
		case <-block:
		case <-r.Context().Done():
		}
	}))
	defer func() {
		close(block)
		srv.Close()
	}()
	c, err := New(Options{BaseURL: srv.URL, DeviceID: "d1", Token: "tok", HTTPClient: srv.Client()})
	if err != nil {
		t.Fatal(err)
	}
	// A stream that only sends a heartbeat goes silent past the idle limit.
	if err := c.Events(context.Background(), "t1", "", 0, func(StreamItem) bool { return true }); !errors.Is(err, ErrStreamIdle) {
		t.Fatalf("silent stream error = %v, want ErrStreamIdle", err)
	}
	// Cancelling the caller's context returns its error instead.
	streamIdle = 5 * time.Second
	ctx, cancel := context.WithCancel(context.Background())
	srv2 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = fmt.Fprint(w, ": ping\n\n")
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	}))
	defer srv2.Close()
	c2, err := New(Options{BaseURL: srv2.URL, DeviceID: "d1", Token: "tok", HTTPClient: srv2.Client()})
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		time.Sleep(40 * time.Millisecond)
		cancel()
	}()
	if err := c2.Events(ctx, "t1", "", 0, func(StreamItem) bool { return true }); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled stream error = %v, want context.Canceled", err)
	}
}
