// The minimal result envelope for delegated research: status, evidence
// references with the time they were read, usage, the tool calls made and
// errors. The subagent's report stays the readable body of the tool result;
// the envelope is the header line above it and the JSON stored in the
// research record, so a downstream reader can tell what was checked, what it
// cost and whether anything failed without parsing prose.

package app

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/microsoft/agent-framework-go/agent"

	"yy/internal/tools"
)

const (
	// evidenceTextMax is how many evidence references the readable envelope
	// line shows; the rest are summarized as "(+N more)" and all of them
	// stay in the record JSON.
	evidenceTextMax = 6
	// evidenceCollectorMax bounds the evidence kept for one subagent run.
	evidenceCollectorMax = 20
	// evidenceRefMaxRunes bounds one stored reference (a path or URL).
	evidenceRefMaxRunes = 160
	// evidenceShownMaxRunes bounds one reference as shown in the text line.
	evidenceShownMaxRunes = 100
)

// envelopeUsage is a point-in-time copy of a limiter's usage counters: model
// calls, input and output tokens, and cost in micro-dollars.
type envelopeUsage struct {
	ModelCalls   int   `json:"model_calls"`
	InputTokens  int64 `json:"input_tokens"`
	OutputTokens int64 `json:"output_tokens"`
	CostMicros   int64 `json:"cost_micros,omitempty"`
}

// addUsage returns a plus b.
func addUsage(a, b envelopeUsage) envelopeUsage {
	return envelopeUsage{
		ModelCalls:   a.ModelCalls + b.ModelCalls,
		InputTokens:  a.InputTokens + b.InputTokens,
		OutputTokens: a.OutputTokens + b.OutputTokens,
		CostMicros:   a.CostMicros + b.CostMicros,
	}
}

// evidenceRef is one reference a subagent consulted: the tool, what it read
// (a path, URL, query or memory name) and when it read it (RFC 3339 UTC).
type evidenceRef struct {
	Tool string `json:"tool"`
	Ref  string `json:"ref"`
	At   string `json:"at"`
}

// resultEnvelope is the structured result of one research run or one fanout
// call. A fanout envelope carries its branches in Items and their summed
// usage at the top.
type resultEnvelope struct {
	Kind      string           `json:"kind"`
	Status    string           `json:"status"`
	Model     string           `json:"model,omitempty"`
	ToolCalls int              `json:"tool_calls"`
	Tools     []string         `json:"tools,omitempty"`
	Evidence  []evidenceRef    `json:"evidence,omitempty"`
	Usage     envelopeUsage    `json:"usage"`
	Errors    []string         `json:"errors,omitempty"`
	ElapsedMS int64            `json:"elapsed_ms"`
	Chars     int              `json:"chars,omitempty"`
	Truncated bool             `json:"truncated,omitempty"`
	Items     []resultEnvelope `json:"items,omitempty"`
	// TaskID, Role and TraceID tie the envelope to its task contract, the
	// role that produced it and the trace of its plan.
	TaskID  string `json:"task_id,omitempty"`
	Role    string `json:"role,omitempty"`
	TraceID string `json:"trace_id,omitempty"`
}

// evidenceCollector records the tool calls a subagent actually made (after
// the read-only gate and the call budget allowed them) and turns the
// reference-bearing ones into evidence entries. It is safe for concurrent
// use, though one subagent calls tools one at a time.
type evidenceCollector struct {
	mu    sync.Mutex
	refs  []evidenceRef
	seen  map[string]bool
	tools []string
	now   func() time.Time
}

func newEvidenceCollector() *evidenceCollector {
	return &evidenceCollector{seen: map[string]bool{}, now: time.Now}
}

// record notes one executed tool call: its name joins the call list and, when
// the tool reads a named thing (file, URL, query, memory note), a deduped
// evidence reference is kept with the time it was read.
func (c *evidenceCollector) record(name, args string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.tools = append(c.tools, name)
	ref := evidenceRefOf(name, args)
	if ref == "" {
		return
	}
	if utf8.RuneCountInString(ref) > evidenceRefMaxRunes {
		ref = string([]rune(ref)[:evidenceRefMaxRunes]) + "…"
	}
	key := name + "\x00" + ref
	if c.seen[key] || len(c.refs) >= evidenceCollectorMax {
		return
	}
	c.seen[key] = true
	c.refs = append(c.refs, evidenceRef{Tool: name, Ref: ref, At: c.now().UTC().Format(time.RFC3339)})
}

// snapshot returns copies of the evidence and tool-call list so far.
func (c *evidenceCollector) snapshot() ([]evidenceRef, []string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]evidenceRef(nil), c.refs...), append([]string(nil), c.tools...)
}

// evidenceMiddleware records every tool call that reaches the subagent's
// tools: it sits inside the read-only gate and the call budget, so a refused
// or over-budget call is never counted as evidence.
func evidenceMiddleware(c *evidenceCollector) agent.Middleware {
	return agent.Hooks{Function: func(next func(context.Context) (any, error), ctx context.Context, inv *agent.FunctionInvocationContext) (any, error) {
		if inv != nil && inv.Function != nil && c != nil {
			c.record(inv.Function.Name(), inv.Arguments)
		}
		return next(ctx)
	}}
}

