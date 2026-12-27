package app

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"yy/internal/remote"
)

// TestRemoteErrorEventClassifies checks a turn error becomes a structured
// event: a quota error says a retry cannot help, a rate limit or a transient
// failure is retryable, and other errors carry no code.
func TestRemoteErrorEventClassifies(t *testing.T) {
	cases := []struct {
		err       error
		code      string
		retryable bool
	}{
		{errors.New("HTTP 429: insufficient_quota for this key"), remote.ErrCodeQuota, false},
		{errors.New("HTTP 429: rate limit exceeded, try again later"), remote.ErrCodeRateLimit, true},
		{errors.New("HTTP 502: bad gateway"), remote.ErrCodeTransient, true},
		{errors.New("model not found"), "", false},
	}
	for _, tc := range cases {
		ev := remoteErrorEvent(tc.err)
		if ev.Type != remote.EventError || ev.Err != tc.err.Error() {
			t.Fatalf("event = %+v, want an error event with the text", ev)
		}
		if ev.Code != tc.code || ev.Retryable != tc.retryable {
			t.Errorf("%q: code=%q retryable=%v, want %q/%v", tc.err, ev.Code, ev.Retryable, tc.code, tc.retryable)
		}
	}
}

// remoteTwoModelApp builds a project chat with two configured models and the
// project folder as the remote workspace, so the phone's model tools can
// reach the chat.
func remoteTwoModelApp(t *testing.T, dir, baseURL string) (*app, *ui.Tester) {
	t.Helper()
	isolateHome(t)
	trusted := true
	return projectAppWithEdit(t, dir, baseURL, &trusted, func(c *config) {
		c.Provider, c.API, c.BaseURL, c.Model, c.APIKey = "", "", "", "", ""
		c.ActiveModel = "m1"
		c.Remote.Workspace = dir
		c.Models = []modelEntry{
			{ID: "m1", Provider: "openai", API: "chat", BaseURL: baseURL, Model: "model-a", APIKey: "sk-a"},
			{ID: "m2", Provider: "openai", API: "chat", BaseURL: baseURL, Model: "model-b", APIKey: "sk-b"},
		}
	})
}

