package app

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"yy/internal/approval"
	"yy/internal/sandbox"
)

// modelCall is a tool call the fake model streams.
type modelCall struct {
	id   string
	name string
	args string
}

// modelUsage is the token usage a scripted answer reports.
type modelUsage struct {
	prompt     int
	completion int
	cached     int
}

// modelTurn is one scripted model answer: text, or one tool call. A non-zero
// status answers with that HTTP status and errBody instead of a stream.
type modelTurn struct {
	text string
	// reasoning is streamed as reasoning_content before the text, the way a
	// Chat Completions provider that thinks sends it.
	reasoning string
	call      *modelCall
	// calls are further tool calls streamed in the same answer after call.
	calls   []modelCall
	usage   *modelUsage
	status  int
	errBody string
	// finish is the finish_reason of an answer; empty means "stop" for text
	// and "tool_calls" for tool calls, and "length" scripts an answer cut
	// off by the output token limit.
	finish string
	// delay holds the answer back for that long, so a test can act while
	// the model call is still in flight (a steer, a stop).
	delay time.Duration
	// gate holds the answer until the test closes it, so a test can act
	// while the model call is certainly in flight, with no wall-clock slack.
	gate <-chan struct{}
}

// fakeModel is a chat-completions stream that answers from a script and keeps
// every request body it received.
type fakeModel struct {
	mu     sync.Mutex
	turns  []modelTurn
	bodies []map[string]any
	idx    int
	// pick chooses the turn for a request from its body when set; a
	// negative result falls back to the scripted order.
	pick func(body map[string]any) int
}

// pickBy makes the fake choose each request's turn from its body instead of
// the order requests arrive in. Concurrent chats reach the server in any
// order, so a test that runs two at once routes by what each asks.
func (fm *fakeModel) pickBy(fn func(body map[string]any) int) {
	fm.mu.Lock()
	fm.pick = fn
	fm.mu.Unlock()
}

func newFakeModel(t *testing.T, turns ...modelTurn) (*fakeModel, string) {
	t.Helper()
	fm := &fakeModel{turns: turns}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var req map[string]any
		_ = json.Unmarshal(body, &req)
		fm.mu.Lock()
		fm.bodies = append(fm.bodies, req)
		i := -1
		if fm.pick != nil {
			i = fm.pick(req)
		}
		if i < 0 {
			i = fm.idx
			fm.idx++
		}
		turn := modelTurn{text: "done"}
		if i < len(fm.turns) {
			turn = fm.turns[i]
		}
		fm.mu.Unlock()

		if turn.delay > 0 {
			select {
			case <-time.After(turn.delay):
			case <-r.Context().Done():
				return
			}
		}
		if turn.gate != nil {
			select {
			case <-turn.gate:
			case <-r.Context().Done():
				return
			}
		}
		if turn.status != 0 {
			body := turn.errBody
			if body == "" {
				body = `{"error":{"message":"bad request","type":"invalid_request_error","code":"invalid"}}`
			}
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(turn.status)
			_, _ = io.WriteString(w, body)
			return
		}

		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		fl, _ := w.(http.Flusher)
		write := func(format string, args ...any) {
			fmt.Fprintf(w, format, args...)
			if fl != nil {
				fl.Flush()
			}
		}
		calls := make([]modelCall, 0, 1+len(turn.calls))
		if turn.call != nil {
			calls = append(calls, *turn.call)
		}
		calls = append(calls, turn.calls...)
		if len(calls) > 0 {
			for i, c := range calls {
				write(`data: {"id":"1","object":"chat.completion.chunk","created":0,"model":"m","choices":[{"index":0,"delta":{"tool_calls":[{"index":%d,"id":%q,"type":"function","function":{"name":%q,"arguments":%q}}]},"finish_reason":null}]}`+"\n\n",
					i, c.id, c.name, c.args)
			}
			finish := turn.finish
			if finish == "" {
				finish = "tool_calls"
			}
			write(`data: {"id":"1","object":"chat.completion.chunk","created":0,"model":"m","choices":[{"index":0,"delta":{},"finish_reason":%q}]}`+"\n\n", finish)
		} else {
			if turn.reasoning != "" {
				write(`data: {"id":"1","object":"chat.completion.chunk","created":0,"model":"m","choices":[{"index":0,"delta":{"reasoning_content":%q},"finish_reason":null}]}`+"\n\n", turn.reasoning)
			}
			write(`data: {"id":"1","object":"chat.completion.chunk","created":0,"model":"m","choices":[{"index":0,"delta":{"content":%q},"finish_reason":null}]}`+"\n\n", turn.text)
			finish := turn.finish
			if finish == "" {
				finish = "stop"
			}
			write(`data: {"id":"1","object":"chat.completion.chunk","created":0,"model":"m","choices":[{"index":0,"delta":{},"finish_reason":%q}]}`+"\n\n", finish)
		}
		if u := turn.usage; u != nil {
			write(`data: {"id":"1","object":"chat.completion.chunk","created":0,"model":"m","choices":[],"usage":{"prompt_tokens":%d,"completion_tokens":%d,"total_tokens":%d,"prompt_tokens_details":{"cached_tokens":%d}}}`+"\n\n",
				u.prompt, u.completion, u.prompt+u.completion, u.cached)
		}
		write("data: [DONE]\n\n")
	}))
	t.Cleanup(srv.Close)
	return fm, srv.URL + "/v1"
}

