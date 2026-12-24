package remote

import (
	"bufio"
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"
)

// TestScreenToolReportsOriginalSize checks yy_screen's JSON: the PNG size and
// the desktop's original size, so a point in a scaled picture maps back to
// screen pixels.
func TestScreenToolReportsOriginalSize(t *testing.T) {
	host := &fakeHost{screen: ScreenResult{PNG: []byte("png-bytes"), Width: 800, Height: 450, OrigWidth: 1920, OrigHeight: 1080}}
	s, _, rt := newTestServer(t, host, nil)
	addr := s.Listening()
	dev, token, _ := pairDevice(t, s, rt, addr, "phone")
	if ok, err := s.SetScopes(dev.ID, []string{"read", "chat", "desktop"}); err != nil || !ok {
		t.Fatalf("SetScopes = %v, %v", ok, err)
	}
	cs := connect(t, addr, rt, dev.ID, token)
	text, err := callText(t, cs, "yy_screen", map[string]any{})
	if err != nil {
		t.Fatalf("yy_screen: %v", err)
	}
	var out struct {
		PNG        string `json:"png_base64"`
		Width      int    `json:"width"`
		Height     int    `json:"height"`
		OrigWidth  int    `json:"orig_width"`
		OrigHeight int    `json:"orig_height"`
	}
	if err := json.Unmarshal([]byte(text), &out); err != nil {
		t.Fatalf("yy_screen result = %s (%v)", text, err)
	}
	if out.PNG != "cG5nLWJ5dGVz" || out.Width != 800 || out.Height != 450 || out.OrigWidth != 1920 || out.OrigHeight != 1080 {
		t.Fatalf("yy_screen result = %+v", out)
	}
	// A host that returns no picture is an error, not an empty success.
	host.screen = ScreenResult{}
	if _, err := callText(t, cs, "yy_screen", map[string]any{}); err == nil || !strings.Contains(err.Error(), "empty screenshot") {
		t.Fatalf("empty screenshot error = %v", err)
	}
}

// TestQueuedAskIsKnownTurn checks that a queued yy_ask (the chat was busy)
// registers its turn: yy_turn answers an empty, unfinished page until the
// host publishes, then the events and turn_done.
func TestQueuedAskIsKnownTurn(t *testing.T) {
	var held TurnIO
	host := &fakeHost{}
	host.askFn = func(_ context.Context, _ AskRequest, io TurnIO) (AskResult, error) {
		held = io
		return AskResult{SessionID: "s1", Queued: true}, nil
	}
	s, _, rt := newTestServer(t, host, nil)
	addr := s.Listening()
	dev, token, _ := pairDevice(t, s, rt, addr, "phone")
	cs := connect(t, addr, rt, dev.ID, token)
	text, err := callText(t, cs, "yy_ask", map[string]any{"prompt": "later"})
	if err != nil {
		t.Fatalf("yy_ask: %v", err)
	}
	var started struct {
		TurnID string `json:"turn_id"`
		Queued bool   `json:"queued"`
	}
	if err := json.Unmarshal([]byte(text), &started); err != nil || started.TurnID == "" || !started.Queued {
		t.Fatalf("yy_ask result = %s (%v)", text, err)
	}
	pt, err := callText(t, cs, "yy_turn", map[string]any{"turn_id": started.TurnID, "since": 0})
	if err != nil {
		t.Fatalf("yy_turn before the turn starts: %v", err)
	}
	var page TurnPage
	if err := json.Unmarshal([]byte(pt), &page); err != nil || page.Done || len(page.Events) != 0 {
		t.Fatalf("queued yy_turn page = %s (%v)", pt, err)
	}
	held.Publish(Event{Type: EventText, Text: "now"})
	held.Publish(Event{Type: EventTurnDone})
	pt, _ = callText(t, cs, "yy_turn", map[string]any{"turn_id": started.TurnID, "since": 0})
	if err := json.Unmarshal([]byte(pt), &page); err != nil || !page.Done || len(page.Events) != 2 || page.Events[0].Text != "now" {
		t.Fatalf("queued yy_turn page after publish = %s (%v)", pt, err)
	}
}

// TestEventsSSEReplaysAndResets checks /events: it replays a turn's events
// after since with SSE frames, and reports reset when the ring buffer no
// longer holds everything after the cursor.
func TestEventsSSEReplaysAndResets(t *testing.T) {
	host := &fakeHost{}
	s, _, rt := newTestServer(t, host, nil)
	addr := s.Listening()
	dev, token, _ := pairDevice(t, s, rt, addr, "phone")
	rt.devID, rt.token = dev.ID, token
	client := &http.Client{Transport: rt}

	s.hub.publish("t1", Event{Type: EventText, Text: "a"})
	s.hub.publish("t1", Event{Type: EventText, Text: "b"})
	s.hub.publish("t1", Event{Type: EventTurnDone})

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+addr+"/events?turn=t1&since=0", nil)
	res, err := client.Do(req)
	if err != nil {
		t.Fatalf("events: %v", err)
	}
	defer res.Body.Close()
	if ct := res.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/event-stream") {
		t.Fatalf("content type = %q", ct)
	}
	sc := bufio.NewScanner(res.Body)
	var frames []string
	for sc.Scan() {
		line := sc.Text()
		if strings.HasPrefix(line, "data: ") {
			frames = append(frames, line)
			if len(frames) == 3 {
				break
			}
		}
	}
	if len(frames) != 3 || !strings.Contains(frames[0], `"text":"a"`) || !strings.Contains(frames[2], `"type":"turn_done"`) {
		t.Fatalf("sse frames = %v", frames)
	}

	// Fill t2 past the ring buffer so since=0 is trimmed.
	for i := 0; i < maxTurnEvents+5; i++ {
		s.hub.publish("t2", Event{Type: EventText, Text: "x"})
	}
	ctx2, cancel2 := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel2()
	req2, _ := http.NewRequestWithContext(ctx2, http.MethodGet, "http://"+addr+"/events?turn=t2&since=0", nil)
	res2, err := client.Do(req2)
	if err != nil {
		t.Fatalf("events t2: %v", err)
	}
	defer res2.Body.Close()
	sc2 := bufio.NewScanner(res2.Body)
	sawReset := false
	for sc2.Scan() {
		if strings.HasPrefix(sc2.Text(), "event: reset") {
			sawReset = true
			break
		}
	}
	if !sawReset {
		t.Fatal("SSE did not report reset for a trimmed turn")
	}
}

