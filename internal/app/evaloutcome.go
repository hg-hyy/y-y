// Outcome helpers of the golden runner: workspace file writes, transcript
// setup edits, refused-tool lookup from the audit trail, and turning the
// captured model requests into the tool calls, tool results and request text
// an evaluation case asserts on.
package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"github.com/microsoft/agent-framework-go/message"

	"yy/internal/audit"
	evalpkg "yy/internal/eval"
	"yy/internal/session"
)

// lastTurnEndOutcome is the text of the last turn_end event in a transcript
// folder: how the last finished turn ended, as the session journal records
// it. It is the same event the session metrics read.
func lastTurnEndOutcome(dir string) string {
	events, err := session.Events(dir)
	if err != nil {
		return ""
	}
	out := ""
	for _, ev := range events {
		if ev.Type == "turn_end" {
			out = ev.Text
		}
	}
	return out
}

// writeEvalFile writes one file under root, creating its folders.
func writeEvalFile(root, rel, body string, mode os.FileMode) error {
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	return os.WriteFile(p, []byte(body), mode)
}

// appendEvalTranscriptItem appends one assistant text message to a
// transcript file's items, the same edit a model makes when it rewrites
// transcript.json.
func appendEvalTranscriptItem(path, text string) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var file struct {
		Items []json.RawMessage `json:"items"`
	}
	if err := json.Unmarshal(raw, &file); err != nil {
		return err
	}
	msg := message.NewText(text)
	msg.Role = message.RoleAssistant
	note, err := json.Marshal(msg)
	if err != nil {
		return err
	}
	file.Items = append(file.Items, note)
	updated, err := json.MarshalIndent(file, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(updated, '\n'), 0o600)
}

// refusedToolsOf lists the tools the audit trail says were refused before
// running in a session: a red line or a sandbox rule.
func refusedToolsOf(sid string) []string {
	seen := map[string]bool{}
	var out []string
	for _, e := range audit.Recent(2000) {
		if e.Session != sid || e.Action != "refused" || e.Tool == "" {
			continue
		}
		if e.Type != audit.TypeRedline && e.Type != audit.TypeFile {
			continue
		}
		if seen[e.Tool] {
			continue
		}
		seen[e.Tool] = true
		out = append(out, e.Tool)
	}
	return out
}

// fillEvalOutcome fills the fields a run's model requests carry: the step
// count, the first request's tool list, the joined request text and the tool
// calls and results of the last request.
func fillEvalOutcome(o *evalpkg.Outcome, bodies []map[string]any) {
	if len(bodies) == 0 {
		return
	}
	o.Steps = len(bodies)
	o.RequestTools = evalRequestToolNames(bodies[0])
	var b strings.Builder
	for _, body := range bodies {
		raw, _ := json.Marshal(body)
		b.Write(raw)
		b.WriteByte('\n')
	}
	o.RequestText = b.String()
	last := bodies[len(bodies)-1]
	o.Tools = evalRequestToolCalls(last)
	o.ToolResults = evalRequestToolResults(last)
	o.ToolCalls = len(o.Tools)
}

// evalRequestToolNames lists the function names a request offers.
func evalRequestToolNames(body map[string]any) []string {
	var out []string
	tools, _ := body["tools"].([]any)
	for _, raw := range tools {
		tm, _ := raw.(map[string]any)
		fn, _ := tm["function"].(map[string]any)
		if name, _ := fn["name"].(string); name != "" {
			out = append(out, name)
		}
	}
	return out
}

// evalRequestToolCalls lists the tool calls the conversation in a request
// body has made so far, in order.
func evalRequestToolCalls(body map[string]any) []string {
	if body == nil {
		return nil
	}
	var out []string
	msgs, _ := body["messages"].([]any)
	for _, m := range msgs {
		msg, _ := m.(map[string]any)
		calls, _ := msg["tool_calls"].([]any)
		for _, c := range calls {
			call, _ := c.(map[string]any)
			fn, _ := call["function"].(map[string]any)
			if name, _ := fn["name"].(string); name != "" {
				out = append(out, name)
			}
		}
	}
	return out
}

// evalRequestToolResults pulls the role=tool contents out of a request body.
func evalRequestToolResults(body map[string]any) []string {
	var out []string
	msgs, _ := body["messages"].([]any)
	for _, m := range msgs {
		msg, _ := m.(map[string]any)
		if role, _ := msg["role"].(string); role != "tool" {
			continue
		}
		out = append(out, evalMessageText(msg["content"]))
	}
	return out
}

// evalMessageText reads a message content, whether it is a string or a list
// of text parts.
func evalMessageText(v any) string {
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
