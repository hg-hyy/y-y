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
	return fullSummary, nil
}

func (s *countingSummarizer) count() int { return int(atomic.LoadInt32(&s.calls)) }

// fullSummary is a complete summary with every required heading.
const fullSummary = "## Goal\nKeep the work going.\n\n## Constraints\nStay in the workspace.\n\n" +
	"## Hard Facts\n- none\n\n## Progress\nOlder turns were summarized.\n\n## Files\n- main.go\n\n" +
	"## Open Questions\nNone.\n\n## Next Steps\nAnswer the latest request."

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
		t.Fatalf("summary lacks the required sections:\n%s", res.Summary)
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

// scriptedSummarizer returns the scripted answers in order, one per call.
type scriptedSummarizer struct {
	calls    int
	answers  []string
	requests [][]*message.Message
}

func (s *scriptedSummarizer) Summarize(_ context.Context, msgs []*message.Message) (string, error) {
	s.requests = append(s.requests, append([]*message.Message(nil), msgs...))
	text := s.answers[len(s.answers)-1]
	if s.calls < len(s.answers) {
		text = s.answers[s.calls]
	}
	s.calls++
	return text, nil
}

// TestMissingSections checks the section check accepts heading level,
// numbering, a trailing colon and case, and names what is missing.
func TestMissingSections(t *testing.T) {
	if got := MissingSections(fullSummary); len(got) != 0 {
		t.Fatalf("complete summary reported missing %v", got)
	}
	loose := "# goal\n## 1. Constraints:\n## 2) Hard Facts\n## 3. Progress\n## files：\n### Open Questions\n## NEXT STEPS"
	if got := MissingSections(loose); len(got) != 0 {
		t.Fatalf("loose headings reported missing %v", got)
	}
	partial := "## Goal\nwork\n\n## Progress\nstuff\n\n## Next Steps\nmore"
	got := MissingSections(partial)
	want := []string{"Constraints", "Hard Facts", "Files", "Open Questions"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("missing = %v, want %v", got, want)
	}
	// A section named only in body text is not a heading.
	body := "## Goal\nMention Constraints, Files and Open Questions in prose.\n## Progress\nx\n## Next Steps\ny"
	if got := MissingSections(body); len(got) != 4 {
		t.Fatalf("body text counted as headings: missing = %v", got)
	}
}

// TestSummaryMissingSectionsRetriedOnce checks an incomplete summary is asked
// for again once, with the missing headings named, and the second answer is
// used when it is complete.
func TestSummaryMissingSectionsRetriedOnce(t *testing.T) {
	sum := &scriptedSummarizer{answers: []string{
		"## Goal\nwork\n\n## Progress\nstuff\n\n## Next Steps\nmore",
		fullSummary,
	}}
	c := New(Config{WindowTokens: 10000, ReserveTokens: 2000, KeepRecentTokens: 5000}, sum)
	items := longHistory()
	out, res, err := c.Compact(context.Background(), items, false)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Compacted || sum.calls != 2 {
		t.Fatalf("compacted=%v calls=%d, want compacted after one retry", res.Compacted, sum.calls)
	}
	if len(sum.requests) != 2 {
		t.Fatalf("summarizer requests = %d, want 2", len(sum.requests))
	}
	second := sum.requests[1]
	if len(second) < 2 {
		t.Fatalf("retry request has %d messages, want the conversation plus the repair note", len(second))
	}
	last := second[len(second)-1].String()
	for _, sec := range []string{"Constraints", "Files", "Open Questions"} {
		if !strings.Contains(last, sec) {
			t.Fatalf("retry note = %q, want the missing section %s named", last, sec)
		}
	}
	if len(out) == 0 || !strings.Contains(out[0].String(), "## Constraints") {
		t.Fatalf("compacted history does not start with the complete summary: %v", out)
	}
}

// TestSummaryStillMissingAfterRetryLeavesHistoryAlone checks a summary that
// is still missing sections after the retry is refused: the original history
// stays and the error names the missing sections.
func TestSummaryStillMissingAfterRetryLeavesHistoryAlone(t *testing.T) {
	partial := "## Goal\nwork\n\n## Progress\nstuff"
	sum := &scriptedSummarizer{answers: []string{partial, partial}}
	c := New(Config{WindowTokens: 10000, ReserveTokens: 2000, KeepRecentTokens: 5000}, sum)
	items := longHistory()
	out, res, err := c.Compact(context.Background(), items, false)
	if err == nil || !strings.Contains(err.Error(), "Constraints") {
		t.Fatalf("err = %v, want the missing sections named", err)
	}
	if res.Compacted || len(out) != len(items) {
		t.Fatalf("failed summary changed the history: %+v, items %d -> %d", res, len(items), len(out))
	}
	if sum.calls != 2 {
		t.Fatalf("summarizer calls = %d, want exactly 2 (one retry)", sum.calls)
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

// TestIncrementalSummaryMergesPreviousSummary checks the second summary is
// incremental: the previous [Summary] text moves into the system prompt under
// "Previous summary", its old message is no longer sent as a message, and the
// new messages follow as the delta to merge in.
func TestIncrementalSummaryMergesPreviousSummary(t *testing.T) {
	sum := &scriptedSummarizer{answers: []string{fullSummary, fullSummary}}
	c := New(Config{WindowTokens: 10000, ReserveTokens: 2000, KeepRecentTokens: 5000}, sum)
	items := longHistory()
	out, res, err := c.Compact(context.Background(), items, false)
	if err != nil || !res.Compacted || len(sum.requests) != 1 {
		t.Fatalf("first compaction: res=%+v err=%v requests=%d", res, err, len(sum.requests))
	}
	if sys := sum.requests[0][0].String(); strings.Contains(sys, "Previous summary") {
		t.Fatalf("the first request was already incremental: %q", sys)
	}
	next := append(append([]*message.Message(nil), out...),
		msg(message.RoleUser, strings.Repeat("new delta line. ", 3000)),
		msg(message.RoleAssistant, "recent answer 2"))
	out2, res2, err := c.Compact(context.Background(), next, false)
	if err != nil || !res2.Compacted {
		t.Fatalf("second compaction: res=%+v err=%v", res2, err)
	}
	if len(sum.requests) != 2 {
		t.Fatalf("summarizer requests = %d, want 2", len(sum.requests))
	}
	second := sum.requests[1]
	sys := second[0].String()
	if !strings.Contains(sys, "## Previous summary") || !strings.Contains(sys, "Keep the work going.") {
		t.Fatalf("second request system prompt has no previous summary:/n%s", sys)
	}
	delta := false
	for _, m := range second[1:] {
		s := m.String()
		if strings.Contains(s, "[Summary]") {
			t.Fatalf("the old summary message was sent again as a message: %q", s)
		}
		if strings.Contains(s, "new delta line.") {
			delta = true
		}
	}
	if !delta {
		t.Fatalf("the delta messages are missing from the second request: %v", second)
	}
	if len(out2) == 0 || !strings.HasPrefix(out2[0].String(), "[Summary]\n") {
		t.Fatalf("the updated summary is not first: %v", out2)
	}
}
