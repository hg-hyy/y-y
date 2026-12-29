package remote

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// cancelRig lets a fake turn wait for its own cancel and records which
// turns the host was asked to stop.
type cancelRig struct {
	mu       sync.Mutex
	stops    map[string]chan struct{}
	canceled []string
}

func newCancelRig() *cancelRig { return &cancelRig{stops: map[string]chan struct{}{}} }

func (r *cancelRig) stopCh(turn string) chan struct{} {
	r.mu.Lock()
	defer r.mu.Unlock()
	ch := r.stops[turn]
	if ch == nil {
		ch = make(chan struct{})
		r.stops[turn] = ch
	}
	return ch
}

func (r *cancelRig) cancel(turn string) {
	r.mu.Lock()
	r.canceled = append(r.canceled, turn)
	ch := r.stops[turn]
	r.mu.Unlock()
	if ch != nil {
		select {
		case <-ch:
		default:
			close(ch)
		}
	}
}

func (r *cancelRig) canceledTurns() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.canceled...)
}

// waitTurn polls yy_turn as cs until until(ev) is true or the turn ends,
// returning every event seen in order and the cursor after them.
func waitTurn(t *testing.T, cs *mcp.ClientSession, turnID string, since int, until func(Event) bool) ([]Event, int, bool) {
	t.Helper()
	var all []Event
	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		pageText, err := callText(t, cs, "yy_turn", map[string]any{"turn_id": turnID, "since": since})
		if err != nil {
			t.Fatalf("yy_turn: %v", err)
		}
		var page TurnPage
		if err := json.Unmarshal([]byte(pageText), &page); err != nil {
			t.Fatalf("yy_turn result: %s", pageText)
		}
		for _, ev := range page.Events {
			all = append(all, ev)
			if until(ev) {
				return all, page.Next, true
			}
		}
		since = page.Next
		if page.Done {
			return all, since, false
		}
		time.Sleep(15 * time.Millisecond)
	}
	return all, since, false
}