// TestRemoteModelsListAndPick checks the phone's model tools: the list names
// every configured entry with the chat's current pick marked, picking another
// entry switches that chat, and picking with no chat switches only the
// default for new chats.
func TestRemoteModelsListAndPick(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	_, baseURL := newFakeModel(t, modelTurn{text: "ok"})
	a, tt := remoteTwoModelApp(t, dir, baseURL)
	host := &appRemoteHost{a: a}
	ctx := context.Background()
	c := a.cur
	if c == nil {
		t.Fatal("no current chat")
	}

	var res remote.ModelsResult
	if err := pumpCall(t, tt, func() error {
		var err error
		res, err = host.Models(ctx, "")
		return err
	}); err != nil {
		t.Fatalf("Models: %v", err)
	}
	if res.Current != "m1" || len(res.Models) != 2 {
		t.Fatalf("default models = %+v", res)
	}
	if res.Models[0].ID != "m1" || res.Models[0].Name != "model-a" || !res.Models[0].Active {
		t.Fatalf("first model entry = %+v", res.Models[0])
	}
	if res.Models[1].ID != "m2" || res.Models[1].Active {
		t.Fatalf("second model entry = %+v", res.Models[1])
	}

	// Switch the chat itself to m2.
	var label string
	if err := pumpCall(t, tt, func() error {
		var err error
		label, err = host.PickModel(ctx, c.sid, "m2")
		return err
	}); err != nil {
		t.Fatalf("PickModel chat: %v", err)
	}
	if label != "model-b" {
		t.Fatalf("PickModel label = %q, want model-b", label)
	}
	tt.Frame()
	if got := a.chatModelID(c); got != "m2" {
		t.Fatalf("chat model = %q, want m2", got)
	}
	if err := pumpCall(t, tt, func() error {
		var err error
		res, err = host.Models(ctx, c.sid)
		return err
	}); err != nil {
		t.Fatalf("Models chat: %v", err)
	}
	if res.Current != "m2" || !res.Models[1].Active || res.Models[0].Active {
		t.Fatalf("chat models after pick = %+v", res)
	}

	// Picking with no chat moves the default for new chats, while the
	// existing chat keeps the model it picked.
	if err := pumpCall(t, tt, func() error {
		var err error
		label, err = host.PickModel(ctx, "", "m1")
		return err
	}); err != nil {
		t.Fatalf("PickModel default: %v", err)
	}
	if label != "model-a" {
		t.Fatalf("default pick label = %q, want model-a", label)
	}
	tt.Frame()
	if got := a.cfgCopy().ActiveModel; got != "m1" {
		t.Fatalf("default model = %q, want m1", got)
	}
	if got := a.chatModelID(c); got != "m2" {
		t.Fatalf("the existing chat moved off its pick: %q", got)
	}

	// Unknown models and chats outside the remote workspace are refused.
	var badErr error
	if err := pumpCall(t, tt, func() error {
		_, badErr = host.PickModel(ctx, c.sid, "nope")
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if badErr == nil || !strings.Contains(badErr.Error(), "unknown model") {
		t.Fatalf("unknown model error = %v", badErr)
	}
	badErr = nil
	if err := pumpCall(t, tt, func() error {
		_, badErr = host.Models(ctx, "sid-missing")
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if badErr == nil || !strings.Contains(badErr.Error(), "remote workspace") {
		t.Fatalf("missing chat error = %v", badErr)
	}
}

// approveTurnIO is a fakeTurnIO that answers approvals with allow, so a
// remote turn's write_file runs without a window.
type approveTurnIO struct {
	*fakeTurnIO
	allow bool
}

func (f *approveTurnIO) AskApproval(context.Context, remote.ApprovalRequest) (bool, bool) {
	return f.allow, true
}

func (f *approveTurnIO) snapshot() []remote.Event {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]remote.Event(nil), f.events...)
}

// TestRemoteTurnPublishesStatusToolAndArtifact checks a remote turn streams
// what the phone needs to follow it live: the prompt, a running status, the
// tool call and its result, the artifact card of a written file, the text
// and turn_done.
func TestRemoteTurnPublishesStatusToolAndArtifact(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	_, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call-1", name: "write_file", args: `{"path":"note.md","content":"# hi\n"}`}},
		modelTurn{text: "written"},
	)
	trusted := true
	a, tt := projectAppWithEdit(t, dir, baseURL, &trusted, func(c *config) {
		c.Remote.Workspace = dir
	})
	host := &appRemoteHost{a: a}
	io := &approveTurnIO{fakeTurnIO: newFakeTurnIO(), allow: true}
	c := a.cur
	var res remote.AskResult
	if err := pumpCall(t, tt, func() error {
		var err error
		res, err = host.Ask(context.Background(), remote.AskRequest{Prompt: "write note", SessionID: c.sid}, io)
		return err
	}); err != nil {
		t.Fatalf("Ask: %v", err)
	}
	if res.SessionID != c.sid {
		t.Fatalf("Ask session = %q, want %q", res.SessionID, c.sid)
	}
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) && !io.has(remote.EventTurnDone) {
		tt.Frame()
		time.Sleep(10 * time.Millisecond)
	}
	if !io.has(remote.EventTurnDone) {
		t.Fatalf("turn did not finish; events=%+v", io.snapshot())
	}
	events := io.snapshot()
	firstOf := func(typ string) (remote.Event, int) {
		for i, ev := range events {
			if ev.Type == typ {
				return ev, i
			}
		}
		return remote.Event{}, -1
	}
	if ev, _ := firstOf(remote.EventUser); ev.Text != "write note" {
		t.Fatalf("user event = %+v", ev)
	}
	if ev, _ := firstOf(remote.EventStatus); ev.Phase != "running" || ev.Text == "" {
		t.Fatalf("status event = %+v", ev)
	}
	call, callAt := firstOf(remote.EventToolCall)
	if call.CallID != "call-1" {
		t.Fatalf("tool call event = %+v", call)
	}
	if ev, _ := firstOf(remote.EventToolResult); ev.CallID != "call-1" || !strings.Contains(ev.Text, "Wrote") {
		t.Fatalf("tool result event = %+v", ev)
	}
	art, artAt := firstOf(remote.EventArtifact)
	wantPath := filepath.Join(dir, "note.md")
	if art.Path != wantPath || art.Name != "note.md" || art.Action != "Created" || art.Size <= 0 {
		t.Fatalf("artifact event = %+v, want %s Created", art, wantPath)
	}
	if !strings.Contains(art.Preview, "# hi") {
		t.Fatalf("artifact preview = %q, want the file text", art.Preview)
	}
	if callAt < 0 || artAt < callAt {
		t.Fatalf("artifact (at %d) came before the tool call (at %d)", artAt, callAt)
	}
	if ev, _ := firstOf(remote.EventText); !strings.Contains(ev.Text, "written") {
		t.Fatalf("text event = %+v", ev)
	}
	var lastErr error
	if err := pumpCall(t, tt, func() error {
		_, lastErr = host.Models(context.Background(), c.sid)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if lastErr != nil {
		t.Fatalf("Models after the remote turn: %v", lastErr)
	}
}