// requests is how many model calls the fake received.
func (fm *fakeModel) requests() int {
	fm.mu.Lock()
	defer fm.mu.Unlock()
	return len(fm.bodies)
}

// lastToolResults returns the role=tool message contents of the last request.
func (fm *fakeModel) lastToolResults() []string {
	fm.mu.Lock()
	defer fm.mu.Unlock()
	if len(fm.bodies) == 0 {
		return nil
	}
	return toolResultsOf(fm.bodies[len(fm.bodies)-1])
}

// toolResultsOf pulls the role=tool contents out of a chat-completions body.
func toolResultsOf(body map[string]any) []string {
	var out []string
	msgs, _ := body["messages"].([]any)
	for _, m := range msgs {
		msg, _ := m.(map[string]any)
		if role, _ := msg["role"].(string); role != "tool" {
			continue
		}
		out = append(out, contentText(msg["content"]))
	}
	return out
}

// bodyAt returns the i-th request body the fake received.
func (fm *fakeModel) bodyAt(i int) map[string]any {
	fm.mu.Lock()
	defer fm.mu.Unlock()
	if i < 0 || i >= len(fm.bodies) {
		return nil
	}
	return fm.bodies[i]
}

// userTextsOf returns the role=user contents of a chat-completions body.
func userTextsOf(body map[string]any) []string {
	var out []string
	msgs, _ := body["messages"].([]any)
	for _, m := range msgs {
		msg, _ := m.(map[string]any)
		if role, _ := msg["role"].(string); role == "user" {
			out = append(out, contentText(msg["content"]))
		}
	}
	return out
}

// systemTextOf returns the system message content of a chat-completions body.
func systemTextOf(body map[string]any) string {
	msgs, _ := body["messages"].([]any)
	for _, m := range msgs {
		msg, _ := m.(map[string]any)
		if role, _ := msg["role"].(string); role == "system" {
			return contentText(msg["content"])
		}
	}
	return ""
}

// contentText reads a message content, whether it is a string or a list of
// text parts.
func contentText(v any) string {
	switch c := v.(type) {
	case string:
		return c
	case []any:
		var sb strings.Builder
		for _, p := range c {
			if pm, ok := p.(map[string]any); ok {
				if text, ok := pm["text"].(string); ok {
					sb.WriteString(text)
				}
			}
		}
		return sb.String()
	}
	return ""
}