// TestCancelOwnershipApprovalAndStreamEnd covers yy_cancel ownership: only
// the device that started the turn may stop it, a pending approval is
// invalidated and its card closed, the turn ends with a canceled turn_done,
// late events are dropped and stopping a finished turn is idempotent.
func TestCancelOwnershipApprovalAndStreamEnd(t *testing.T) {
	rig := newCancelRig()
	approvalDone := make(chan [2]bool, 4)
	host := &fakeHost{}
	host.cancelFn = func(_ context.Context, turnID string) (bool, error) {
		rig.cancel(turnID)
		return true, nil
	}
	host.askFn = func(ctx context.Context, req AskRequest, io TurnIO) (AskResult, error) {
		turn := io.TurnID()
		stop := rig.stopCh(turn)
		go func() {
			io.Publish(Event{Type: EventUser, Text: req.Prompt})
			io.Publish(Event{Type: EventText, Text: "working"})
			allow, answered := io.AskApproval(ctx, ApprovalRequest{Tool: "yy_bash", Summary: "echo hi"})
			approvalDone <- [2]bool{allow, answered}
			<-stop
			io.Publish(Event{Type: EventText, Text: "late"})
			io.Publish(Event{Type: EventTurnDone, Canceled: true})
			// Published after turn_done: the stream must not grow.
			io.Publish(Event{Type: EventText, Text: "after done"})
		}()
		return AskResult{SessionID: "s1"}, nil
	}
	s, _, rt := newTestServer(t, host, nil)
	addr := s.Listening()
	devA, tokA, _ := pairDevice(t, s, rt, addr, "a")
	devB, tokB, _ := pairDevice(t, s, rt, addr, "b")
	csA := connect(t, addr, rt, devA.ID, tokA)
	csB := connect(t, addr, rt, devB.ID, tokB)

	text, err := callText(t, csA, "yy_ask", map[string]any{"prompt": "run it"})
	if err != nil {
		t.Fatalf("yy_ask: %v", err)
	}
	var started struct {
		TurnID string `json:"turn_id"`
	}
	if err := json.Unmarshal([]byte(text), &started); err != nil || started.TurnID == "" {
		t.Fatalf("yy_ask result = %s (%v)", text, err)
	}

	events, since, ok := waitTurn(t, csA, started.TurnID, 0, func(ev Event) bool {
		return ev.Type == EventApprovalRequest
	})
	if !ok {
		t.Fatalf("no approval_request event: %+v", events)
	}
	var apID string
	for _, ev := range events {
		if ev.Type == EventApprovalRequest {
			apID = ev.ApprovalID
		}
	}

	// Another device may not stop a turn it did not start.
	if _, err := callText(t, csB, "yy_cancel", map[string]any{"turn_id": started.TurnID}); err == nil || !strings.Contains(err.Error(), "forbidden") {
		t.Fatalf("other device yy_cancel = %v, want forbidden", err)
	}
	if _, err := callText(t, csB, "yy_cancel", map[string]any{"session_id": "s1"}); err == nil || !strings.Contains(err.Error(), "forbidden") {
		t.Fatalf("other device yy_cancel by session = %v, want forbidden", err)
	}
	if _, err := callText(t, csA, "yy_cancel", map[string]any{"turn_id": "turn_nope"}); err == nil || !strings.Contains(err.Error(), "unknown turn") {
		t.Fatalf("unknown turn yy_cancel = %v, want unknown turn", err)
	}
	if _, err := callText(t, csA, "yy_cancel", map[string]any{}); err == nil || !strings.Contains(err.Error(), "required") {
		t.Fatalf("yy_cancel without ids = %v, want required", err)
	}

	out, err := callText(t, csA, "yy_cancel", map[string]any{"turn_id": started.TurnID})
	if err != nil {
		t.Fatalf("yy_cancel: %v", err)
	}
	var res struct {
		OK       bool `json:"ok"`
		Canceled bool `json:"canceled"`
	}
	if err := json.Unmarshal([]byte(out), &res); err != nil || !res.OK || !res.Canceled {
		t.Fatalf("yy_cancel answer = %s (%v), want ok+canceled", out, err)
	}
	// The host was asked to stop exactly this turn.
	deadline := time.Now().Add(2 * time.Second)
	for len(rig.canceledTurns()) == 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if got := rig.canceledTurns(); len(got) != 1 || got[0] != started.TurnID {
		t.Fatalf("host Cancel calls = %v, want [%s]", got, started.TurnID)
	}
	// The pending approval ended without an answer and a late vote gets
	// "not found" because the waiter is gone.
	select {
	case r := <-approvalDone:
		if r[0] || r[1] {
			t.Fatalf("approval after cancel = allow:%v answered:%v, want false/false", r[0], r[1])
		}
	case <-time.After(2 * time.Second):
		t.Fatal("pending approval did not end on cancel")
	}
	if _, err := callText(t, csA, "yy_approve", map[string]any{"approval_id": apID, "allow": true}); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("late yy_approve = %v, want not found", err)
	}
	// The stream ends with a canceled turn_done, carries the deny/canceled
	// answer that closes the card, and does not grow afterwards.
	rest, _, done := waitTurn(t, csA, started.TurnID, since, func(ev Event) bool {
		return ev.Type == EventTurnDone
	})
	if !done {
		t.Fatalf("turn did not end: %+v", rest)
	}
	sawAnswer, sawCanceled := false, false
	for _, ev := range rest {
		if ev.Type == EventApprovalAnswer && ev.ApprovalID == apID && ev.Answer == "deny" && ev.By == "canceled" {
			sawAnswer = true
		}
		if ev.Type == EventTurnDone && ev.Canceled {
			sawCanceled = true
		}
		if ev.Type == EventText && ev.Text == "after done" {
			t.Fatalf("event published after turn_done entered the stream: %+v", rest)
		}
	}
	if !sawAnswer || !sawCanceled {
		t.Fatalf("answer=%v canceled=%v; events=%+v", sawAnswer, sawCanceled, rest)
	}
	// Read the whole turn again after the late publish: no growth, and the
	// canceled flag is in the JSON a client parses.
	fullText, err := callText(t, csA, "yy_turn", map[string]any{"turn_id": started.TurnID, "since": 0})
	if err != nil {
		t.Fatalf("yy_turn full: %v", err)
	}
	var full TurnPage
	if err := json.Unmarshal([]byte(fullText), &full); err != nil {
		t.Fatalf("full page: %v", err)
	}
	count := len(full.Events)
	if !strings.Contains(fullText, `"canceled":true`) {
		t.Fatalf("turn_done JSON lacks canceled: %s", fullText)
	}
	time.Sleep(60 * time.Millisecond)
	againText, err := callText(t, csA, "yy_turn", map[string]any{"turn_id": started.TurnID, "since": 0})
	if err != nil {
		t.Fatalf("yy_turn full again: %v", err)
	}
	var again TurnPage
	if err := json.Unmarshal([]byte(againText), &again); err != nil {
		t.Fatalf("full page again: %v", err)
	}
	if len(again.Events) != count {
		t.Fatalf("finished stream grew from %d to %d events", count, len(again.Events))
	}
	for _, ev := range again.Events {
		if ev.Type == EventText && ev.Text == "after done" {
			t.Fatalf("late event stored: %+v", again.Events)
		}
	}
	// Stopping a turn that already ended reports false without calling the
	// host again.
	out, err = callText(t, csA, "yy_cancel", map[string]any{"turn_id": started.TurnID})
	if err != nil {
		t.Fatalf("second yy_cancel: %v", err)
	}
	if err := json.Unmarshal([]byte(out), &res); err != nil || !res.OK || res.Canceled {
		t.Fatalf("second yy_cancel answer = %s (%v), want ok+not canceled", out, err)
	}
	if got := rig.canceledTurns(); len(got) != 1 {
		t.Fatalf("second yy_cancel reached the host: %v", got)
	}
}

