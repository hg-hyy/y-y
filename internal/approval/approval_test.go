package approval

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"iter"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/microsoft/agent-framework-go/agent"
	"github.com/microsoft/agent-framework-go/agent/harness/toolautocall"
	"github.com/microsoft/agent-framework-go/message"
	"github.com/microsoft/agent-framework-go/provider/openaiprovider"
	"github.com/microsoft/agent-framework-go/tool"
	"github.com/microsoft/agent-framework-go/tool/functool"
	"github.com/openai/openai-go/v3"
	"github.com/openai/openai-go/v3/option"

	"yy/internal/policy"
	"yy/internal/sandbox"
)

// TestDecideTable covers the three modes for safe, dangerous, network and
// prohibited calls.
func TestDecideTable(t *testing.T) {
	cases := []struct {
		mode  Mode
		tool  string
		args  string
		want  Verdict
		label string
	}{
		// auto: safe calls run, dangerous calls ask, red lines are refused.
		{Auto, "bash", `{"command":"ls -la"}`, Allow, "auto safe bash"},
		{Auto, "bash", `{"command":"git push --force"}`, Ask, "auto dangerous bash"},
		{Auto, "bash", `{"command":"rm -rf /"}`, Deny, "auto red line"},
		{Auto, "fetch_url", `{"url":"https://example.com"}`, Allow, "auto fetch_url"},
		{Auto, "write_file", `{"path":"a.txt","content":"hi"}`, Allow, "auto write_file"},
		{Auto, "read_file", `{"path":"a.txt"}`, Allow, "auto read_file"},
		{Auto, "calculate", `{"expression":"1+1"}`, Allow, "auto calculate"},

		// ask: every approval-required tool asks, reads and arithmetic run.
		{AskAll, "fetch_url", `{"url":"https://example.com"}`, Ask, "ask fetch_url"},
		{AskAll, "bash", `{"command":"curl https://example.com"}`, Ask, "ask curl"},
		{AskAll, "bash", `{"command":"ls -la"}`, Ask, "ask bash"},
		{AskAll, "write_file", `{"path":"a.txt","content":"hi"}`, Ask, "ask write_file"},
		{AskAll, "edit_file", `{"path":"a.txt","old_text":"a","new_text":"b"}`, Ask, "ask edit_file"},
		{AskAll, "read_file", `{"path":"a.txt"}`, Allow, "ask read_file"},
		{AskAll, "calculate", `{"expression":"1+1"}`, Allow, "ask calculate"},
		{AskAll, "bash", `{"command":"rm -rf /"}`, Deny, "ask red line"},

		// unsafe: nothing asks, but red lines still refuse.
		{Unsafe, "bash", `{"command":"ls -la"}`, Allow, "unsafe bash"},
		{Unsafe, "bash", `{"command":"git push --force"}`, Allow, "unsafe dangerous bash"},
		{Unsafe, "bash", `{"command":"curl https://example.com"}`, Allow, "unsafe curl"},
		{Unsafe, "write_file", `{"path":"a.txt","content":"hi"}`, Allow, "unsafe write_file"},
		{Unsafe, "fetch_url", `{"url":"https://example.com"}`, Allow, "unsafe fetch_url"},
		{Unsafe, "bash", `{"command":"rm -rf /"}`, Deny, "unsafe red line"},
		{Unsafe, "bash", `{"command":"shutdown -h now"}`, Deny, "unsafe shutdown"},
	}
	for _, tc := range cases {
		t.Run(tc.label, func(t *testing.T) {
			d := tc.mode.Decide(tc.tool, tc.args)
			if d.Verdict != tc.want {
				t.Fatalf("%s.Decide(%s, %s) = %v (reason %q), want %v", tc.mode, tc.tool, tc.args, d.Verdict, d.Reason, tc.want)
			}
			if d.Verdict == Deny && d.Reason == "" {
				t.Fatal("a denial must carry a reason")
			}
		})
	}
}

// TestAnswerReasons pins the three refusal wordings apart.
func TestAnswerReasons(t *testing.T) {
	if got := AnswerAllow.Reason(); got != "" {
		t.Fatalf("AnswerAllow.Reason() = %q, want empty", got)
	}
	got := []string{AnswerDeny.Reason(), AnswerCancel.Reason(), AnswerExpire.Reason()}
	if got[0] != ReasonDenied || got[1] != ReasonCancel || got[2] != ReasonExpire {
		t.Fatalf("reasons = %q", got)
	}
	seen := map[string]bool{}
	for _, r := range got {
		if r == "" {
			t.Fatal("a refusal reason must not be empty")
		}
		if seen[r] {
			t.Fatalf("reason %q is reused", r)
		}
		seen[r] = true
	}
}