// waitTurnDone frames the window until the reply turn of the last exchange is
// done, or fails the test.
func waitTurnDone(t *testing.T, tt *ui.Tester, a *app, wantTurns int) {
	t.Helper()
	// A generous ceiling only caps pathological stalls: the loop returns as
	// soon as the turn is done and its visible text settles, and on a heavily
	// loaded machine UI reveal ticks can take well over 15s to settle.
	deadline := time.Now().Add(60 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		turns := a.turns.Peek()
		if len(turns) >= wantTurns && turns[wantTurns-1].done.Peek() {
			// A reply that just finished may still be revealing its words;
			// frame until the visible text has held still for a few frames so
			// a loaded machine cannot end the wait between two reveal ticks.
			prev := strings.Join(tt.Texts(), "\x00")
			stable := 0
			for i := 0; i < 60; i++ {
				time.Sleep(5 * time.Millisecond)
				tt.Frame()
				cur := strings.Join(tt.Texts(), "\x00")
				if cur == prev {
					stable++
					if stable >= 3 {
						return
					}
					continue
				}
				stable = 0
				prev = cur
			}
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("the reply turn did not finish: %d turns, %q", len(a.turns.Peek()), tt.Texts())
}

// waitText frames the window until the visible texts contain want, giving a
// reply that is still revealing its words time to finish under load.
func waitText(t *testing.T, tt *ui.Tester, want string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		if tt.HasText(want) {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("text %q did not appear: %q", want, tt.Texts())
}

// waitDialog frames the window until the approval dialog is open.
func waitDialog(t *testing.T, tt *ui.Tester, a *app) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		if a.askOpen.Peek() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("the approval dialog did not open: %q", tt.Texts())
}

// waitQuiet frames the window until the approval dialog's quiet window has
// passed, so a key the test presses next is not ignored as a stray one.
func waitQuiet(t *testing.T, tt *ui.Tester, a *app) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		if !a.askQuiet() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("the approval dialog's quiet window never passed")
}

// TestApprovalDialogEndToEnd runs a tool call through the real agent, the
// approval middleware and the window: the dialog opens, the user answers, and
// the answer reaches the model as the tool result.
func TestApprovalDialogEndToEnd(t *testing.T) {
	cases := []struct {
		name      string
		button    string
		wantHits  int32
		wantParts []string
	}{
		{"deny", "Deny", 0, []string{"must not be retried", approval.ReasonDenied}},
		{"allow", "Allow and remember", 1, []string{"hello page"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			isolateProfile(t)
			var hits atomic.Int32
			page := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/robots.txt" {
					http.NotFound(w, r)
					return
				}
				hits.Add(1)
				w.Header().Set("Content-Type", "text/plain")
				_, _ = io.WriteString(w, "hello page")
			}))
			defer page.Close()
			args, _ := json.Marshal(map[string]string{"url": page.URL})
			fm, baseURL := newFakeModel(t,
				modelTurn{call: &modelCall{id: "call-1", name: "fetch_url", args: string(args)}},
				modelTurn{text: "all done"},
			)
			a := newTestApp(t, config{BaseURL: baseURL, APIKey: "test", Model: "m", Theme: "dark", Approval: "ask"})
			tt := ui.NewTester(a.view, 1120, 760)
			defer tt.Close()
			tt.Frame()

			tt.Type("read the page")
			if err := tt.Click("Send"); err != nil {
				t.Fatal(err)
			}
			waitDialog(t, tt, a)
			if !tt.HasText("Allow this tool call?") {
				t.Fatalf("no dialog text: %q", tt.Texts())
			}
			if !tt.HasText("Open web address: 127.0.0.1") || !tt.HasText("fetch_url") {
				t.Fatalf("the dialog does not name the call: %q", tt.Texts())
			}
			if err := tt.Click(tc.button); err != nil {
				t.Fatalf("click %s: %v", tc.button, err)
			}
			waitTurnDone(t, tt, a, 2)

			if got := hits.Load(); got != tc.wantHits {
				t.Fatalf("the page was fetched %d times, want %d", got, tc.wantHits)
			}
			if fm.requests() < 2 {
				t.Fatalf("the model was called %d times, want a follow-up with the tool result", fm.requests())
			}
			joined := strings.Join(fm.lastToolResults(), "\n")
			for _, want := range tc.wantParts {
				if !strings.Contains(joined, want) {
					t.Fatalf("tool result %q does not contain %q", joined, want)
				}
			}
			turns := a.turns.Peek()
			if reply := turns[len(turns)-1]; !strings.Contains(reply.text.Peek(), "all done") {
				t.Fatalf("reply %q, want the final answer", reply.text.Peek())
			}
			// The answer is in the approval log.
			wantDecision := approvalDecisionAllowed
			if tc.button == "Deny" {
				wantDecision = approvalDecisionDenied
			}
			recs := a.approvals.Peek()
			if len(recs) != 1 || recs[0].Decision != wantDecision || recs[0].Auto {
				t.Fatalf("approval log = %+v, want one %s record from the dialog", recs, wantDecision)
			}
			if want := approval.ArgsHash("fetch_url", string(args)); recs[0].ArgsHash != want {
				t.Fatalf("approval record args_hash = %q, want %q", recs[0].ArgsHash, want)
			}
		})
	}
}