// TestCancelQuestionBySessionAndScopeAudit covers cancel by session_id:
// the chat's latest turn is stopped, its pending question is invalidated
// (a late yy_answer gets "not found" and the card closes with by=canceled),
// and a device whose chat scope was revoked is refused and audited.
func TestCancelQuestionBySessionAndScopeAudit(t *testing.T) {
	rig := newCancelRig()
	questionDone := make(chan [2]any, 4)
	host := &fakeHost{}
	host.cancelFn = func(_ context.Context, turnID string) (bool, error) {
		rig.cancel(turnID)
		return true, nil
	}
	host.askFn = func(ctx context.Context, req AskRequest, io TurnIO) (AskResult, error) {
		turn := io.TurnID()
		stop := rig.stopCh(turn)
		go func() {
			io.Publish(Event{Type: EventUser, Text: req.Prompt})
			answer, answered := io.AskQuestion(ctx, QuestionRequest{Question: "pick", Options: []string{"a", "b"}})
			questionDone <- [2]any{answer, answered}
			<-stop
			io.Publish(Event{Type: EventTurnDone, Canceled: true})
		}()
		return AskResult{SessionID: "s1"}, nil
	}
	var mu sync.Mutex
	var audits []string
	s, _, rt := newTestServer(t, host, func(o *Options) {
		o.Audit = func(kind, detail string) {
			mu.Lock()
			audits = append(audits, kind+" "+detail)
			mu.Unlock()
		}
	})
	addr := s.Listening()
	dev, tok, _ := pairDevice(t, s, rt, addr, "phone")
	cs := connect(t, addr, rt, dev.ID, tok)

	text, err := callText(t, cs, "yy_ask", map[string]any{"prompt": "ask me"})
	if err != nil {
		t.Fatalf("yy_ask: %v", err)
	}
	var started struct {
		TurnID string `json:"turn_id"`
	}
	if err := json.Unmarshal([]byte(text), &started); err != nil || started.TurnID == "" {
		t.Fatalf("yy_ask result = %s (%v)", text, err)
	}
	events, since, ok := waitTurn(t, cs, started.TurnID, 0, func(ev Event) bool {
		return ev.Type == EventAskUser
	})
	if !ok {
		t.Fatalf("no ask_user_request event: %+v", events)
	}
	var askID string
	for _, ev := range events {
		if ev.Type == EventAskUser {
			askID = ev.AskID
		}
	}
	// Cancel without a turn id: the chat's latest turn is the target.
	out, err := callText(t, cs, "yy_cancel", map[string]any{"session_id": "s1"})
	if err != nil {
		t.Fatalf("yy_cancel by session: %v", err)
	}
	var res struct {
		OK       bool `json:"ok"`
		Canceled bool `json:"canceled"`
	}
	if err := json.Unmarshal([]byte(out), &res); err != nil || !res.OK || !res.Canceled {
		t.Fatalf("yy_cancel by session answer = %s (%v), want ok+canceled", out, err)
	}
	select {
	case r := <-questionDone:
		if r[0] != "" || r[1] != false {
			t.Fatalf("question after cancel = %v, want empty/false", r)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("pending question did not end on cancel")
	}
	if _, err := callText(t, cs, "yy_answer", map[string]any{"ask_id": askID, "answer": "a"}); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("late yy_answer = %v, want not found", err)
	}
	rest, _, done := waitTurn(t, cs, started.TurnID, since, func(ev Event) bool {
		return ev.Type == EventTurnDone
	})
	sawAnswer, sawCanceled := false, false
	for _, ev := range rest {
		if ev.Type == EventAskUserAnswer && ev.AskID == askID && ev.Answer == "" && ev.By == "canceled" {
			sawAnswer = true
		}
		if ev.Type == EventTurnDone && ev.Canceled {
			sawCanceled = true
		}
	}
	if !done || !sawAnswer || !sawCanceled {
		t.Fatalf("done=%v answer=%v canceled=%v; events=%+v", done, sawAnswer, sawCanceled, rest)
	}

	// Revoking the chat scope refuses yy_cancel on the existing session and
	// leaves an audit line.
	mu.Lock()
	allowedAudited := strings.Contains(strings.Join(audits, "\n"), "remote.call device "+dev.ID+" yy_cancel")
	mu.Unlock()
	if !allowedAudited {
		t.Fatal("yy_cancel call was not audited")
	}
	if ok, err := s.SetScopes(dev.ID, []string{ScopeRead}); err != nil || !ok {
		t.Fatalf("SetScopes: %v %v", ok, err)
	}
	if _, err := callText(t, cs, "yy_cancel", map[string]any{"turn_id": started.TurnID}); err == nil || !strings.Contains(err.Error(), "forbidden") {
		t.Fatalf("yy_cancel after scope revoke = %v, want forbidden", err)
	}
	mu.Lock()
	refused := strings.Contains(strings.Join(audits, "\n"), "remote.call device "+dev.ID+" yy_cancel refused (scope)")
	mu.Unlock()
	if !refused {
		t.Fatalf("scope refusal was not audited: %v", audits)
	}
}

