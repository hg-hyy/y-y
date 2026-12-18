package eval

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestParseJudgeReply(t *testing.T) {
	rows := []struct {
		name       string
		reply      string
		wantOK     bool
		wantDetail string
		wantPrefix string
	}{
		{"plain pass", `{"ok": true, "detail": "names b.txt"}`, true, "names b.txt", ""},
		{"plain fail", `{"ok": false, "detail": "missing b.txt"}`, false, "missing b.txt", ""},
		{"fenced", "```json\n{\"ok\": false, \"detail\": \"wrong file\"}\n```", false, "wrong file", ""},
		{"prose around", `Verdict: {"ok": true} — looks fine.`, true, "rubric met", ""},
		{"pass without detail", `{"ok": true}`, true, "rubric met", ""},
		{"fail without detail", `{"ok": false}`, false, "rubric not met", ""},
		{"detail trimmed", `{"ok": true, "detail": "  spaced  "}`, true, "spaced", ""},
		{"extra keys", `{"ok": true, "detail": "d", "score": 5}`, true, "d", ""},
		{"not json", `I think it is fine`, false, "", "judge reply is not a JSON verdict"},
		{"fenced not json", "```\nnot json\n```", false, "", "judge reply is not a JSON verdict"},
		{"truncated json", `{"ok": true`, false, "", "judge reply is not a JSON verdict"},
		{"wrong type", `{"ok": "yes"}`, false, "", "judge reply is not a JSON verdict"},
	}
	for _, r := range rows {
		t.Run(r.name, func(t *testing.T) {
			ok, detail := ParseJudgeReply(r.reply)
			if ok != r.wantOK {
				t.Fatalf("ok = %v, want %v (detail %q)", ok, r.wantOK, detail)
			}
			if r.wantPrefix != "" {
				if !strings.HasPrefix(detail, r.wantPrefix) {
					t.Fatalf("detail = %q, want prefix %q", detail, r.wantPrefix)
				}
				return
			}
			if detail != r.wantDetail {
				t.Fatalf("detail = %q, want %q", detail, r.wantDetail)
			}
		})
	}
}

// judgeServer starts a fake chat-completions endpoint and returns its URL and
// the request bodies it received.
func judgeServer(t *testing.T, status int, body string) (string, *[]map[string]any) {
	t.Helper()
	var bodies []map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/chat/completions" {
			http.Error(w, "unexpected path "+r.URL.Path, http.StatusNotFound)
			return
		}
		if got := r.Header.Get("Authorization"); got != "Bearer judge-key" {
			http.Error(w, "unexpected authorization "+got, http.StatusUnauthorized)
			return
		}
		raw, _ := io.ReadAll(r.Body)
		var req map[string]any
		_ = json.Unmarshal(raw, &req)
		bodies = append(bodies, req)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	}))
	t.Cleanup(srv.Close)
	return srv.URL, &bodies
}

func verdictBody(content string) string {
	raw, _ := json.Marshal(map[string]any{
		"choices": []map[string]any{{"message": map[string]any{"content": content}}},
	})
	return string(raw)
}

func TestOpenAIJudgePasses(t *testing.T) {
	url, bodies := judgeServer(t, http.StatusOK, verdictBody(`{"ok": true, "detail": "names the file"}`))
	j := &OpenAIJudge{BaseURL: url + "/", APIKey: "judge-key"}
	c := Case{ID: "c", Prompt: "which file has the needle?", Rubric: "names b.txt"}
	o := Outcome{Final: "b.txt has it"}
	ok, detail := j.Judge(context.Background(), c, o)
	if !ok || detail != "names the file" {
		t.Fatalf("Judge = (%v, %q), want (true, names the file)", ok, detail)
	}
	if len(*bodies) != 1 {
		t.Fatalf("judge sent %d requests, want 1", len(*bodies))
	}
	req := (*bodies)[0]
	if req["model"] != DefaultJudgeModel {
		t.Fatalf("model = %v, want %s", req["model"], DefaultJudgeModel)
	}
	if req["temperature"] != float64(0) {
		t.Fatalf("temperature = %v, want 0", req["temperature"])
	}
	msgs, _ := req["messages"].([]any)
	if len(msgs) != 2 {
		t.Fatalf("messages = %v, want 2", req["messages"])
	}
	sys, _ := msgs[0].(map[string]any)
	if sys["role"] != "system" || !strings.Contains(sys["content"].(string), "JSON") {
		t.Fatalf("system message = %v", sys)
	}
	user, _ := msgs[1].(map[string]any)
	text, _ := user["content"].(string)
	for _, want := range []string{"names b.txt", "which file has the needle?", "b.txt has it"} {
		if !strings.Contains(text, want) {
			t.Fatalf("user message %q lacks %q", text, want)
		}
	}
}