// TestRefusalReasonCarriesThePersonsWords checks a denial with a reason sends
// the person's words back to the model with the denial, folded to one line
// and cut at 300 runes; a plain denial keeps the old wording.
func TestRefusalReasonCarriesThePersonsWords(t *testing.T) {
	if got := (Reply{Answer: AnswerAllow}).RefusalReason(); got != "" {
		t.Fatalf("allow refusal reason = %q, want empty", got)
	}
	if got := (Reply{Answer: AnswerDeny}).RefusalReason(); got != ReasonDenied {
		t.Fatalf("deny refusal reason = %q, want %q", got, ReasonDenied)
	}
	if got := (Reply{Answer: AnswerDenyWithReason, Reason: "  use the file tool\ninstead  "}).RefusalReason(); got != ReasonDenied+": use the file tool instead" {
		t.Fatalf("deny with reason = %q, want the denial and the person's words", got)
	}
	if got := (Reply{Answer: AnswerDenyWithReason, Reason: "   "}).RefusalReason(); got != ReasonDenied {
		t.Fatalf("blank reason = %q, want the plain denial wording", got)
	}
	if got := (Reply{Answer: AnswerDenyWithReason}).Reason; got != "" {
		t.Fatalf("Reply.Reason = %q, want empty", got)
	}
	long := strings.Repeat("长", 320)
	got := (Reply{Answer: AnswerDenyWithReason, Reason: long}).RefusalReason()
	if !strings.HasPrefix(got, ReasonDenied+": ") || !strings.HasSuffix(got, "…") {
		t.Fatalf("long reason = %q, want the denial prefix and an ellipsis", got)
	}
	if r := []rune(strings.TrimPrefix(got, ReasonDenied+": ")); len(r) != 301 {
		t.Fatalf("long reason kept %d runes, want 301 (300 plus the ellipsis)", len(r))
	}
}

// TestEveryAskNamesItsBasis checks every Ask decision says where it came
// from (a rule or the approval mode), so the dialog can always explain why it
// asks instead of falling back to "no rule recognized this call".
func TestEveryAskNamesItsBasis(t *testing.T) {
	root := t.TempDir()
	ws := sandbox.WorkspaceInfo{Root: root, Mode: sandbox.WorkspaceWrite}
	calls := []struct{ name, args string }{
		{"bash", `{"command":"echo hi"}`},
		{"bash", `{"command":"rm -rf /"}`},
		{"bash", `{"command":"git push --force origin main"}`},
		{"bash", `{"command":"powershell -Command \"[System.Windows.Forms.SendKeys]::SendWait('x')\""}`},
		{"bash", `{"command":"python -c \"open('a.txt','w').write('x')\""}`},
		{"write_file", `{"path":"a.txt","content":"x"}`},
		{"write_file", `{"path":"C:\\Windows\\System32\\x.dll","content":"x"}`},
		{"read_file", `{"path":".env"}`},
		{"read_file", `{"path":"C:\\Windows\\win.ini"}`},
		{"fetch_url", `{"url":"https://example.com"}`},
		{"fetch_url", `{"url":"https://example.com/?token=abc"}`},
		{"web_search", `{"query":"go"}`},
		{"mcp__srv__tool", `{}`},
		{"browser_eval", `{"script":"1+1"}`},
		{"memory_write", `{"scope":"global","name":"a","content":"b"}`},
		{"desktop_keyboard", `{"text":"hi"}`},
		{"request_tools", `{"servers":["s"]}`},
	}
	for _, m := range []Mode{Auto, AskAll} {
		for _, c := range calls {
			d := DecideCall(m, c.name, c.args, ws)
			if d.Verdict == Ask && d.Basis == BasisUnchecked {
				t.Errorf("%s %s in %s asks with no basis", c.name, c.args, m)
			}
		}
	}
}

// scriptedProvider answers each model call from a function, without a network.
type scriptedProvider struct {
	mu    sync.Mutex
	calls int
	seen  [][]*message.Message
	reply func(call int, messages []*message.Message) []*agent.ResponseUpdate
}

