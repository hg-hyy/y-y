// The four discipline metrics of the memory/token design: tokens per
// successful task (TPST), cache hit rate, retrieval hit rate and rule
// violations per 100 tasks. Each turn appends one turn_stats line to the
// session journal; the first message of a session appends the names of the
// memory notes its <memory> block injected, and the memory tools append the
// names they opened. The usage page reads those lines, so the numbers come
// from what happened, not from an estimate.
package app

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"yy/internal/audit"
	"yy/internal/memory"
	"yy/internal/session"
	"yy/internal/transcript"
)

// Journal event types the metrics read.
const (
	eventTurnStats      = "turn_stats"
	eventMemoryInjected = "memory_injected"
	eventMemoryUsed     = "memory_used"
)

// turnStat is one finished turn's record in the session journal.
type turnStat struct {
	Outcome   string `json:"outcome"`
	Model     string `json:"model"`
	Project   bool   `json:"project,omitempty"`
	Input     int64  `json:"input"`
	Output    int64  `json:"output"`
	Cached    int64  `json:"cached"`
	ElapsedMS int64  `json:"elapsed_ms"`
	Tools     int    `json:"tools"`
	// ModelMS and ToolMS split the turn's elapsed time into the time spent
	// in model calls and in tool calls, so the usage page can show where the
	// time went.
	ModelMS int64 `json:"model_ms,omitempty"`
	ToolMS  int64 `json:"tool_ms,omitempty"`
}

// usageSince is what a run spent between two snapshots of the session meta:
// the token and cost deltas, and how long it took.
func usageSince(before, after transcript.Meta, elapsed time.Duration) transcript.TurnUsage {
	u := transcript.TurnUsage{
		Input:     nonNegative(after.InputTokens - before.InputTokens),
		Output:    nonNegative(after.OutputTokens - before.OutputTokens),
		Cached:    nonNegative(after.CachedTokens - before.CachedTokens),
		Reasoning: nonNegative(after.ReasoningTokens - before.ReasoningTokens),
		ElapsedMS: elapsed.Milliseconds(),
	}
	if after.CostKnown && after.CostMicros > before.CostMicros {
		u.CostMicros = after.CostMicros - before.CostMicros
		u.CostKnown = true
	}
	return u
}

// recordTurnStats appends the turn's metrics line: the token and cost deltas
// the turn added to the session meta, its outcome, model, elapsed time and
// tool-call count.
func (a *app) recordTurnStats(store *transcript.Store, before transcript.Meta, outcome turnOutcome, elapsed time.Duration, tools int, hasProject bool, modelMS, toolMS int64) {
	if store == nil {
		return
	}
	m := store.MetaCopy()
	u := usageSince(before, m, elapsed)
	model := m.Model
	if model == "" {
		model = a.cfgCopy().Model
	}
	st := turnStat{
		Outcome:   string(outcome),
		Model:     model,
		Project:   hasProject,
		Input:     u.Input,
		Output:    u.Output,
		Cached:    u.Cached,
		ElapsedMS: u.ElapsedMS,
		Tools:     tools,
		ModelMS:   modelMS,
		ToolMS:    toolMS,
	}
	raw, err := json.Marshal(st)
	if err != nil {
		return
	}
	_ = session.AppendEvent(store.Dir(), session.Event{Type: eventTurnStats, Turn: m.Turn, Text: string(raw)})
}

func nonNegative(n int64) int64 {
	if n < 0 {
		return 0
	}
	return n
}

// recordMemoryInjected appends the names of the notes the first message's
// <memory> block lists, so the retrieval-hit metric knows what was in front
// of the model. The block is gated on the opening message: only the notes
// that match it are listed and recorded.
func (a *app) recordMemoryInjected(store *transcript.Store, f folderInfo, query string) {
	if store == nil || !a.cfg.memoryOn() {
		return
	}
	if !f.trusted {
		return
	}
	root, err := memoryRoot()
	if err != nil {
		return
	}
	names := memory.New(root).InjectedNamesFor(f.project, query)
	if len(names) == 0 {
		return
	}
	_ = session.AppendEvent(store.Dir(), session.Event{Type: eventMemoryInjected, Text: strings.Join(names, "\n")})
}

