package orchestrator

import (
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"
)

// Span is one node of a correlated trace: a plan, a task, a subagent run or
// a compensation step. Spans share a TraceID and point at their parent, so a
// failure in one branch can be attributed to the plan and task that caused
// it.
type Span struct {
	TraceID  string            `json:"trace_id"`
	SpanID   string            `json:"span_id"`
	ParentID string            `json:"parent_id,omitempty"`
	Name     string            `json:"name"`
	Kind     string            `json:"kind,omitempty"`
	Role     string            `json:"role,omitempty"`
	TaskID   string            `json:"task_id,omitempty"`
	StartMS  int64             `json:"start_ms"`
	EndMS    int64             `json:"end_ms,omitempty"`
	Status   string            `json:"status,omitempty"`
	Attrs    map[string]string `json:"attrs,omitempty"`
}

// clone returns a deep copy of the span.
func (s Span) clone() Span {
	attrs := make(map[string]string, len(s.Attrs))
	for k, v := range s.Attrs {
		attrs[k] = v
	}
	if len(attrs) == 0 {
		attrs = nil
	}
	s.Attrs = attrs
	return s
}

// Trace collects the spans of one run. It is safe for concurrent use: task
// goroutines start and finish their own spans while others run.
type Trace struct {
	mu    sync.Mutex
	id    string
	now   func() time.Time
	seq   int
	spans []*Span
}

// NewTrace starts a trace with the given id (empty: generated from the
// clock). now may be nil for time.Now.
func NewTrace(id string, now func() time.Time) *Trace {
	if now == nil {
		now = time.Now
	}
	if strings.TrimSpace(id) == "" {
		id = fmt.Sprintf("trace-%x", now().UnixNano())
	}
	return &Trace{id: id, now: now}
}

// ID returns the trace id shared by all its spans.
func (t *Trace) ID() string { return t.id }

// Start opens a child span under parent (nil: a root span) and returns it.
// Callers finish it with Finish once the work is done.
func (t *Trace) Start(parent *Span, name, kind, role, taskID string) *Span {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.seq++
	sp := &Span{
		TraceID: t.id,
		SpanID:  fmt.Sprintf("s%d", t.seq),
		Name:    name,
		Kind:    kind,
		Role:    role,
		TaskID:  taskID,
		StartMS: t.now().UnixMilli(),
	}
	if parent != nil {
		sp.ParentID = parent.SpanID
	}
	t.spans = append(t.spans, sp)
	// Return a copy so the caller cannot race with other readers of t.spans.
	cp := sp.clone()
	return &cp
}

// Finish closes a span with a status and extra attributes. It matches the
// span by SpanID, so a caller holding a copy updates the stored span.
func (t *Trace) Finish(sp *Span, status string, attrs map[string]string) {
	if sp == nil {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, s := range t.spans {
		if s.SpanID != sp.SpanID {
			continue
		}
		s.EndMS = t.now().UnixMilli()
		s.Status = status
		if len(attrs) > 0 {
			if s.Attrs == nil {
				s.Attrs = map[string]string{}
			}
			for k, v := range attrs {
				s.Attrs[k] = v
			}
		}
		sp.EndMS = s.EndMS
		sp.Status = status
		return
	}
}

// Spans returns copies of every span in start order.
func (t *Trace) Spans() []Span {
	t.mu.Lock()
	defer t.mu.Unlock()
	out := make([]Span, 0, len(t.spans))
	for _, s := range t.spans {
		out = append(out, s.clone())
	}
	return out
}

// JSONLines renders the trace as one JSON object per line (JSONL), the form
// appended to the chat's spans file.
func (t *Trace) JSONLines() []byte {
	var b strings.Builder
	for _, s := range t.Spans() {
		data, err := json.Marshal(s)
		if err != nil {
			continue
		}
		b.Write(data)
		b.WriteByte('\n')
	}
	return []byte(b.String())
}

// Render draws the trace as an indented text tree: one line per span with
// its kind, status, role, task and duration, children under their parent.
func (t *Trace) Render() string {
	spans := t.Spans()
	children := map[string][]Span{}
	var roots []Span
	for _, s := range spans {
		if s.ParentID == "" {
			roots = append(roots, s)
			continue
		}
		children[s.ParentID] = append(children[s.ParentID], s)
	}
	var b strings.Builder
	var walk func(s Span, depth int)
	walk = func(s Span, depth int) {
		b.WriteString(strings.Repeat("  ", depth))
		b.WriteString(s.Name)
		b.WriteString(" [")
		if s.Status != "" {
			b.WriteString(s.Status)
		} else {
			b.WriteString("open")
		}
		b.WriteString("]")
		if s.Role != "" {
			b.WriteString(" role=" + s.Role)
		}
		if s.TaskID != "" {
			b.WriteString(" task=" + s.TaskID)
		}
		if s.EndMS > 0 && s.StartMS > 0 {
			b.WriteString(fmt.Sprintf(" %dms", s.EndMS-s.StartMS))
		}
		if len(s.Attrs) > 0 {
			keys := make([]string, 0, len(s.Attrs))
			for k := range s.Attrs {
				keys = append(keys, k)
			}
			sortStrings(keys)
			for _, k := range keys {
				b.WriteString(" " + k + "=" + s.Attrs[k])
			}
		}
		b.WriteByte('\n')
		for _, c := range children[s.SpanID] {
			walk(c, depth+1)
		}
	}
	for _, r := range roots {
		walk(r, 0)
	}
	return b.String()
}

// sortStrings is a tiny insertion sort so the package stays stdlib-only with
// deterministic attribute order (sort.Strings works too; kept local to avoid
// importing sort in two files).
func sortStrings(s []string) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j] < s[j-1]; j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
}
