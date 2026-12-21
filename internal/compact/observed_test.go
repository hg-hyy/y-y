package compact

import (
	"context"
	"strings"
	"testing"

	"github.com/microsoft/agent-framework-go/message"
)

// shortChat is a short history whose local estimate is tiny.
func shortChat() []*message.Message {
	return []*message.Message{
		msg(message.RoleUser, "hello"),
		msg(message.RoleAssistant, "hi"),
		msg(message.RoleUser, "again"),
		msg(message.RoleAssistant, "sure"),
	}
}

// TestObservedCountTriggersSummary checks a history the provider counts near
// the window is summarized even though the local estimate of its text is far
// below the threshold, and that the count never leaks into the shared
// compactor.
func TestObservedCountTriggersSummary(t *testing.T) {
	sum := &countingSummarizer{}
	c := New(Config{WindowTokens: 2000, Tiers: true, PrunePercent: 50, SummaryPercent: 50, CollapsePercent: 90, KeepRecentTokens: 100}, sum)
	items := shortChat()
	if c.Needs(items) {
		t.Fatalf("the local estimate is already over the first layer: %d%%", c.percent(items))
	}
	// Without a provider count nothing runs.
	if out, res, err := c.CompactObserved(context.Background(), items, false, 0); err != nil || res.Compacted || len(out) != len(items) {
		t.Fatalf("no observed count: res=%+v err=%v", res, err)
	}
	// The provider counted 1800 of 2000 tokens: the summary layer runs.
	out, res, err := c.CompactObserved(context.Background(), items, false, 1800)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Compacted || res.Tier != "summary" {
		t.Fatalf("result = %+v, want the summary layer", res)
	}
	if sum.count() != 1 {
		t.Fatalf("summarizer called %d times, want 1", sum.count())
	}
	if len(out) == 0 || !strings.HasPrefix(out[0].String(), "[Summary]\n") {
		t.Fatalf("first compacted message is not the summary: %v", out)
	}
	if res.BeforeTokens != 1800 {
		t.Fatalf("before tokens = %d, want the provider's 1800", res.BeforeTokens)
	}
	// The compactor is shared by every chat: the count stayed with the call.
	if c.observed != 0 {
		t.Fatalf("the provider count leaked into the shared compactor: %d", c.observed)
	}
	if c.Needs(items) {
		t.Fatal("the shared compactor still sees the old count")
	}
}

// TestObservedCountPruneScalesCount checks the prune layer trims old tool
// results when only the provider's count is over the first threshold, and the
// count is scaled down with the trimmed history so the summary layer does not
// run right after.
func TestObservedCountPruneScalesCount(t *testing.T) {
	sum := &countingSummarizer{}
	c := New(Config{WindowTokens: 10000, Tiers: true, PrunePercent: 50, SummaryPercent: 70, CollapsePercent: 90}, sum)
	items := toolHistory(5, 0, 2000)
	local := c.percent(items)
	if local >= 50 {
		t.Fatalf("the local estimate is already over the prune threshold: %d%%", local)
	}
	// The provider counts 6000 of 10000 tokens: prune runs, the scaled count
	// falls well below the summary threshold.
	out, res, err := c.CompactObserved(context.Background(), items, false, 6000)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Compacted || res.Tier != "prune" {
		t.Fatalf("result = %+v, want only the prune layer", res)
	}
	if sum.count() != 0 {
		t.Fatalf("summarizer called %d times, want 0 after pruning dropped the history", sum.count())
	}
	if len(out) != len(items) {
		t.Fatalf("prune changed the number of messages: %d -> %d", len(items), len(out))
	}
	if c.observed != 0 {
		t.Fatalf("the provider count leaked into the shared compactor: %d", c.observed)
	}
}

// TestObservedCountSingleThreshold checks the single-threshold mode compacts
// when the provider's count is over the window minus the reserve.
func TestObservedCountSingleThreshold(t *testing.T) {
	sum := &countingSummarizer{}
	c := New(Config{WindowTokens: 2000, ReserveTokens: 500, KeepRecentTokens: 100, Tiers: false}, sum)
	items := shortChat()
	if c.Needs(items) {
		t.Fatalf("the local estimate is already over the limit: %d tokens", c.tokens(items))
	}
	if _, res, err := c.CompactObserved(context.Background(), items, false, 1400); err != nil || res.Compacted {
		t.Fatalf("1400 tokens of 1500 limit compacted: res=%+v err=%v", res, err)
	}
	if _, res, err := c.CompactObserved(context.Background(), items, false, 1600); err != nil || !res.Compacted {
		t.Fatalf("1600 tokens of 1500 limit did not compact: res=%+v err=%v", res, err)
	}
	if sum.count() != 1 {
		t.Fatalf("summarizer called %d times, want 1", sum.count())
	}
}