// noteMemoryUsed appends the names of the notes a memory tool opened in this
// chat, for the retrieval-hit metric. A headless run or a chat without a
// session folder records nothing.
func (a *app) noteMemoryUsed(ctx context.Context, names ...string) {
	rc := runFrom(ctx)
	if rc == nil || rc.sessionID == "" {
		return
	}
	clean := make([]string, 0, len(names))
	for _, n := range names {
		if n = strings.TrimSpace(n); n != "" {
			clean = append(clean, n)
		}
	}
	if len(clean) == 0 {
		return
	}
	dir := filepath.Join(a.sessionRoot(), rc.sessionID)
	_ = session.AppendEvent(dir, session.Event{Type: eventMemoryUsed, Text: strings.Join(clean, "\n")})
}

// metricBucket is one slice of the TPST breakdown: a model or a task type.
type metricBucket struct {
	Key    string
	Tasks  int
	Tokens int64
}

// usageMetrics is what the discipline card shows.
type usageMetrics struct {
	Turns    int
	Tasks    int
	Tokens   int64
	TPST     int64
	Input    int64
	Cached   int64
	CacheHit float64
	// Injected and Used count notes: injected in a session's <memory> block
	// and opened by memory_read or memory_search in that same session.
	Injected      int
	Used          int
	Retrieval     float64
	Violations    int
	ViolationRate float64
	// ModelMS and ToolMS are the total time spent in model calls and in tool
	// calls across the recorded turns.
	ModelMS int64
	ToolMS  int64
	ByModel []metricBucket
	ByKind  []metricBucket
}

// collectMetrics reads every session journal and returns the four metrics.
// violations is how many red-line refusals and denied approvals the audit
// trail holds; the caller counts them so this stays testable without the
// trail.
func collectMetrics(root string, violations int) usageMetrics {
	m := usageMetrics{Violations: violations}
	infos, err := session.List(root)
	if err != nil {
		return m
	}
	models := map[string]*metricBucket{}
	kinds := map[string]*metricBucket{}
	for _, info := range infos {
		events, err := session.Events(info.Dir)
		if err != nil && len(events) == 0 {
			continue
		}
		injected := map[string]bool{}
		used := map[string]bool{}
		for _, ev := range events {
			switch ev.Type {
			case eventTurnStats:
				var st turnStat
				if json.Unmarshal([]byte(ev.Text), &st) != nil {
					continue
				}
				tokens := st.Input + st.Output
				m.Turns++
				m.Tokens += tokens
				m.Input += st.Input
				m.Cached += st.Cached
				m.ModelMS += st.ModelMS
				m.ToolMS += st.ToolMS
				key := st.Model
				if key == "" {
					key = "unknown"
				}
				kind := "chat"
				if st.Project {
					kind = "project"
				}
				addBucket(models, key, tokens, st.Outcome == string(outcomeDone))
				addBucket(kinds, kind, tokens, st.Outcome == string(outcomeDone))
				if st.Outcome == string(outcomeDone) {
					m.Tasks++
				}
			case eventMemoryInjected:
				for _, n := range journalNames(ev.Text) {
					injected[n] = true
				}
			case eventMemoryUsed:
				for _, n := range journalNames(ev.Text) {
					used[n] = true
				}
			}
		}
		m.Injected += len(injected)
		for n := range injected {
			if used[n] {
				m.Used++
			}
		}
	}
	if m.Tasks > 0 {
		m.TPST = m.Tokens / int64(m.Tasks)
		m.ViolationRate = float64(m.Violations) * 100 / float64(m.Tasks)
	}
	if m.Input > 0 {
		m.CacheHit = float64(m.Cached) / float64(m.Input)
	}
	if m.Injected > 0 {
		m.Retrieval = float64(m.Used) / float64(m.Injected)
	}
	m.ByModel = sortedBuckets(models)
	m.ByKind = sortedBuckets(kinds)
	return m
}

// addBucket adds one turn's tokens to a bucket and counts the task when the
// turn ended done.
func addBucket(buckets map[string]*metricBucket, key string, tokens int64, done bool) {
	b, ok := buckets[key]
	if !ok {
		b = &metricBucket{Key: key}
		buckets[key] = b
	}
	b.Tokens += tokens
	if done {
		b.Tasks++
	}
}