// evidenceRefOf extracts the thing a read-only tool call consulted from its
// JSON arguments: the path for read_file, the pattern (and folder) for rg,
// the URL for fetch_url, the query for web_search, the note for memory_read.
// Tools without a named reference (calculate, now) return "".
func evidenceRefOf(name, args string) string {
	switch name {
	case "read_file":
		var in tools.ReadInput
		if json.Unmarshal([]byte(args), &in) == nil {
			return strings.TrimSpace(in.Path)
		}
	case "rg":
		var in tools.RGInput
		if json.Unmarshal([]byte(args), &in) == nil {
			p := strings.TrimSpace(in.Pattern)
			if p == "" {
				return ""
			}
			if in.Path != "" {
				p += " in " + strings.TrimSpace(in.Path)
			}
			return p
		}
	case "fetch_url":
		var in struct {
			URL string `json:"url"`
		}
		if json.Unmarshal([]byte(args), &in) == nil {
			return strings.TrimSpace(in.URL)
		}
	case "web_search":
		var in tools.SearchInput
		if json.Unmarshal([]byte(args), &in) == nil {
			return strings.TrimSpace(in.Query)
		}
	case "search_chats":
		var in tools.ChatSearchInput
		if json.Unmarshal([]byte(args), &in) == nil {
			if q := strings.TrimSpace(in.Query); q != "" {
				return q
			}
			return strings.TrimSpace(in.ChatID)
		}
	case "memory_read":
		var in memoryReadInput
		if json.Unmarshal([]byte(args), &in) == nil {
			if in.Name == "" {
				return ""
			}
			if in.Scope != "" {
				return "memory:" + in.Scope + "/" + in.Name
			}
			return "memory:" + in.Name
		}
	case "memory_search":
		var in memorySearchInput
		if json.Unmarshal([]byte(args), &in) == nil {
			if in.Query == "" {
				return ""
			}
			return "memory search: " + in.Query
		}
	case "memory_list":
		var in memoryListInput
		if json.Unmarshal([]byte(args), &in) == nil {
			if in.Scope != "" {
				return "memory list: " + in.Scope
			}
			return "memory list"
		}
	}
	return ""
}

// envelope builds the structured envelope for one subagent run.
func (o researchOutcome) envelope(kind string) resultEnvelope {
	env := resultEnvelope{
		Kind:      kind,
		Status:    o.status,
		Model:     o.model,
		ToolCalls: len(o.tools),
		Tools:     o.tools,
		Evidence:  o.evidence,
		Usage:     o.usage,
		ElapsedMS: o.elapsed.Milliseconds(),
		Chars:     o.chars,
		Truncated: o.truncated,
		TaskID:    o.taskID,
		Role:      o.role,
		TraceID:   o.traceID,
	}
	if o.status != "ok" && o.errText != "" {
		env.Errors = []string{o.errText}
	}
	return env
}

// envelopeHeader is the one-line readable envelope: status, model, tool
// calls, evidence count, usage and time.
func envelopeHeader(env resultEnvelope) string {
	parts := []string{"status: " + env.Status}
	if env.Model != "" {
		parts = append(parts, "model: "+env.Model)
	}
	parts = append(parts,
		fmt.Sprintf("tool calls: %d", env.ToolCalls),
		fmt.Sprintf("evidence: %d", len(env.Evidence)),
		"usage: "+usageText(env.Usage),
		shortElapsed(env.ElapsedMS),
	)
	if env.Truncated {
		parts = append(parts, "truncated")
	}
	return strings.Join(parts, " · ")
}

// usageText formats usage as "120 in / 15 out tokens" plus the cost when the
// model table priced it; when the provider reported no usage at all it says
// so instead of printing zeros.
func usageText(u envelopeUsage) string {
	if u.ModelCalls == 0 && u.InputTokens == 0 && u.OutputTokens == 0 && u.CostMicros == 0 {
		return "not reported"
	}
	s := fmt.Sprintf("%d in / %d out tokens", u.InputTokens, u.OutputTokens)
	if u.CostMicros > 0 {
		s += ", " + fmtUsageCost(u.CostMicros)
	}
	return s
}

// shortElapsed formats an elapsed time in milliseconds the way the fanout
// headers already show durations.
func shortElapsed(ms int64) string {
	return (time.Duration(ms) * time.Millisecond).Round(time.Millisecond).String()
}

// evidenceLine renders the evidence references of one run as a single
// readable line: "evidence: read_file a.go @ 10:00:01Z; fetch_url https://…".
// It returns "" when there is no evidence.
func evidenceLine(refs []evidenceRef) string {
	if len(refs) == 0 {
		return ""
	}
	shown := refs
	if len(shown) > evidenceTextMax {
		shown = shown[:evidenceTextMax]
	}
	parts := make([]string, 0, len(shown))
	for _, r := range shown {
		s := r.Tool + " " + oneLineText(r.Ref, evidenceShownMaxRunes)
		if t := shortClock(r.At); t != "" {
			s += " @ " + t
		}
		parts = append(parts, s)
	}
	line := "evidence: " + strings.Join(parts, "; ")
	if extra := len(refs) - len(shown); extra > 0 {
		line += fmt.Sprintf(" (+%d more)", extra)
	}
	return line
}

// shortClock turns an RFC 3339 timestamp into a short UTC clock ("10:00:01Z");
// anything unparsable is returned as is.
func shortClock(at string) string {
	t, err := time.Parse(time.RFC3339, at)
	if err != nil {
		return at
	}
	return t.UTC().Format("15:04:05Z")
}
