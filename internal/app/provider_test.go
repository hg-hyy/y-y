package app

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/egoist/mygo/ui"
)

// responsesTurn is one scripted Responses API answer: text or one function
// call. A non-zero status answers with that HTTP status and errBody instead
// of an event stream.
type responsesTurn struct {
	text    string
	call    *modelCall
	usage   *modelUsage
	status  int
	errBody string
}

// fakeResponses is a Responses API event stream that answers from a script
// and keeps every request path and body it received.
type fakeResponses struct {
	mu     sync.Mutex
	turns  []responsesTurn
	paths  []string
	bodies []map[string]any
	idx    int
}

func newFakeResponses(t *testing.T, turns ...responsesTurn) (*fakeResponses, string) {
	t.Helper()
	fr := &fakeResponses{turns: turns}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var req map[string]any
		_ = json.Unmarshal(body, &req)
		fr.mu.Lock()
		fr.paths = append(fr.paths, r.URL.Path)
		fr.bodies = append(fr.bodies, req)
		i := fr.idx
		fr.idx++
		turn := responsesTurn{text: "done"}
		if i < len(fr.turns) {
			turn = fr.turns[i]
		}
		fr.mu.Unlock()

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
		event := func(name string, payload any) {
			raw, _ := json.Marshal(payload)
			fmt.Fprintf(w, "event: %s\ndata: %s\n\n", name, raw)
			if fl != nil {
				fl.Flush()
			}
		}
		usage := func() map[string]any {
			u := map[string]any{}
			if turn.usage != nil {
				u["input_tokens"] = turn.usage.prompt
				u["input_tokens_details"] = map[string]any{"cached_tokens": turn.usage.cached}
				u["output_tokens"] = turn.usage.completion
				u["output_tokens_details"] = map[string]any{"reasoning_tokens": 0}
				u["total_tokens"] = turn.usage.prompt + turn.usage.completion
			}
			return u
		}
		completed := func(output []any) {
			resp := map[string]any{
				"id": "resp_1", "object": "response", "created_at": 1741892091,
				"status": "completed", "model": "m", "output": output,
			}
			if u := usage(); len(u) > 0 {
				resp["usage"] = u
			}
			event("response.completed", map[string]any{"type": "response.completed", "response": resp})
		}
		event("response.created", map[string]any{
			"type": "response.created",
			"response": map[string]any{
				"id": "resp_1", "object": "response", "created_at": 1741892091,
				"status": "in_progress", "model": "m", "output": []any{},
			},
		})
		if turn.call != nil {
			item := map[string]any{
				"type": "function_call", "id": "fc_1", "call_id": turn.call.id,
				"name": turn.call.name, "arguments": turn.call.args,
			}
			event("response.output_item.added", map[string]any{
				"type": "response.output_item.added", "output_index": 0, "item": item,
			})
			event("response.output_item.done", map[string]any{
				"type": "response.output_item.done", "output_index": 0, "item": item,
			})
			completed([]any{})
			return
		}
		event("response.output_item.added", map[string]any{
			"type": "response.output_item.added", "output_index": 0,
			"item": map[string]any{"type": "message", "id": "msg_1", "status": "in_progress", "role": "assistant", "content": []any{}},
		})
		event("response.content_part.added", map[string]any{
			"type": "response.content_part.added", "item_id": "msg_1", "output_index": 0, "content_index": 0,
			"part": map[string]any{"type": "output_text", "text": "", "annotations": []any{}},
		})
		event("response.output_text.delta", map[string]any{
			"type": "response.output_text.delta", "item_id": "msg_1", "output_index": 0, "content_index": 0,
			"delta": turn.text,
		})
		event("response.output_text.done", map[string]any{
			"type": "response.output_text.done", "item_id": "msg_1", "output_index": 0, "content_index": 0,
			"text": turn.text,
		})
		item := map[string]any{
			"type": "message", "id": "msg_1", "status": "completed", "role": "assistant",
			"content": []any{map[string]any{"type": "output_text", "text": turn.text, "annotations": []any{}}},
		}
		event("response.output_item.done", map[string]any{
			"type": "response.output_item.done", "output_index": 0, "item": item,
		})
		completed([]any{item})
	}))
	t.Cleanup(srv.Close)
	return fr, srv.URL + "/v1"
}

