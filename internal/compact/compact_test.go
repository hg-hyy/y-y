package compact

import (
	"context"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/microsoft/agent-framework-go/message"
)

// countingSummarizer records how often it was called and returns a fixed
// structured summary.
type countingSummarizer struct {
	calls int32
	text  string
	err   error
}

func (s *countingSummarizer) Summarize(_ context.Context, msgs []*message.Message) (string, error) {
	atomic.AddInt32(&s.calls, 1)
	if s.err != nil {
		return "", s.err
	}
	if s.text != "" {
		return s.text, nil
	}
	return "## Goal\nKeep the work going.\n\n## Progress\nOlder turns were summarized.\n\n## Next Steps\nAnswer the latest request.", nil
}

func (s *countingSummarizer) count() int { return int(atomic.LoadInt32(&s.calls)) }

func msg(role message.Role, text string) *message.Message {
	m := message.NewText(text)
	m.Role = role
	return m
}

// longHistory makes a history whose older part is far over a small window,
// with a short recent exchange that must stay intact.
func longHistory() []*message.Message {
	big := strings.Repeat("old context line. ", 2000) // ~36000 chars, ~9000 tokens
	return []*message.Message{
		msg(message.RoleUser, big),
		msg(message.RoleAssistant, big),
		msg(message.RoleUser, "recent question"),
		msg(message.RoleAssistant, "recent answer"),
	}
}

func TestNoCompactionBelowThreshold(t *testing.T) {
	sum := &countingSummarizer{}
	c := New(Config{WindowTokens: 100000, ReserveTokens: 1000, KeepRecentTokens: 20000}, sum)
	items := []*message.Message{msg(message.RoleUser, "hello"), msg(message.RoleAssistant, "hi")}
	out, res, err := c.Compact(context.Background(), items, false)
	if err != nil {
		t.Fatal(err)
	}
	if res.Compacted || len(out) != len(items) {
		t.Fatalf("compacted below threshold: %+v", res)
	}
	if sum.count() != 0 {
		t.Fatalf("Summarize called %d times, want 0", sum.count())
	}
}

func TestCompactionTriggeredOnceKeepsRecent(t *testing.T) {
	sum := &countingSummarizer{}
	// Window 10000 with reserve 2000 leaves 8000; the history is over it.
	c := New(Config{WindowTokens: 10000, ReserveTokens: 2000, KeepRecentTokens: 5000}, sum)
	items := longHistory()
	if !c.Needs(items) {
		t.Fatalf("history of %d tokens does not need compaction", 0)
	}
	out, res, err := c.Compact(context.Background(), items, false)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Compacted {
		t.Fatal("history over the window was not compacted")
	}
	if sum.count() != 1 {
		t.Fatalf("Summarize called %d times, want exactly 1", sum.count())
	}
	if res.AfterTokens >= res.BeforeTokens {
		t.Fatalf("tokens did not drop: %d -> %d", res.BeforeTokens, res.AfterTokens)
	}
	if !strings.HasPrefix(res.Summary, "## Goal") ||
		!strings.Contains(res.Summary, "## Progress") ||
		!strings.Contains(res.Summary, "## Next Steps") {
		t.Fatalf("summary lacks the three sections:\n%s", res.Summary)
	}
	if len(out) == 0 || !strings.HasPrefix(out[0].String(), "[Summary]\n") {
		t.Fatalf("first compacted message is not the summary: %v", out)
	}
	// The recent exchange stays intact after the summary.
	var kept []string
	for _, m := range out[1:] {
		kept = append(kept, m.String())
	}
	if !contains(kept, "recent question") || !contains(kept, "recent answer") {
		t.Fatalf("recent messages were not preserved: %v", kept)
	}

	// A second pass over the compacted list does nothing and calls nothing.
	again, res2, err := c.Compact(context.Background(), out, false)
	if err != nil {
		t.Fatal(err)
	}
	if res2.Compacted || sum.count() != 1 {
		t.Fatalf("compaction ran again: %+v, calls=%d", res2, sum.count())
	}
	if len(again) != len(out) {
		t.Fatalf("second pass changed the list: %d -> %d", len(out), len(again))
	}
}

func TestForceCompactsEvenBelowThreshold(t *testing.T) {
	sum := &countingSummarizer{}
	c := New(Config{WindowTokens: 1000000, ReserveTokens: 16384, KeepRecentTokens: 1000}, sum)
	items := longHistory()
	if c.Needs(items) {
		t.Fatal("test history should be below the threshold")
	}
	out, res, err := c.Compact(context.Background(), items, true)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Compacted || sum.count() != 1 {
		t.Fatalf("force did not compact: %+v calls=%d", res, sum.count())
	}
	if res.AfterTokens >= res.BeforeTokens {
		t.Fatalf("tokens did not drop: %d -> %d", res.BeforeTokens, res.AfterTokens)
	}
	if len(out) >= len(items) {
		t.Fatalf("items did not shrink: %d -> %d", len(items), len(out))
	}
}

func TestSummarizerFailureLeavesHistoryAlone(t *testing.T) {
	sum := &countingSummarizer{err: context.DeadlineExceeded}
	c := New(Config{WindowTokens: 10000, ReserveTokens: 2000, KeepRecentTokens: 5000}, sum)
	items := longHistory()
	out, res, err := c.Compact(context.Background(), items, false)
	if err == nil {
		t.Fatal("summarizer deadline was swallowed")
	}
	if res.Compacted || len(out) != len(items) {
		t.Fatalf("failed summarization changed the history: %+v", res)
	}
}

func contains(list []string, want string) bool {
	for _, s := range list {
		if s == want {
			return true
		}
	}
	return false
}

// TestSmallWindowKeepsAQuarter checks that with no KeepRecentTokens the
// default keeps at most a quarter of a small window verbatim, so a summary
// can drop older history instead of keeping everything; a full-size window
// keeps the standard default.
func TestSmallWindowKeepsAQuarter(t *testing.T) {
	if got := (Config{WindowTokens: 2000}).keepRecent(); got != 500 {
		t.Fatalf("keepRecent on a 2000 window = %d, want 500", got)
	}
	if got := (Config{WindowTokens: 128000}).keepRecent(); got != DefaultKeepRecentTokens {
		t.Fatalf("keepRecent on a 128000 window = %d, want %d", got, DefaultKeepRecentTokens)
	}
	sum := &countingSummarizer{}
	c := New(Config{WindowTokens: 2000, ReserveTokens: 500}, sum)
	items := longHistory()
	if !c.Needs(items) {
		t.Fatal("a long history does not need compaction on a 2000 window")
	}
	out, res, err := c.Compact(context.Background(), items, false)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Compacted || sum.count() != 1 {
		t.Fatalf("compacted=%v summaries=%d, want one summary", res.Compacted, sum.count())
	}
	if res.AfterTokens >= res.BeforeTokens {
		t.Fatalf("tokens did not drop: %d -> %d", res.BeforeTokens, res.AfterTokens)
	}
	if len(out) == 0 || !strings.HasPrefix(out[0].String(), "[Summary]\n") {
		t.Fatalf("first compacted message is not the summary: %v", out)
	}
}