func (p *scriptedProvider) run(_ context.Context, messages []*message.Message, _ ...agent.Option) iter.Seq2[*agent.ResponseUpdate, error] {
	return func(yield func(*agent.ResponseUpdate, error) bool) {
		p.mu.Lock()
		p.calls++
		call := p.calls
		p.seen = append(p.seen, slices.Clone(messages))
		p.mu.Unlock()
		for _, u := range p.reply(call, messages) {
			if !yield(u, nil) {
				return
			}
		}
	}
}

// callOnceThenReply streams one function call on the first model call and a
// short answer afterwards.
func callOnceThenReply(callID, name, args string) func(int, []*message.Message) []*agent.ResponseUpdate {
	return func(call int, _ []*message.Message) []*agent.ResponseUpdate {
		if call == 1 {
			return []*agent.ResponseUpdate{{
				Role: message.RoleAssistant,
				Contents: []message.Content{
					&message.FunctionCallContent{CallID: callID, Name: name, Arguments: args},
				},
			}}
		}
		return []*agent.ResponseUpdate{{
			Role:     message.RoleAssistant,
			Contents: []message.Content{&message.TextContent{Text: "all done"}},
		}}
	}
}

// testTool builds a counting tool. When approvalRequired is set the tool is
// wrapped the way yy wraps write/exec/network tools.
func testTool(name, argName string, approvalRequired bool, calls *atomic.Int32) tool.Tool {
	ft := functool.MustNew(functool.Config{
		Name:        name,
		Description: "test tool " + name,
		ArgName:     argName,
	}, func(_ context.Context, arg string) (string, error) {
		calls.Add(1)
		return "ran " + name + ": " + arg, nil
	})
	if approvalRequired {
		return tool.ApprovalRequiredFunc(ft)
	}
	return ft
}

func testAgent(prov *scriptedProvider, mode Mode, tools []tool.Tool, onInvoke func(context.Context, Call)) *agent.Agent {
	return agent.New(agent.ProviderConfig{
		ProviderName: "test",
		Run:          prov.run,
		RunLoop:      toolautocall.New(toolautocall.Config{}),
	}, agent.Config{
		Name:  "test",
		Tools: tools,
		Middlewares: []agent.Middleware{
			Guard(GuardConfig{OnInvoke: onInvoke}),
			ToolApproval(func() Mode { return mode }),
		},
	})
}

// TestRedlineRefusedInEveryModeAndToolNotRun runs every red line in every mode
// through the real approval stack: the call is refused, no dialog opens, and
// the tool is never invoked.
func TestRedlineRefusedInEveryModeAndToolNotRun(t *testing.T) {
	for _, mode := range Modes {
		for _, rc := range policy.RedlineCases {
			t.Run(mode.String()+"/"+rc.Name, func(t *testing.T) {
				args, _ := json.Marshal(map[string]string{"command": rc.Command})
				var calls atomic.Int32
				prov := &scriptedProvider{reply: callOnceThenReply("call-1", "bash", string(args))}
				ag := testAgent(prov, mode, []tool.Tool{testTool("bash", "command", true, &calls)}, nil)
				asks := 0
				bridge := &Bridge{
					Mode: func() Mode { return mode },
					Ask: func(context.Context, Call) Reply {
						asks++
						return Reply{Answer: AnswerAllow}
					},
				}
				sess, err := ag.CreateSession(t.Context())
				if err != nil {
					t.Fatal(err)
				}
				if err := bridge.Run(t.Context(), ag, []agent.Option{agent.WithSession(sess), agent.Stream(true)}, []*message.Message{message.NewText("go")}, nil); err != nil {
					t.Fatalf("run: %v", err)
				}
				if n := calls.Load(); n != 0 {
					t.Fatalf("the tool ran %d times on a red line (%q)", n, rc.Command)
				}
				if asks != 0 {
					t.Fatalf("a red line opened the approval dialog %d times", asks)
				}
				// The refusal must reach the model as the tool result.
				if len(prov.seen) < 2 {
					t.Fatalf("the model was called %d times, want a follow-up after the refusal", len(prov.seen))
				}
				result := lastToolResult(prov.seen[len(prov.seen)-1])
				if result == "" {
					t.Fatal("the refusal did not reach the model as a tool result")
				}
				if !strings.Contains(result, "替代方案") {
					t.Fatalf("tool result %q does not carry the refusal", result)
				}
				if !strings.Contains(result, "must not be retried") {
					t.Fatalf("tool result %q does not tell the model not to retry", result)
				}
			})
		}
	}
}

