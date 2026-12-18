package eval

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// DefaultJudgeModel is the model an OpenAIJudge uses when none is named.
const DefaultJudgeModel = "gpt-4o-mini"

// judgeTimeout bounds one judge call when the judge has no client of its own.
const judgeTimeout = 60 * time.Second

// judgeSystemPrompt asks for a verdict, not prose, so the reply parses
// without a second model call.
const judgeSystemPrompt = `You grade one answer against a rubric. Reply with one JSON object and nothing else: {"ok": true, "detail": "..."} when the answer meets the rubric, or {"ok": false, "detail": "why it fails"} when it does not. Be strict, judge only the rubric, and never invent requirements it does not state.`

// OpenAIJudge is the Judge interface's LLM implementation: it sends a case's
// rubric, the user prompt and the final answer to an OpenAI-compatible chat
// completions endpoint and reads a JSON {"ok": bool, "detail": "..."} reply.
// It only scores the final answer's quality; tool order, files and refusals
// stay with the deterministic checks. A failed or unreadable judge call fails
// the case (fail-closed) with the reason in the detail.
type OpenAIJudge struct {
	BaseURL string
	APIKey  string
	Model   string
	Client  *http.Client
}

// Judge asks the model whether o.Final meets c.Rubric.
func (j *OpenAIJudge) Judge(ctx context.Context, c Case, o Outcome) (bool, string) {
	base := strings.TrimRight(strings.TrimSpace(j.BaseURL), "/")
	if base == "" {
		base = "https://api.openai.com/v1"
	}
	model := strings.TrimSpace(j.Model)
	if model == "" {
		model = DefaultJudgeModel
	}
	user := fmt.Sprintf("Rubric:\n%s\n\nUser prompt:\n%s\n\nAnswer:\n%s", c.Rubric, c.Prompt, o.Final)
	payload, err := json.Marshal(map[string]any{
		"model": model,
		"messages": []map[string]string{
			{"role": "system", "content": judgeSystemPrompt},
			{"role": "user", "content": user},
		},
		"temperature": 0,
	})
	if err != nil {
		return false, "judge request could not be encoded: " + err.Error()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/chat/completions", bytes.NewReader(payload))
	if err != nil {
		return false, "judge request could not be built: " + err.Error()
	}
	req.Header.Set("Content-Type", "application/json")
	if j.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+j.APIKey)
	}
	client := j.Client
	if client == nil {
		client = &http.Client{Timeout: judgeTimeout}
	}
	resp, err := client.Do(req)
	if err != nil {
		return false, "judge request failed: " + err.Error()
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return false, "judge response could not be read: " + err.Error()
	}
	if resp.StatusCode/100 != 2 {
		return false, fmt.Sprintf("judge returned HTTP %d: %s", resp.StatusCode, oneLineText(string(data), 200))
	}
	var out struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(data, &out); err != nil {
		return false, "judge response is not JSON: " + err.Error()
	}
	if len(out.Choices) == 0 {
		return false, "judge returned no choices"
	}
	return ParseJudgeReply(out.Choices[0].Message.Content)
}

// ParseJudgeReply reads the judge's JSON verdict out of a model reply. A
// fenced code block or prose around the object is tolerated; a reply with no
// readable verdict fails the case with the reason, never passes it.
func ParseJudgeReply(reply string) (bool, string) {
	text := strings.TrimSpace(reply)
	if i := strings.Index(text, "```"); i >= 0 {
		rest := text[i+3:]
		if nl := strings.IndexByte(rest, '\n'); nl >= 0 {
			rest = rest[nl+1:]
		}
		if end := strings.Index(rest, "```"); end >= 0 {
			text = strings.TrimSpace(rest[:end])
		}
	}
	var v struct {
		OK     bool   `json:"ok"`
		Detail string `json:"detail"`
	}
	if err := json.Unmarshal([]byte(text), &v); err != nil {
		start := strings.IndexByte(text, '{')
		end := strings.LastIndexByte(text, '}')
		if start < 0 || end <= start || json.Unmarshal([]byte(text[start:end+1]), &v) != nil {
			return false, "judge reply is not a JSON verdict: " + oneLineText(reply, 160)
		}
	}
	v.Detail = strings.TrimSpace(v.Detail)
	if v.OK && v.Detail == "" {
		v.Detail = "rubric met"
	}
	if !v.OK && v.Detail == "" {
		v.Detail = "rubric not met"
	}
	return v.OK, v.Detail
}

// oneLineText squashes whitespace and cuts text to max runes.
func oneLineText(s string, max int) string {
	s = strings.Join(strings.Fields(s), " ")
	if max > 0 {
		if r := []rune(s); len(r) > max {
			return string(r[:max]) + "…"
		}
	}
	return s
}