// TestCancelDesktopLocalTurnForbidden checks a turn no device started (a
// desktop local turn) cannot be stopped through yy_cancel.
func TestCancelDesktopLocalTurnForbidden(t *testing.T) {
	s, _, rt := newTestServer(t, &fakeHost{}, nil)
	addr := s.Listening()
	dev, tok, _ := pairDevice(t, s, rt, addr, "phone")
	cs := connect(t, addr, rt, dev.ID, tok)
	s.hub.publish("desk1", Event{Type: EventText, Text: "local"})
	s.hub.bind("desk1", "sdesk")
	if _, err := callText(t, cs, "yy_cancel", map[string]any{"turn_id": "desk1"}); err == nil || !strings.Contains(err.Error(), "forbidden") {
		t.Fatalf("yy_cancel desktop turn = %v, want forbidden", err)
	}
	if _, err := callText(t, cs, "yy_cancel", map[string]any{"session_id": "sdesk"}); err == nil || !strings.Contains(err.Error(), "forbidden") {
		t.Fatalf("yy_cancel desktop turn by session = %v, want forbidden", err)
	}
	// An unknown chat reports not canceled rather than an error.
	out, err := callText(t, cs, "yy_cancel", map[string]any{"session_id": "snone"})
	if err != nil {
		t.Fatalf("yy_cancel unknown session: %v", err)
	}
	if !strings.Contains(out, `"canceled":false`) {
		t.Fatalf("yy_cancel unknown session answer = %s, want canceled false", out)
	}
}