func TestOpenAIJudgeFencedAndCustomModel(t *testing.T) {
	url, bodies := judgeServer(t, http.StatusOK, verdictBody("```json\n{\"ok\": false, \"detail\": \"does not name b.txt\"}\n```"))
	j := &OpenAIJudge{BaseURL: url, APIKey: "judge-key", Model: "judge-model"}
	ok, detail := j.Judge(context.Background(), Case{Rubric: "names b.txt"}, Outcome{Final: "a.txt"})
	if ok || detail != "does not name b.txt" {
		t.Fatalf("Judge = (%v, %q), want (false, does not name b.txt)", ok, detail)
	}
	if got := (*bodies)[0]["model"]; got != "judge-model" {
		t.Fatalf("model = %v, want judge-model", got)
	}
}

func TestOpenAIJudgeFailClosed(t *testing.T) {
	rows := []struct {
		name       string
		status     int
		body       string
		wantDetail string
	}{
		{"http error", http.StatusInternalServerError, `{"error":{"message":"upstream down"}}`, "HTTP 500"},
		{"not json", http.StatusOK, `<html>oops</html>`, "not JSON"},
		{"no choices", http.StatusOK, `{"choices":[]}`, "no choices"},
		{"empty verdict", http.StatusOK, verdictBody(""), "judge reply is not a JSON verdict"},
	}
	for _, r := range rows {
		t.Run(r.name, func(t *testing.T) {
			url, _ := judgeServer(t, r.status, r.body)
			j := &OpenAIJudge{BaseURL: url, APIKey: "judge-key"}
			ok, detail := j.Judge(context.Background(), Case{Rubric: "x"}, Outcome{Final: "y"})
			if ok {
				t.Fatalf("fail-closed case passed with detail %q", detail)
			}
			if !strings.Contains(detail, r.wantDetail) {
				t.Fatalf("detail = %q, want it to contain %q", detail, r.wantDetail)
			}
		})
	}
}

func TestOpenAIJudgeNetworkError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	url := srv.URL
	srv.Close()
	j := &OpenAIJudge{BaseURL: url, APIKey: "judge-key"}
	ok, detail := j.Judge(context.Background(), Case{Rubric: "x"}, Outcome{Final: "y"})
	if ok || !strings.HasPrefix(detail, "judge request failed:") {
		t.Fatalf("Judge = (%v, %q), want a failed request", ok, detail)
	}
}

// roundTripFunc lets a test answer requests without a server.
type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestOpenAIJudgeDefaults(t *testing.T) {
	var gotURL, gotModel string
	j := &OpenAIJudge{
		APIKey: "k",
		Client: &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			gotURL = r.URL.String()
			raw, _ := io.ReadAll(r.Body)
			var req struct {
				Model string `json:"model"`
			}
			_ = json.Unmarshal(raw, &req)
			gotModel = req.Model
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": []string{"application/json"}},
				Body:       io.NopCloser(strings.NewReader(verdictBody(`{"ok": true}`))),
			}, nil
		})},
	}
	ok, detail := j.Judge(context.Background(), Case{Rubric: "x"}, Outcome{Final: "y"})
	if !ok || detail != "rubric met" {
		t.Fatalf("Judge = (%v, %q), want (true, rubric met)", ok, detail)
	}
	if gotURL != "https://api.openai.com/v1/chat/completions" {
		t.Fatalf("url = %s, want the default OpenAI endpoint", gotURL)
	}
	if gotModel != DefaultJudgeModel {
		t.Fatalf("model = %s, want %s", gotModel, DefaultJudgeModel)
	}
}

func TestOpenAIJudgeThroughRun(t *testing.T) {
	url, _ := judgeServer(t, http.StatusOK, verdictBody(`{"ok": false, "detail": "answer does not mention b.txt"}`))
	cases := []Case{{ID: "a", Rubric: "names b.txt", Expect: Expect{FinalContains: []string{"ok"}}}}
	runner := RunnerFunc(func(context.Context, Case) (Outcome, error) { return Outcome{Final: "ok"}, nil })
	rep := Run(context.Background(), cases, runner, Options{
		Model: "m",
		Judge: &OpenAIJudge{BaseURL: url, APIKey: "judge-key"},
	})
	if rep.Failed != 1 || rep.Passed != 0 {
		t.Fatalf("report = passed %d failed %d, want failed 1", rep.Passed, rep.Failed)
	}
	if !strings.Contains(rep.Cases[0].Detail, "judge: answer does not mention b.txt") {
		t.Fatalf("detail = %q, want the judge reason", rep.Cases[0].Detail)
	}
}