// TestApprovalDialogCancelAndExpire checks that dismissing the dialog and
// letting it expire reach the model with wordings of their own.
func TestApprovalDialogCancelAndExpire(t *testing.T) {
	old := approvalTimeout
	t.Cleanup(func() { approvalTimeout = old })

	t.Run("expire", func(t *testing.T) {
		approvalTimeout = 80 * time.Millisecond
		isolateProfile(t)
		fm, baseURL := newFakeModel(t,
			modelTurn{call: &modelCall{id: "call-1", name: "fetch_url", args: `{"url":"http://127.0.0.1:1/x"}`}},
			modelTurn{text: "all done"},
		)
		a := newTestApp(t, config{BaseURL: baseURL, APIKey: "test", Model: "m", Theme: "dark", Approval: "ask"})
		tt := ui.NewTester(a.view, 1120, 760)
		defer tt.Close()
		tt.Frame()
		tt.Type("read it")
		if err := tt.Click("Send"); err != nil {
			t.Fatal(err)
		}
		waitTurnDone(t, tt, a, 2)
		joined := strings.Join(fm.lastToolResults(), "\n")
		if !strings.Contains(joined, approval.ReasonExpire) || !strings.Contains(joined, "must not be retried") {
			t.Fatalf("tool result %q does not carry the expired wording", joined)
		}
		if a.askOpen.Peek() {
			t.Fatal("the expired dialog is still open")
		}
		recs := a.approvals.Peek()
		if len(recs) != 1 || recs[0].Decision != approvalDecisionExpired || recs[0].Auto {
			t.Fatalf("approval log = %+v, want one expired record", recs)
		}
	})

	t.Run("dismissed", func(t *testing.T) {
		// The dialog waits for the test to dismiss it: the short timeout
		// would let it expire before a loaded machine sees it open.
		approvalTimeout = old
		isolateProfile(t)
		fm, baseURL := newFakeModel(t,
			modelTurn{call: &modelCall{id: "call-1", name: "fetch_url", args: `{"url":"http://127.0.0.1:1/x"}`}},
			modelTurn{text: "all done"},
		)
		a := newTestApp(t, config{BaseURL: baseURL, APIKey: "test", Model: "m", Theme: "dark", Approval: "ask"})
		tt := ui.NewTester(a.view, 1120, 760)
		defer tt.Close()
		tt.Frame()
		tt.Type("read it")
		if err := tt.Click("Send"); err != nil {
			t.Fatal(err)
		}
		waitDialog(t, tt, a)
		// Closing the dialog without clicking Deny (Escape) is a dismissal,
		// not a denial. Wait out the quiet window first: a stray Escape right
		// after opening is ignored on purpose.
		waitQuiet(t, tt, a)
		tt.Key(0, ui.KeyEscape)
		waitTurnDone(t, tt, a, 2)
		joined := strings.Join(fm.lastToolResults(), "\n")
		if !strings.Contains(joined, approval.ReasonCancel) || !strings.Contains(joined, "must not be retried") {
			t.Fatalf("tool result %q does not carry the dismissed wording", joined)
		}
		if strings.Contains(joined, approval.ReasonDenied) {
			t.Fatalf("tool result %q reads as a denial", joined)
		}
		recs := a.approvals.Peek()
		if len(recs) != 1 || recs[0].Decision != approvalDecisionCancelled || recs[0].Auto {
			t.Fatalf("approval log = %+v, want one cancelled record", recs)
		}
	})
}