// requests is how many Responses calls the fake received.
func (fr *fakeResponses) requests() int {
	fr.mu.Lock()
	defer fr.mu.Unlock()
	return len(fr.bodies)
}

// bodyAt returns the i-th request body the fake received.
func (fr *fakeResponses) bodyAt(i int) map[string]any {
	fr.mu.Lock()
	defer fr.mu.Unlock()
	if i < 0 || i >= len(fr.bodies) {
		return nil
	}
	return fr.bodies[i]
}

// pathAt returns the i-th request path the fake received.
func (fr *fakeResponses) pathAt(i int) string {
	fr.mu.Lock()
	defer fr.mu.Unlock()
	if i < 0 || i >= len(fr.paths) {
		return ""
	}
	return fr.paths[i]
}

// inputItems returns the input array of a Responses request body.
func inputItems(body map[string]any) []map[string]any {
	var out []map[string]any
	items, _ := body["input"].([]any)
	for _, raw := range items {
		if m, ok := raw.(map[string]any); ok {
			out = append(out, m)
		}
	}
	return out
}

// inputText flattens the text of the user message items of a Responses body.
func inputText(body map[string]any) string {
	var sb strings.Builder
	for _, item := range inputItems(body) {
		if role, _ := item["role"].(string); role != "user" {
			continue
		}
		content, _ := item["content"].([]any)
		for _, raw := range content {
			if part, ok := raw.(map[string]any); ok {
				if text, ok := part["text"].(string); ok {
					sb.WriteString(text)
				}
			}
		}
	}
	return sb.String()
}

// responsesToolNames lists the function names of a Responses request's tools.
func responsesToolNames(body map[string]any) []string {
	var out []string
	tools, _ := body["tools"].([]any)
	for _, raw := range tools {
		if m, ok := raw.(map[string]any); ok {
			if name, _ := m["name"].(string); name != "" {
				out = append(out, name)
			}
		}
	}
	return out
}

// TestConfigAPISelection locks the api config spelling: empty and "chat" mean
// Chat Completions, "responses" (any case) means the Responses API.
func TestConfigAPISelection(t *testing.T) {
	for _, tc := range []struct {
		api       string
		responses bool
		label     string
	}{
		{"", false, "chat"},
		{"chat", false, "chat"},
		{"responses", true, "responses"},
		{" Responses ", true, "responses"},
		{"response", true, "responses"},
	} {
		cfg := config{API: tc.api}
		if got := cfg.apiResponses(); got != tc.responses {
			t.Errorf("api=%q: apiResponses() = %v, want %v", tc.api, got, tc.responses)
		}
		if got := cfg.apiLabel(); got != tc.label {
			t.Errorf("api=%q: apiLabel() = %q, want %q", tc.api, got, tc.label)
		}
	}
}