func sortedBuckets(buckets map[string]*metricBucket) []metricBucket {
	out := make([]metricBucket, 0, len(buckets))
	for _, b := range buckets {
		out = append(out, *b)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Tokens != out[j].Tokens {
			return out[i].Tokens > out[j].Tokens
		}
		return out[i].Key < out[j].Key
	})
	return out
}

// journalNames splits a names line written by recordMemoryInjected or
// noteMemoryUsed.
func journalNames(text string) []string {
	var out []string
	for _, line := range strings.Split(text, "\n") {
		if n := strings.TrimSpace(line); n != "" {
			out = append(out, n)
		}
	}
	return out
}

// countViolations counts the rule violations the audit trail holds: red-line
// refusals and approval requests the person denied. A cancelled or expired
// dialog is not a violation.
func countViolations() int {
	n := 0
	for _, e := range audit.Recent(5000) {
		switch {
		case e.Type == audit.TypeRedline && e.Action == "refused":
			n++
		case e.Type == audit.TypeApproval && e.Action == approvalDecisionDenied:
			n++
		}
	}
	return n
}

// usageMetricsCard is the discipline card of the usage page: the four
// numbers of the memory/token design and their model and task-type buckets.
func usageMetricsCard(m usageMetrics) {
	if m.Turns == 0 {
		ui.Text(tr("No turn metrics recorded yet; they start with the next turn.", "暂无轮次度量，下一轮对话开始记录。")).
			Style(s.FontSize(11.5), s.TextColor(fgFaint))
		return
	}
	lines := []string{
		fmt.Sprintf(tr("TPST: %s tokens per successful task (%d tasks, %d turns)", "TPST：每个成功任务 %s Token（%d 个任务，%d 轮）"),
			fmtTokens(m.TPST), m.Tasks, m.Turns),
		fmt.Sprintf(tr("Cache hit: %.0f%% (cached %s of %s input)", "缓存命中率：%.0f%%（缓存 %s / 输入 %s）"),
			m.CacheHit*100, fmtTokens(m.Cached), fmtTokens(m.Input)),
		fmt.Sprintf(tr("Retrieval hit: %d of %d injected notes opened (%.0f%%)", "检索命中率：注入 %d 条中被打开 %d 条（%.0f%%）"),
			m.Injected, m.Used, m.Retrieval*100),
		fmt.Sprintf(tr("Rule violations: %.1f per 100 tasks (%d in %d tasks)", "规则违反率：每 100 任务 %.1f 次（%d 次 / %d 任务）"),
			m.ViolationRate, m.Violations, m.Tasks),
	}
	if m.ModelMS > 0 || m.ToolMS > 0 {
		lines = append(lines, fmt.Sprintf(tr("Call time: models %.1fs, tools %.1fs", "调用耗时：模型 %.1fs，工具 %.1fs"),
			float64(m.ModelMS)/1000, float64(m.ToolMS)/1000))
	}
	for _, line := range lines {
		ui.Text(line).Style(s.FontSize(11.5), s.TextColor(fgMuted), s.MaxLines(2))
	}
	if len(m.ByModel) > 0 {
		ui.Text(tr("By model: ", "按模型：")+metricBucketLine(m.ByModel)).
			Style(s.FontSize(11), s.TextColor(fgFaint), s.MaxLines(2))
	}
	if len(m.ByKind) > 0 {
		ui.Text(tr("By task type: ", "按任务类型：")+metricBucketLine(m.ByKind)).
			Style(s.FontSize(11), s.TextColor(fgFaint), s.MaxLines(2))
	}
}

// metricBucketLine formats the buckets as "key tokens/task (n)".
func metricBucketLine(buckets []metricBucket) string {
	parts := make([]string, 0, len(buckets))
	for _, b := range buckets {
		per := int64(0)
		if b.Tasks > 0 {
			per = b.Tokens / int64(b.Tasks)
		}
		parts = append(parts, b.Key+" "+fmtTokens(per)+"/"+tr("task", "任务")+" ("+itoa(b.Tasks)+")")
	}
	return strings.Join(parts, " · ")
}