// TestSessionFollowAndReadOnlyApproval checks a second paired device
// following a chat: it sees the running turn through yy_turn by session id
// and through /events?session=, with the prompt as the first event, and it
// cannot approve the other device's call.
func TestSessionFollowAndReadOnlyApproval(t *testing.T) {
	host := &fakeHost{}
	finish := make(chan struct{})
	host.askFn = func(ctx context.Context, req AskRequest, io TurnIO) (AskResult, error) {
		go func() {
			io.Publish(Event{Type: EventUser, Text: req.Prompt})
			io.Publish(Event{Type: EventText, Text: "working"})
			allow, _ := io.AskApproval(ctx, ApprovalRequest{Tool: "yy_bash", Summary: "echo hi"})
			if allow {
				io.Publish(Event{Type: EventText, Text: "allowed"})
			}
			<-finish
			io.Publish(Event{Type: EventTurnDone})
		}()
		return AskResult{SessionID: "s1"}, nil
	}
	s, _, rt := newTestServer(t, host, nil)
	addr := s.Listening()
	devA, tokA, _ := pairDevice(t, s, rt, addr, "a")
	devB, tokB, _ := pairDevice(t, s, rt, addr, "b")
	csA := connect(t, addr, rt, devA.ID, tokA)
	csB := connect(t, addr, rt, devB.ID, tokB)

	text, err := callText(t, csA, "yy_ask", map[string]any{"prompt": "from A"})
	if err != nil {
		t.Fatalf("yy_ask: %v", err)
	}
	var started struct {
		TurnID string `json:"turn_id"`
	}
	if err := json.Unmarshal([]byte(text), &started); err != nil || started.TurnID == "" {
		t.Fatalf("yy_ask result = %s (%v)", text, err)
	}
	// B follows the chat without knowing the turn id.
	pt, err := callText(t, csB, "yy_turn", map[string]any{"session_id": "s1", "since": 0})
	if err != nil {
		t.Fatalf("B yy_turn by session: %v", err)
	}
	var page TurnPage
	if err := json.Unmarshal([]byte(pt), &page); err != nil {
		t.Fatalf("page = %s (%v)", pt, err)
	}
	if page.Done || len(page.Events) < 2 || page.Events[0].Type != EventUser || page.Events[0].Text != "from A" || page.Events[0].Turn != started.TurnID {
		t.Fatalf("B page = %s", pt)
	}
	// The approval is bound to A's device: B's vote is refused.
	var apID string
	deadline := time.Now().Add(5 * time.Second)
	for apID == "" && time.Now().Before(deadline) {
		pt, _ = callText(t, csB, "yy_turn", map[string]any{"session_id": "s1", "since": 0})
		page = TurnPage{}
		_ = json.Unmarshal([]byte(pt), &page)
		for _, ev := range page.Events {
			if ev.Type == EventApprovalRequest {
				apID = ev.ApprovalID
			}
		}
		if apID == "" {
			time.Sleep(20 * time.Millisecond)
		}
	}
	if apID == "" {
		t.Fatal("no approval request reached B")
	}
	if _, err := callText(t, csB, "yy_approve", map[string]any{"approval_id": apID, "allow": true}); err == nil || !strings.Contains(err.Error(), "forbidden") {
		t.Fatalf("B approving A's call = %v, want forbidden", err)
	}
	// B's SSE chat stream sees the running turn (prompt and text).
	rtB := &headerRT{devID: devB.ID, token: tokB, now: rt.now}
	client := &http.Client{Transport: rtB}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+addr+"/events?session=s1&since=0", nil)
	res, err := client.Do(req)
	if err != nil {
		t.Fatalf("B events: %v", err)
	}
	defer res.Body.Close()
	sc := bufio.NewScanner(res.Body)
	sawUser, sawText := false, false
	for sc.Scan() && !(sawUser && sawText) {
		line := sc.Text()
		if strings.HasPrefix(line, "data: ") && strings.Contains(line, `"turn":"`+started.TurnID+`"`) {
			if strings.Contains(line, `"type":"user_message"`) {
				sawUser = true
			}
			if strings.Contains(line, `"type":"text_delta"`) {
				sawText = true
			}
		}
	}
	if !sawUser || !sawText {
		t.Fatalf("B session stream: user=%v text=%v", sawUser, sawText)
	}
	// A approves; the turn finishes.
	if _, err := callText(t, csA, "yy_approve", map[string]any{"approval_id": apID, "allow": true}); err != nil {
		t.Fatalf("A approve: %v", err)
	}
	close(finish)
}