// lastToolResult returns the text of the last FunctionResultContent in the
// messages a model call carried.
func lastToolResult(messages []*message.Message) string {
	out := ""
	for _, msg := range messages {
		if msg == nil {
			continue
		}
		for _, c := range msg.Contents {
			if fr, ok := c.(*message.FunctionResultContent); ok && fr != nil {
				out = fmt.Sprint(fr.Result)
			}
		}
	}
	return out
}

// sseTurn is one scripted model answer: text, or a single tool call.
type sseTurn struct {
	text     string
	callID   string
	toolName string
	toolArgs string
}

// sseServer scripts a chat-completions stream and records each request body.
type sseServer struct {
	mu     sync.Mutex
	turns  []sseTurn
	bodies []map[string]any
	idx    int
}

func newSSEServer(t *testing.T, turns ...sseTurn) (*sseServer, string) {
	t.Helper()
	rec := &sseServer{turns: turns}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var req map[string]any
		_ = json.Unmarshal(body, &req)
		rec.mu.Lock()
		rec.bodies = append(rec.bodies, req)
		i := rec.idx
		rec.idx++
		turn := sseTurn{text: "done"}
		if i < len(rec.turns) {
			turn = rec.turns[i]
		}
		rec.mu.Unlock()

		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		fl, _ := w.(http.Flusher)
		write := func(format string, args ...any) {
			fmt.Fprintf(w, format, args...)
			if fl != nil {
				fl.Flush()
			}
		}
		if turn.toolName != "" {
			write(`data: {"id":"1","object":"chat.completion.chunk","created":0,"model":"m","choices":[{"index":0,"delta":{"tool_calls":[{"index":0,"id":%q,"type":"function","function":{"name":%q,"arguments":%q}}]},"finish_reason":null}]}`+"\n\n",
				turn.callID, turn.toolName, turn.toolArgs)
			write(`data: {"id":"1","object":"chat.completion.chunk","created":0,"model":"m","choices":[{"index":0,"delta":{},"finish_reason":"tool_calls"}]}` + "\n\n")
		} else {
			write(`data: {"id":"1","object":"chat.completion.chunk","created":0,"model":"m","choices":[{"index":0,"delta":{"content":%q},"finish_reason":null}]}`+"\n\n", turn.text)
			write(`data: {"id":"1","object":"chat.completion.chunk","created":0,"model":"m","choices":[{"index":0,"delta":{},"finish_reason":"stop"}]}` + "\n\n")
		}
		write("data: [DONE]\n\n")
	}))
	t.Cleanup(srv.Close)
	return rec, srv.URL + "/v1"
}

// toolResults returns the contents of every role=tool message in a request.
func (s *sseServer) toolResults(body map[string]any) []string {
	var out []string
	msgs, _ := body["messages"].([]any)
	for _, m := range msgs {
		msg, _ := m.(map[string]any)
		if role, _ := msg["role"].(string); role != "tool" {
			continue
		}
		switch c := msg["content"].(type) {
		case string:
			out = append(out, c)
		case []any:
			var parts []string
			for _, p := range c {
				if pm, ok := p.(map[string]any); ok {
					if t, ok := pm["text"].(string); ok {
						parts = append(parts, t)
					}
				}
			}
			out = append(out, strings.Join(parts, ""))
		}
	}
	return out
}