// TestUnsafeCommandSessionOnly checks /unsafe: it switches the mode for this
// session, never reaches the model, never writes the config, and /unsafe off
// restores the saved mode.
func TestUnsafeCommandSessionOnly(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	cfgPath, err := configPath()
	if err != nil {
		t.Fatal(err)
	}
	fm, baseURL := newFakeModel(t, modelTurn{text: "should not be called"})
	a := newTestApp(t, config{BaseURL: baseURL, APIKey: "test", Model: "m", Theme: "dark", Approval: "ask"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()

	run := func(line string) {
		t.Helper()
		// Clicking Send moves the focus to the button; give it back to the
		// composer before typing the next line.
		if err := tt.Focus("Ask a follow up"); err != nil {
			t.Fatal(err)
		}
		tt.Type(line)
		if err := tt.Click("Send"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
	}

	run("/unsafe on")
	if a.mode() != approval.Unsafe {
		t.Fatalf("mode = %v, want unsafe", a.mode())
	}
	if !tt.HasText("Unsafe mode is on") {
		t.Fatalf("no notice in the chat: %q", tt.Texts())
	}
	if a.cfg.Approval != "ask" {
		t.Fatalf("config approval = %q, want network", a.cfg.Approval)
	}
	if _, err := os.Stat(cfgPath); !os.IsNotExist(err) {
		t.Fatalf("config.json was written by /unsafe: %v", err)
	}
	if n := fm.requests(); n != 0 {
		t.Fatalf("the command reached the model %d times", n)
	}

	run("/unsafe off")
	if a.mode() != approval.AskAll {
		t.Fatalf("mode after off = %v, want network", a.mode())
	}
	if !tt.HasText("Unsafe mode is off") {
		t.Fatalf("no notice for off: %q", tt.Texts())
	}
	if _, err := os.Stat(cfgPath); !os.IsNotExist(err) {
		t.Fatalf("config.json was written by /unsafe off: %v", err)
	}

	// Without an argument the command toggles.
	run("/unsafe")
	if a.mode() != approval.Unsafe {
		t.Fatalf("bare /unsafe left mode %v, want unsafe", a.mode())
	}
	run("/unsafe")
	if a.mode() != approval.AskAll {
		t.Fatalf("second bare /unsafe left mode %v, want network", a.mode())
	}

	// A bad argument is answered locally and changes nothing.
	run("/unsafe maybe")
	if a.mode() != approval.AskAll {
		t.Fatalf("bad argument changed mode to %v", a.mode())
	}
	if !tt.HasText("Usage: /unsafe") {
		t.Fatalf("no usage notice: %q", tt.Texts())
	}
	if n := fm.requests(); n != 0 {
		t.Fatalf("commands reached the model %d times", n)
	}
}

// TestUnsafeRebuildsAgentKeepsSession checks that switching unsafe rebuilds the
// agent but keeps the chat's memory.
func TestUnsafeRebuildsAgentKeepsSession(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "http://127.0.0.1:1/v1", APIKey: "test", Model: "m", Theme: "dark", Approval: "auto"})
	ag := a.model.prepare(a)
	sess, err := a.model.session(t.Context(), ag, 1)
	if err != nil {
		t.Fatal(err)
	}
	a.setUnsafe(true)
	if a.mode() != approval.Unsafe {
		t.Fatalf("mode = %v, want unsafe", a.mode())
	}
	ag2 := a.model.prepare(a)
	if ag2 == ag {
		t.Fatal("the agent was not rebuilt when unsafe turned on")
	}
	sess2, err := a.model.session(t.Context(), ag2, 1)
	if err != nil {
		t.Fatal(err)
	}
	if sess2 != sess {
		t.Fatal("the chat's session was dropped by the mode switch")
	}
	a.setUnsafe(false)
	if a.mode() != approval.Auto {
		t.Fatalf("mode after unsafe off = %v, want auto", a.mode())
	}
	if ag3 := a.model.prepare(a); ag3 == ag2 {
		t.Fatal("the agent was not rebuilt when unsafe turned off")
	}
}

// TestUnsafeConfigIsNotKept checks that a config naming unsafe starts in the
// default mode, network.
func TestUnsafeConfigIsNotKept(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	cfgPath, err := configPath()
	if err != nil {
		t.Fatal(err)
	}
	writeSignedConfig(t, cfgPath, `{"approval":"unsafe"}`)
	if got := loadConfig().Approval; got != "ask" {
		t.Fatalf("loaded approval %q, want network", got)
	}
	a := newTestApp(t, loadConfig())
	if a.mode() != approval.AskAll {
		t.Fatalf("mode = %v, want network", a.mode())
	}
}

// TestDefaultApprovalIsNetwork checks that a fresh profile starts in network
// mode: reads inside the workspace run on their own, while writes, commands,
// network calls, screen tools and external tools ask first.
func TestDefaultApprovalIsNetwork(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, loadConfig())
	if a.mode() != approval.AskAll {
		t.Fatalf("default mode = %v, want network", a.mode())
	}
	root := t.TempDir()
	ws := sandbox.WorkspaceInfo{Root: root, Mode: sandbox.WorkspaceWrite}
	for _, tc := range []struct {
		tool string
		args string
		want approval.Verdict
	}{
		{"read_file", `{"path":"a.txt"}`, approval.Allow},
		{"write_file", `{"path":"a.txt","content":"hi"}`, approval.Ask},
		{"edit_file", `{"path":"a.txt","old_text":"a","new_text":"b"}`, approval.Ask},
		{"bash", `{"command":"ls -la"}`, approval.Ask},
		{"fetch_url", `{"url":"https://example.com"}`, approval.Ask},
		{"bash", `{"command":"curl https://example.com"}`, approval.Ask},
		{"ssh", `{"host":"example.com","command":"ls"}`, approval.Ask},
		{"browser_screenshot", `{}`, approval.Ask},
		{"bash", `{"command":"git push --force"}`, approval.Ask},
		{"bash", `{"command":"rm -rf /"}`, approval.Deny},
	} {
		if d := approval.DecideCall(a.mode(), tc.tool, tc.args, ws); d.Verdict != tc.want {
			t.Errorf("default mode DecideCall(%s, %s) = %s, want %s", tc.tool, tc.args, d.Verdict, tc.want)
		}
	}
}