// TestResponsesAPITextAndToolRoundTrip runs a tool call through the real
// agent against a Responses API event stream: the request carries stream,
// store=false, instructions, tools and the transcript as input; the tool
// result goes back as function_call_output; the reply streams to the window
// and its usage lands in the transcript meter.
func TestResponsesAPITextAndToolRoundTrip(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "note.txt"), []byte("hello from responses\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	fr, baseURL := newFakeResponses(t,
		responsesTurn{call: &modelCall{id: "call_1", name: "read_file", args: `{"path":"note.txt"}`}},
		responsesTurn{text: "All done from Responses.", usage: &modelUsage{prompt: 26, completion: 10}},
	)
	a, tt := appInProject(t, dir, baseURL, boolPtr(true), func(cfg *config) {
		cfg.API = "responses"
	})
	sendAndWait(t, tt, a, "read note.txt")

	if got := fr.requests(); got != 2 {
		t.Fatalf("Responses requests = %d, want 2 (tool call, then answer)", got)
	}
	for i := 0; i < 2; i++ {
		if got := fr.pathAt(i); got != "/v1/responses" {
			t.Errorf("request %d path = %q, want /v1/responses", i, got)
		}
	}

	first := fr.bodyAt(0)
	if stream, _ := first["stream"].(bool); !stream {
		t.Errorf("request 1 stream = %v, want true", first["stream"])
	}
	if store, ok := first["store"].(bool); !ok || store {
		t.Errorf("request 1 store = %v (present=%v), want false", first["store"], ok)
	}
	instructions, _ := first["instructions"].(string)
	if !strings.Contains(instructions, "You are yy, a desktop coding and computer-use agent") {
		t.Errorf("request 1 instructions = %q", instructions)
	}
	if names := responsesToolNames(first); !hasString(names, "read_file") || !hasString(names, "fetch_url") {
		t.Errorf("request 1 tools = %v, want read_file and fetch_url", names)
	}
	if text := inputText(first); !strings.Contains(text, "read note.txt") {
		t.Errorf("request 1 input = %q, want the user prompt", text)
	}

	second := fr.bodyAt(1)
	if store, ok := second["store"].(bool); !ok || store {
		t.Errorf("request 2 store = %v (present=%v), want false", second["store"], ok)
	}
	if prev, _ := second["previous_response_id"].(string); prev != "" {
		t.Errorf("request 2 previous_response_id = %q, want none (stateless)", prev)
	}
	var sawCall, sawResult bool
	for _, item := range inputItems(second) {
		switch typ, _ := item["type"].(string); typ {
		case "function_call":
			if name, _ := item["name"].(string); name == "read_file" {
				sawCall = true
			}
		case "function_call_output":
			if callID, _ := item["call_id"].(string); callID == "call_1" {
				output, _ := item["output"].(string)
				if !strings.Contains(output, "hello from responses") {
					t.Errorf("function_call_output = %q, want the file content", output)
				}
				sawResult = true
			}
		}
	}
	if !sawCall {
		t.Errorf("request 2 has no function_call item: %v", inputItems(second))
	}
	if !sawResult {
		t.Errorf("request 2 has no function_call_output item for call_1: %v", inputItems(second))
	}
	if got := lastReplyText(a); got != "All done from Responses." {
		t.Errorf("reply = %q", got)
	}
	m := readMeta(t, a.cur.store)
	if m.InputTokens != 26 || m.OutputTokens != 10 {
		t.Errorf("meta tokens = in %d out %d, want 26/10", m.InputTokens, m.OutputTokens)
	}
}

// TestDoctorShowsAPI: /doctor names the API yy talks, chat by default and
// responses when the config asks for it.
func TestDoctorShowsAPI(t *testing.T) {
	for _, tc := range []struct {
		api  string
		want string
	}{
		{"", "Provider: openai (API: chat)"},
		{"responses", "Provider: openai (API: responses)"},
	} {
		t.Run(tc.want, func(t *testing.T) {
			isolateProfile(t)
			_, baseURL := newFakeModel(t, modelTurn{text: "should not be called"})
			a := newTestApp(t, config{BaseURL: baseURL, APIKey: "test", Model: "m", Theme: "dark", Approval: "auto", API: tc.api})
			tt := ui.NewTester(a.view, 1120, 760)
			defer tt.Close()
			tt.Frame()
			sendPrompt(t, tt, "/doctor")
			tt.Frame()
			if reply := lastReplyText(a); !strings.Contains(reply, tc.want) {
				t.Fatalf("/doctor reply %q lacks %q", reply, tc.want)
			}
		})
	}
}