// TestBridgeSSEEndToEnd drives the whole approval round-trip over a fake
// streaming provider: Run -> ToolApprovalRequestContent -> CreateResponse ->
// next Run -> tool result -> final answer.
func TestBridgeSSEEndToEnd(t *testing.T) {
	cases := []struct {
		name      string
		mode      Mode
		toolName  string
		argName   string
		argValue  string
		answer    Answer
		wantAsk   int
		wantCalls int32
		wantText  []string // substrings expected in the tool result
		// wantRefusal is the red-line code the bridge reports through
		// OnRefusal; empty means no refusal is reported.
		wantRefusal string
	}{
		{
			name: "auto safe bash runs without asking", mode: Auto,
			toolName: "bash", argName: "command", argValue: "ls -la",
			wantAsk: 0, wantCalls: 1, wantText: []string{"ran bash: ls -la"},
		},
		{
			name: "auto fetch_url runs without asking", mode: Auto,
			toolName: "fetch_url", argName: "url", argValue: "https://example.com",
			wantAsk: 0, wantCalls: 1, wantText: []string{"ran fetch_url: https://example.com"},
		},
		{
			name: "auto dangerous bash asks and is allowed", mode: Auto,
			toolName: "bash", argName: "command", argValue: "git push --force",
			answer: AnswerAllow, wantAsk: 1, wantCalls: 1, wantText: []string{"ran bash: git push --force"},
		},
		{
			name: "ask asks and a deny reaches the tool result", mode: AskAll,
			toolName: "bash", argName: "command", argValue: "ls -la",
			answer: AnswerDeny, wantAsk: 1, wantCalls: 0,
			wantText: []string{"must not be retried", ReasonDenied},
		},
		{
			name: "ask asks and a dismissed dialog is distinct", mode: AskAll,
			toolName: "bash", argName: "command", argValue: "ls -la",
			answer: AnswerCancel, wantAsk: 1, wantCalls: 0,
			wantText: []string{"must not be retried", ReasonCancel},
		},
		{
			name: "ask asks and an expired dialog is distinct", mode: AskAll,
			toolName: "bash", argName: "command", argValue: "ls -la",
			answer: AnswerExpire, wantAsk: 1, wantCalls: 0,
			wantText: []string{"must not be retried", ReasonExpire},
		},
		{
			name: "ask asks for a network call", mode: AskAll,
			toolName: "fetch_url", argName: "url", argValue: "https://example.com",
			answer: AnswerDeny, wantAsk: 1, wantCalls: 0,
			wantText: []string{"must not be retried", ReasonDenied},
		},
		{
			name: "ask asks for a local command too", mode: AskAll,
			toolName: "bash", argName: "command", argValue: "ls -la",
			answer: AnswerAllow, wantAsk: 1, wantCalls: 1, wantText: []string{"ran bash: ls -la"},
		},
		{
			name: "unsafe dangerous bash runs without asking", mode: Unsafe,
			toolName: "bash", argName: "command", argValue: "git push --force",
			wantAsk: 0, wantCalls: 1, wantText: []string{"ran bash: git push --force"},
		},
		{
			name: "unsafe still refuses a red line", mode: Unsafe,
			toolName: "bash", argName: "command", argValue: "rm -rf /",
			wantAsk: 0, wantCalls: 0, wantText: []string{"替代方案", "must not be retried"},
			wantRefusal: "IRREVERSIBLE_SYSTEM",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			args, _ := json.Marshal(map[string]string{tc.argName: tc.argValue})
			rec, baseURL := newSSEServer(t,
				sseTurn{callID: "call-1", toolName: tc.toolName, toolArgs: string(args)},
				sseTurn{text: "all done"},
			)
			var calls atomic.Int32
			tools := []tool.Tool{
				testTool("bash", "command", true, &calls),
				testTool("fetch_url", "url", true, &calls),
			}
			client := openai.NewClient(option.WithAPIKey("test"), option.WithBaseURL(baseURL))
			ag := openaiprovider.NewChatCompletionsAgent(client, openaiprovider.AgentConfig{
				Model:        "m",
				Instructions: "You are a test agent.",
				Config: agent.Config{
					Name:  "test",
					Tools: tools,
					Middlewares: []agent.Middleware{
						Guard(GuardConfig{}),
						ToolApproval(func() Mode { return tc.mode }),
					},
				},
			})
			sess, err := ag.CreateSession(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			var asked []Call
			var refusals []*policy.Prohibition
			bridge := &Bridge{
				Mode: func() Mode { return tc.mode },
				Ask: func(_ context.Context, call Call) Reply {
					asked = append(asked, call)
					return Reply{Answer: tc.answer}
				},
				OnRefusal: func(_ context.Context, _ Call, p *policy.Prohibition) {
					refusals = append(refusals, p)
				},
			}
			var texts []string
			err = bridge.Run(t.Context(), ag, []agent.Option{agent.WithSession(sess), agent.Stream(true)},
				[]*message.Message{message.NewText("go")},
				func(u *agent.ResponseUpdate) {
					for _, c := range u.Contents {
						if tc, ok := c.(*message.TextContent); ok && tc.Text != "" {
							texts = append(texts, tc.Text)
						}
					}
				})
			if err != nil {
				t.Fatalf("run: %v", err)
			}
			if len(asked) != tc.wantAsk {
				t.Fatalf("the dialog opened %d times, want %d", len(asked), tc.wantAsk)
			}
			if tc.wantRefusal == "" {
				if len(refusals) != 0 {
					t.Fatalf("the bridge reported %d refusals, want none", len(refusals))
				}
			} else if len(refusals) != 1 || refusals[0] == nil || refusals[0].Code != tc.wantRefusal {
				t.Fatalf("refusals = %v, want one %s", refusals, tc.wantRefusal)
			}
			if tc.wantAsk > 0 {
				if asked[0].Name != tc.toolName || asked[0].Arguments != string(args) {
					t.Fatalf("asked about %+v, want %s %s", asked[0], tc.toolName, args)
				}
				if !strings.Contains(asked[0].Label(), tc.argValue) && asked[0].Label() == "" {
					t.Fatalf("the dialog label %q is empty", asked[0].Label())
				}
			}
			if n := calls.Load(); n != tc.wantCalls {
				t.Fatalf("the tool ran %d times, want %d", n, tc.wantCalls)
			}
			if len(rec.bodies) < 2 {
				t.Fatalf("%d requests reached the model, want at least 2", len(rec.bodies))
			}
			results := rec.toolResults(rec.bodies[len(rec.bodies)-1])
			if len(results) == 0 {
				t.Fatalf("the follow-up request carried no tool result: %v", rec.bodies[len(rec.bodies)-1]["messages"])
			}
			joined := strings.Join(results, "\n")
			for _, want := range tc.wantText {
				if !strings.Contains(joined, want) {
					t.Fatalf("tool result %q does not contain %q", joined, want)
				}
			}
			if len(texts) == 0 || !strings.Contains(strings.Join(texts, ""), "all done") {
				t.Fatalf("streamed text = %q, want the final answer", texts)
			}
		})
	}
}