// TestStoredApprovalModes checks that a saved mode is kept as written, while
// unknown names fall back to the default mode.
func TestStoredApprovalModes(t *testing.T) {
	for _, tc := range []struct {
		stored string
		want   approval.Mode
	}{
		{"auto", approval.Auto},
		{"ask", approval.AskAll},
		{"network", approval.AskAll},
		{"always", approval.AskAll},
		{"unsafe", approval.AskAll},
		{"bogus", approval.AskAll},
	} {
		t.Run(tc.stored, func(t *testing.T) {
			t.Setenv("APPDATA", t.TempDir())
			cfgPath, err := configPath()
			if err != nil {
				t.Fatal(err)
			}
			writeSignedConfig(t, cfgPath, `{"approval":"`+tc.stored+`"}`)
			cfg := loadConfig()
			if cfg.Approval != tc.want.String() {
				t.Fatalf("loaded approval %q, want %q", cfg.Approval, tc.want)
			}
			if got := newTestApp(t, cfg).mode(); got != tc.want {
				t.Fatalf("mode = %v, want %v", got, tc.want)
			}
		})
	}
}

// TestRememberOfferForResearch pins that the approval dialog offers neither
// the remember box nor "Always allow" for research: the dialog derives both
// from rememberOffer, so a remembered research question can never auto-approve
// later questions.
func TestRememberOfferForResearch(t *testing.T) {
	args := `{"question":"latest Go release notes"}`
	key, rememberable, alwaysable := rememberOffer("research", args, "/work")
	if key != "" || rememberable || alwaysable {
		t.Fatalf("rememberOffer(research) = (%q, %v, %v), want (\"\", false, false)", key, rememberable, alwaysable)
	}
	if _, _, ok := approval.PathRule("research", args, "/work"); ok {
		t.Fatal(`PathRule("research") = ok, want not ok`)
	}
	// A fixed tool still offers the box, so the helper is not trivially false.
	if k, r, a := rememberOffer("bash", `{"command":"echo hi"}`, "/work"); k == "" || !r || !a {
		t.Fatalf("rememberOffer(bash) = (%q, %v, %v), want non-empty key and both offers", k, r, a)
	}
}

// TestSettingsApprovalChangeLeavesUnsafe checks that picking another approval
// mode in the settings dialog while the session-only unsafe mode is on
// applies at once instead of waiting for the next start: saving leaves
// unsafe, and the next tool call asks as the new mode says.
func TestSettingsApprovalChangeLeavesUnsafe(t *testing.T) {
	isolateProfile(t)
	args, _ := json.Marshal(map[string]string{"path": "u1.txt", "content": "hi"})
	_, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call-1", name: "write_file", args: string(args)}},
		modelTurn{text: "done"},
	)
	a := newTestApp(t, config{BaseURL: baseURL, APIKey: "test", Model: "m", Theme: "dark", Approval: "auto", Sandbox: "workspace_write"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()

	if err := tt.Click("Approval"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("Unsafe"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.mode() != approval.Unsafe {
		t.Fatalf("mode = %v, want unsafe", a.mode())
	}

	if err := tt.Click("Settings"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("Security"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("Unsafe mode is on for this session") {
		t.Fatalf("the security page does not say unsafe is on: %q", tt.Texts())
	}
	if err := tt.Click("Auto"); err != nil {
		t.Fatalf("click approval select: %v", err)
	}
	tt.Frame()
	if err := tt.Click("Ask"); err != nil {
		t.Fatalf("click Ask: %v", err)
	}
	tt.Frame()
	if err := tt.Click("Save"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.mode() != approval.AskAll {
		t.Fatalf("after save: mode = %v, want ask", a.mode())
	}
	if a.baseMode != approval.AskAll || a.cfg.Approval != "ask" {
		t.Fatalf("after save: baseMode = %v, config = %q; want ask", a.baseMode, a.cfg.Approval)
	}
	if got := loadConfig().Approval; got != "ask" {
		t.Fatalf("saved approval = %q, want ask", got)
	}

	// The next call asks under the new mode without a restart.
	sendPrompt(t, tt, "write it")
	waitDialog(t, tt, a)
	if err := tt.Click("Deny"); err != nil {
		t.Fatal(err)
	}
	waitTurnDone(t, tt, a, 2)
}

// TestSettingsSaveKeepsUnsafeWhenModeUnchanged checks that saving settings
// without touching the approval or sandbox mode leaves the session-only
// unsafe mode running.
func TestSettingsSaveKeepsUnsafeWhenModeUnchanged(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "http://127.0.0.1:1/v1", APIKey: "test", Model: "m", Theme: "dark", Approval: "auto", Sandbox: "workspace_write"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()
	a.setUnsafe(true)
	tt.Frame()

	if err := tt.Click("Settings"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("Security"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("Save"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.mode() != approval.Unsafe {
		t.Fatalf("mode after saving unrelated settings = %v, want unsafe", a.mode())
	}
	if got := loadConfig().Approval; got != "auto" {
		t.Fatalf("saved approval = %q, want auto", got)
	}
}

// TestSettingsSandboxChangeLeavesUnsafe checks that picking another sandbox
// mode in the settings dialog while unsafe is on applies at once too.
func TestSettingsSandboxChangeLeavesUnsafe(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "http://127.0.0.1:1/v1", APIKey: "test", Model: "m", Theme: "dark", Approval: "auto", Sandbox: "workspace_write"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()
	a.setUnsafe(true)
	tt.Frame()

	if err := tt.Click("Settings"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("Security"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("Sandbox"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("Workspace write"); err != nil {
		t.Fatalf("click sandbox select: %v", err)
	}
	tt.Frame()
	if err := tt.Click("Off"); err != nil {
		t.Fatalf("click Off: %v", err)
	}
	tt.Frame()
	if err := tt.Click("Save"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.mode() != approval.Auto {
		t.Fatalf("after save: mode = %v, want auto (unsafe left)", a.mode())
	}
	if a.cfg.sandboxMode() != sandbox.Off {
		t.Fatalf("after save: sandbox = %v, want off", a.cfg.sandboxMode())
	}
	if got := a.workspace(t.Context()).Sandbox; got != sandbox.Off {
		t.Fatalf("workspace sandbox = %v, want off", got)
	}
}