// TestGuardRefusesRedlineWithoutApprovalRequirement shows the function guard is
// a second line of defense: even a tool that is not marked approval-required
// cannot cross a red line.
func TestGuardRefusesRedlineWithoutApprovalRequirement(t *testing.T) {
	rec, baseURL := newSSEServer(t,
		sseTurn{callID: "call-1", toolName: "bash", toolArgs: `{"command":"rm -rf /"}`},
		sseTurn{text: "all done"},
	)
	var calls atomic.Int32
	client := openai.NewClient(option.WithAPIKey("test"), option.WithBaseURL(baseURL))
	ag := openaiprovider.NewChatCompletionsAgent(client, openaiprovider.AgentConfig{
		Model:        "m",
		Instructions: "You are a test agent.",
		Config: agent.Config{
			Name:  "test",
			Tools: []tool.Tool{testTool("bash", "command", false, &calls)},
			Middlewares: []agent.Middleware{
				Guard(GuardConfig{}),
				ToolApproval(func() Mode { return Auto }),
			},
		},
	})
	sess, err := ag.CreateSession(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	asked := 0
	bridge := &Bridge{
		Mode: func() Mode { return Auto },
		Ask: func(context.Context, Call) Reply {
			asked++
			return Reply{Answer: AnswerAllow}
		},
	}
	if err := bridge.Run(t.Context(), ag, []agent.Option{agent.WithSession(sess), agent.Stream(true)},
		[]*message.Message{message.NewText("go")}, nil); err != nil {
		t.Fatalf("run: %v", err)
	}
	if n := calls.Load(); n != 0 {
		t.Fatalf("the tool ran %d times, want 0", n)
	}
	if asked != 0 {
		t.Fatalf("the dialog opened %d times, want 0", asked)
	}
	if len(rec.bodies) < 2 {
		t.Fatalf("%d requests reached the model", len(rec.bodies))
	}
	results := rec.toolResults(rec.bodies[len(rec.bodies)-1])
	if joined := strings.Join(results, "\n"); !strings.Contains(joined, "替代方案") {
		t.Fatalf("tool result %q does not carry the refusal", joined)
	}
}

// TestGuardPreToolRefusesCall checks GuardConfig.PreTool runs before the tool
// executes: a blocked call never runs, its reason reaches the model as the
// tool result, and OnRuleRefusal reports it.
func TestGuardPreToolRefusesCall(t *testing.T) {
	var calls atomic.Int32
	args, _ := json.Marshal(map[string]string{"path": "secret.txt"})
	prov := &scriptedProvider{reply: callOnceThenReply("call-1", "read_file", string(args))}
	var refused []string
	ag := agent.New(agent.ProviderConfig{
		ProviderName: "test",
		Run:          prov.run,
		RunLoop:      toolautocall.New(toolautocall.Config{}),
	}, agent.Config{
		Name:  "test",
		Tools: []tool.Tool{testTool("read_file", "path", false, &calls)},
		Middlewares: []agent.Middleware{
			Guard(GuardConfig{
				PreTool: func(_ context.Context, toolName, toolArgs string) (string, bool) {
					if toolName == "read_file" && strings.Contains(toolArgs, "secret.txt") {
						return "the pre_tool hook refused: secret.txt is off limits", true
					}
					return "", false
				},
				OnRuleRefusal: func(_ context.Context, call Call, reason string) {
					refused = append(refused, call.Name+": "+reason)
				},
			}),
			ToolApproval(func() Mode { return Auto }),
		},
	})
	sess, err := ag.CreateSession(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	bridge := &Bridge{Mode: func() Mode { return Auto }}
	if err := bridge.Run(t.Context(), ag, []agent.Option{agent.WithSession(sess), agent.Stream(true)},
		[]*message.Message{message.NewText("go")}, nil); err != nil {
		t.Fatalf("run: %v", err)
	}
	if n := calls.Load(); n != 0 {
		t.Fatalf("the tool ran %d times, want 0", n)
	}
	if len(refused) != 1 || !strings.Contains(refused[0], "secret.txt is off limits") {
		t.Fatalf("refusals = %v, want one pre_tool refusal", refused)
	}
	if len(prov.seen) < 2 {
		t.Fatalf("the model was called %d times, want a follow-up after the refusal", len(prov.seen))
	}
	result := lastToolResult(prov.seen[len(prov.seen)-1])
	if !strings.Contains(result, "secret.txt is off limits") {
		t.Fatalf("tool result = %q, want the pre_tool reason", result)
	}
}

// TestGuardPostToolObservesResult checks GuardConfig.PostTool runs after the
// tool returns with its result, and cannot change what the model sees.
func TestGuardPostToolObservesResult(t *testing.T) {
	var calls atomic.Int32
	args, _ := json.Marshal(map[string]string{"path": "a.txt"})
	prov := &scriptedProvider{reply: callOnceThenReply("call-1", "read_file", string(args))}
	type seen struct {
		tool   string
		args   string
		result any
		err    error
	}
	var got []seen
	ag := agent.New(agent.ProviderConfig{
		ProviderName: "test",
		Run:          prov.run,
		RunLoop:      toolautocall.New(toolautocall.Config{}),
	}, agent.Config{
		Name:  "test",
		Tools: []tool.Tool{testTool("read_file", "path", false, &calls)},
		Middlewares: []agent.Middleware{
			Guard(GuardConfig{
				PostTool: func(_ context.Context, toolName, toolArgs string, result any, err error) {
					got = append(got, seen{tool: toolName, args: toolArgs, result: result, err: err})
				},
			}),
			ToolApproval(func() Mode { return Auto }),
		},
	})
	sess, err := ag.CreateSession(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	bridge := &Bridge{Mode: func() Mode { return Auto }}
	if err := bridge.Run(t.Context(), ag, []agent.Option{agent.WithSession(sess), agent.Stream(true)},
		[]*message.Message{message.NewText("go")}, nil); err != nil {
		t.Fatalf("run: %v", err)
	}
	if len(got) != 1 || got[0].tool != "read_file" || got[0].err != nil {
		t.Fatalf("post_tool saw %+v, want one successful read_file call", got)
	}
	if s, _ := got[0].result.(string); !strings.Contains(s, "ran read_file") {
		t.Fatalf("post_tool result = %v, want the tool's result", got[0].result)
	}
	if len(prov.seen) < 2 {
		t.Fatalf("the model was called %d times, want a follow-up after the tool result", len(prov.seen))
	}
	if result := lastToolResult(prov.seen[len(prov.seen)-1]); !strings.Contains(result, "ran read_file") {
		t.Fatalf("tool result = %q, want the tool's own result unchanged", result)
	}
}
