package compact

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/microsoft/agent-framework-go/message"

	"yy/internal/transcript"
)

// toolTurn builds one turn with a user message and a bash call whose result
// is longResult(resultChars) characters.
func toolTurn(turn, userChars, resultChars int) []*message.Message {
	user := msg(message.RoleUser, fmt.Sprintf("turn %d ", turn)+strings.Repeat("u", userChars))
	callID := fmt.Sprintf("c%d", turn)
	call := &message.Message{Role: message.RoleAssistant, Contents: message.Contents{
		&message.FunctionCallContent{CallID: callID, Name: "bash", Arguments: "{}"},
	}}
	result := &message.Message{Role: message.RoleTool, Contents: message.Contents{
		&message.FunctionResultContent{CallID: callID, Result: longResult(resultChars)},
	}}
	return []*message.Message{user, call, result}
}

// toolHistory builds n turns of tool calls.
func toolHistory(n, userChars, resultChars int) []*message.Message {
	var items []*message.Message
	for i := 1; i <= n; i++ {
		items = append(items, toolTurn(i, userChars, resultChars)...)
	}
	return items
}

// longResult makes a multi-line result of at least n characters.
func longResult(n int) string {
	var sb strings.Builder
	for i := 0; sb.Len() < n; i++ {
		fmt.Fprintf(&sb, "line %03d: %s\n", i, strings.Repeat("x", 60))
	}
	return sb.String()
}

// TestTiersPruneOnlyPrunesOldToolResults checks that past half the window
// only the cheap layer runs: tool results older than the protected turns are
// shortened to head, marker and tail, the newest turns and the caller's
// history are left alone, and the summarizer is not called.
func TestTiersPruneOnlyPrunesOldToolResults(t *testing.T) {
	sum := &countingSummarizer{}
	// 5 turns of a 2000-char result sit just over 50% of a 5000 window and
	// under 70%, and pruning drops them under the first threshold.
	c := New(Config{WindowTokens: 5000, Tiers: true}, sum)
	items := toolHistory(5, 0, 2000)
	if !c.Needs(items) {
		t.Fatalf("history of %d tokens does not need the first layer", c.percent(items))
	}
	out, res, err := c.Compact(context.Background(), items, false)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Compacted || res.Tier != "prune" {
		t.Fatalf("result = %+v, want the prune layer", res)
	}
	if sum.count() != 0 {
		t.Fatalf("summarizer called %d times, want 0 below the summary threshold", sum.count())
	}
	if res.AfterTokens >= res.BeforeTokens {
		t.Fatalf("tokens did not drop: %d -> %d", res.BeforeTokens, res.AfterTokens)
	}
	// Turns 1-3 are older than the two protected turns and are pruned; turns
	// 4 and 5 keep their whole result.
	for i, m := range out {
		if len(m.Contents) == 0 {
			continue
		}
		fr, ok := m.Contents[0].(*message.FunctionResultContent)
		if !ok {
			continue
		}
		s := fr.Result.(string)
		turn := i/3 + 1
		pruned := strings.Contains(s, "chars pruned")
		if turn <= 3 && !pruned {
			t.Fatalf("turn %d result was not pruned: %.80q", turn, s)
		}
		if turn > 3 && pruned {
			t.Fatalf("protected turn %d result was pruned", turn)
		}
		if turn == 1 {
			lines := strings.Split(strings.TrimRight(longResult(2000), "\n"), "\n")
			lastLine := lines[len(lines)-1]
			if !strings.HasPrefix(s, "line 000:") || !strings.Contains(s, lastLine) {
				t.Fatalf("pruned result does not keep head and tail lines: %.200q", s)
			}
		}
	}
	// The caller's list was not mutated.
	if s := items[2].Contents[0].(*message.FunctionResultContent).Result.(string); len(s) < 2000 {
		t.Fatalf("prune mutated the input history: %d chars", len(s))
	}
}

// TestTiersSummaryPastSeventyPercent checks that past 70% the history is
// summarized after pruning, and that the summary is the new first message.
func TestTiersSummaryPastSeventyPercent(t *testing.T) {
	sum := &countingSummarizer{}
	c := New(Config{WindowTokens: 10000, Tiers: true}, sum)
	items := toolHistory(6, 4500, 2000)
	if p := c.percent(items); p < TierSummaryPercent {
		t.Fatalf("history is at %d%% of the window, want at least %d%%", p, TierSummaryPercent)
	}
	out, res, err := c.Compact(context.Background(), items, false)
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
	if res.AfterTokens >= res.BeforeTokens {
		t.Fatalf("tokens did not drop: %d -> %d", res.BeforeTokens, res.AfterTokens)
	}
}

// TestTiersCollapsePastNinetyPercent checks that when the summarized history
// is still past 90% of the window, the hard collapse keeps the summary and
// the newest few messages and notes the dropped range in the summary.
func TestTiersCollapsePastNinetyPercent(t *testing.T) {
	sum := &countingSummarizer{}
	// A keep-recent target as large as the window makes the summary stop
	// early, leaving the history past 90% so the collapse layer runs.
	c := New(Config{WindowTokens: 10000, KeepRecentTokens: 10000, Tiers: true}, sum)
	items := toolHistory(8, 4500, 2000)
	if p := c.percent(items); p < TierCollapsePercent {
		t.Fatalf("history is at %d%% of the window, want at least %d%%", p, TierCollapsePercent)
	}
	out, res, err := c.Compact(context.Background(), items, false)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Compacted || res.Tier != "collapse" {
		t.Fatalf("result = %+v, want the collapse layer", res)
	}
	if len(out) == 0 || !strings.HasPrefix(out[0].String(), "[Summary]\n") {
		t.Fatalf("first collapsed message is not the summary: %v", out)
	}
	if !strings.Contains(out[0].String(), "older history dropped") {
		t.Fatalf("summary does not note the dropped range:\n%s", out[0].String())
	}
	if !strings.Contains(res.Summary, "older history dropped") {
		t.Fatalf("result summary does not carry the note:\n%s", res.Summary)
	}
	if len(out) > 1+tierCollapseKeepMessages+2 {
		t.Fatalf("collapse kept %d messages, want the summary plus at most %d newest", len(out), tierCollapseKeepMessages)
	}
	last := out[len(out)-1]
	fr, ok := last.Contents[0].(*message.FunctionResultContent)
	if !ok || !strings.Contains(fr.Result.(string), "line 000:") {
		t.Fatalf("newest tool result was not kept: %.80q", last.String())
	}
}

// TestTiersSummaryFailureLeavesHistoryAlone checks that a failed summary
// under Tiers leaves the history as it was, pruning included, so the caller
// can retry later.
func TestTiersSummaryFailureLeavesHistoryAlone(t *testing.T) {
	sum := &countingSummarizer{err: errors.New("summarizer down")}
	c := New(Config{WindowTokens: 10000, Tiers: true}, sum)
	items := toolHistory(6, 4500, 2000)
	out, res, err := c.Compact(context.Background(), items, false)
	if err == nil {
		t.Fatal("summarizer error was swallowed")
	}
	if res.Compacted || res.Tier != "" {
		t.Fatalf("failed summary reported compaction: %+v", res)
	}
	if len(out) != len(items) {
		t.Fatalf("history changed on failure: %d -> %d items", len(items), len(out))
	}
	if s := out[2].Contents[0].(*message.FunctionResultContent).Result.(string); len(s) < 2000 {
		t.Fatalf("failed summary kept a pruned result: %d chars", len(s))
	}
}

// TestTiersOffUsesSingleThreshold checks the switch is off by default: with
// Tiers unset the old threshold decides and a history under the limit is not
// touched even past half the window.
func TestTiersOffUsesSingleThreshold(t *testing.T) {
	sum := &countingSummarizer{}
	c := New(Config{WindowTokens: 5000, ReserveTokens: 2000, KeepRecentTokens: 5000}, sum)
	items := toolHistory(5, 0, 2000)
	if p := c.percent(items); p < TierPrunePercent {
		t.Fatalf("history is at %d%%, want past %d%%", p, TierPrunePercent)
	}
	out, res, err := c.Compact(context.Background(), items, false)
	if err != nil {
		t.Fatal(err)
	}
	if res.Compacted || len(out) != len(items) {
		t.Fatalf("Tiers-off history was compacted below the old threshold: %+v", res)
	}
}

// TestTiersPruneSavesFullResult checks the prune layer hands the complete
// text and the call id of each shortened result to the saver in the context
// and puts the returned path in the prune marker; without a saver the marker
// stays as it was.
func TestTiersPruneSavesFullResult(t *testing.T) {
	sum := &countingSummarizer{}
	c := New(Config{WindowTokens: 5000, Tiers: true}, sum)
	items := toolHistory(5, 0, 2000)
	saved := map[string]string{}
	ctx := WithPrunedSaver(context.Background(), func(callID, full string) string {
		saved[callID] = full
		return "/chat/outputs/pruned-" + callID + ".txt"
	})
	out, res, err := c.Compact(ctx, items, false)
	if err != nil {
		t.Fatal(err)
	}
	if res.Tier != "prune" {
		t.Fatalf("tier = %q, want prune", res.Tier)
	}
	for _, id := range []string{"c1", "c2", "c3"} {
		full, ok := saved[id]
		if !ok {
			t.Fatalf("saver was not called for %s; calls = %v", id, keysOf(saved))
		}
		if full != longResult(2000) {
			t.Fatalf("saved text for %s is %d chars, want the complete result", id, len(full))
		}
	}
	for i, m := range out {
		if len(m.Contents) == 0 {
			continue
		}
		fr, ok := m.Contents[0].(*message.FunctionResultContent)
		if !ok {
			continue
		}
		s := fr.Result.(string)
		turn := i/3 + 1
		if turn <= 3 {
			if !strings.Contains(s, "full result saved to /chat/outputs/pruned-c"+fmt.Sprint(turn)+".txt") {
				t.Fatalf("turn %d marker has no saved path: %.200q", turn, s)
			}
		}
	}
}

func keysOf(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

// TestTiersThresholdsConfigurable checks the tier thresholds and protected
// turns can be tuned: with prune at 15% and one protected turn, a history at
// about 20% of the window is pruned (the default 50% leaves it alone), the
// summary and collapse tiers stay out of the way at 95/99, and only the
// newest turn keeps its whole result.
func TestTiersThresholdsConfigurable(t *testing.T) {
	sum := &countingSummarizer{}
	items := toolHistory(4, 0, 2000)
	def := New(Config{WindowTokens: 10000, Tiers: true}, sum)
	if out, res, err := def.Compact(context.Background(), items, false); err != nil || res.Compacted || len(out) != len(items) {
		t.Fatalf("default thresholds compacted a 20%% history: %+v, %v", res, err)
	}
	c := New(Config{WindowTokens: 10000, Tiers: true, PrunePercent: 15, SummaryPercent: 95, CollapsePercent: 99, ProtectTurns: 1}, sum)
	out, res, err := c.Compact(context.Background(), items, false)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Compacted || res.Tier != "prune" || sum.count() != 0 {
		t.Fatalf("result = %+v, summaries=%d; want prune only", res, sum.count())
	}
	for i, m := range out {
		if len(m.Contents) == 0 {
			continue
		}
		fr, ok := m.Contents[0].(*message.FunctionResultContent)
		if !ok {
			continue
		}
		turn := i/3 + 1
		pruned := strings.Contains(fr.Result.(string), "chars pruned")
		if turn <= 3 && !pruned {
			t.Fatalf("turn %d was not pruned with one protected turn", turn)
		}
		if turn == 4 && pruned {
			t.Fatalf("the protected newest turn was pruned")
		}
	}
	if got := (Config{PrunePercent: 2}).prunePercent(); got != TierPrunePercent {
		t.Fatalf("out-of-range prune percent = %d, want default %d", got, TierPrunePercent)
	}
	if got := (Config{SummaryPercent: 99}).summaryPercent(); got != 99 {
		t.Fatalf("summary percent = %d, want 99", got)
	}
	if got := (Config{ProtectTurns: 0}).protectTurns(); got != tierProtectedTurns {
		t.Fatalf("default protect turns = %d, want %d", got, tierProtectedTurns)
	}
}

// TestTiersPruneSavesTokensOn20kOutput measures the actual saving of the prune
// tier on a 20k-character tool output (the go test-scale case the harness gap
// doc left unmeasured): the oldest turn's 20k result is shortened to its first
// and last lines, the reported token counts show the drop, and the summarizer
// stays out of it.
func TestTiersPruneSavesTokensOn20kOutput(t *testing.T) {
	sum := &countingSummarizer{}
	c := New(Config{WindowTokens: 10000, Tiers: true}, sum)
	var items []*message.Message
	items = append(items, toolTurn(1, 0, 20000)...)
	items = append(items, toolTurn(2, 0, 1000)...)
	items = append(items, toolTurn(3, 0, 1000)...)
	items = append(items, toolTurn(4, 0, 1000)...)
	if !c.Needs(items) {
		t.Fatalf("history of %d tokens does not need pruning (percent %d)", transcript.EstimateTokens(items), c.percent(items))
	}
	_, res, err := c.Compact(context.Background(), items, false)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Compacted || res.Tier != "prune" || sum.count() != 0 {
		t.Fatalf("result = %+v summaries=%d, want prune only", res, sum.count())
	}
	if res.BeforeTokens <= 4000 {
		t.Fatalf("before tokens = %d, want about 5k for a 20k-character output", res.BeforeTokens)
	}
	saved := 100 - res.AfterTokens*100/res.BeforeTokens
	t.Logf("prune 20k tool output: %d -> %d tokens (saved %d%%)", res.BeforeTokens, res.AfterTokens, saved)
	if saved < 85 {
		t.Fatalf("prune saved only %d%% (%d -> %d tokens), want at least 85%%", saved, res.BeforeTokens, res.AfterTokens)
	}
}

// TestTiersCollapseWithoutSummaryDegrades checks that a history past the
// collapse threshold with no summarizer still collapses: the newest messages
// stay, older ones are dropped, and a [Summary] notice says plainly that no
// summary was made, instead of leaving the history over the window.
func TestTiersCollapseWithoutSummaryDegrades(t *testing.T) {
	c := New(Config{WindowTokens: 10000, Tiers: true}, nil)
	items := toolHistory(8, 4500, 2000)
	if p := c.percent(items); p < TierCollapsePercent {
		t.Fatalf("history is at %d%% of the window, want at least %d%%", p, TierCollapsePercent)
	}
	out, res, err := c.Compact(context.Background(), items, false)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Compacted || res.Tier != "collapse" {
		t.Fatalf("result = %+v, want the collapse layer", res)
	}
	if len(out) == 0 || !strings.HasPrefix(out[0].String(), "[Summary]\n") {
		t.Fatalf("first collapsed message is not the summary notice: %v", out)
	}
	if !strings.Contains(out[0].String(), "without a summary") {
		t.Fatalf("notice does not say the history went without a summary:\n%s", out[0].String())
	}
	if !strings.Contains(res.Summary, "without a summary") {
		t.Fatalf("result summary does not carry the note:\n%s", res.Summary)
	}
	if len(out) >= len(items) {
		t.Fatalf("collapse kept %d of %d messages", len(out), len(items))
	}
	if len(out) > 1+tierCollapseKeepMessages+3 {
		t.Fatalf("collapse kept %d messages, want the notice plus the newest few", len(out))
	}
	last := out[len(out)-1]
	fr, ok := last.Contents[0].(*message.FunctionResultContent)
	if !ok || !strings.Contains(fr.Result.(string), "line 000:") {
		t.Fatalf("newest tool result was not kept: %.80q", last.String())
	}
}

// TestTiersForceCollapsesWithSummary checks a forced compaction (/compact)
// runs the collapse layer when the history already carries a summary, even
// below the collapse threshold, and leaves a short history without a summary
// untouched.
func TestTiersForceCollapsesWithSummary(t *testing.T) {
	sum := &countingSummarizer{}
	c := New(Config{WindowTokens: 10000, Tiers: true}, sum)
	items := append([]*message.Message{msg(message.RoleAssistant, "[Summary]\n## Goal\nkeep going")},
		toolHistory(3, 0, 100)...)
	if p := c.percent(items); p >= TierCollapsePercent {
		t.Fatalf("history is at %d%%, the test wants it below the collapse threshold", p)
	}
	out, res, err := c.Compact(context.Background(), items, true)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Compacted || res.Tier != "collapse" {
		t.Fatalf("result = %+v, want the collapse layer on a forced run with a summary", res)
	}
	if len(out) == 0 || !strings.HasPrefix(out[0].String(), "[Summary]\n") {
		t.Fatalf("first message is not the summary: %v", out)
	}
	if !strings.Contains(out[0].String(), "older history dropped") {
		t.Fatalf("summary does not note the dropped range:\n%s", out[0].String())
	}
	if len(out) >= len(items) {
		t.Fatalf("forced collapse kept %d of %d messages", len(out), len(items))
	}

	// A single-group history with no summary has nothing to summarize and
	// nothing to collapse, so a forced run leaves it alone.
	short := New(Config{WindowTokens: 10000, Tiers: true}, &countingSummarizer{})
	small := []*message.Message{msg(message.RoleUser, "hello")}
	out, res, err = short.Compact(context.Background(), small, true)
	if err != nil {
		t.Fatal(err)
	}
	if res.Compacted || len(out) != len(small) {
		t.Fatalf("forced run changed a short history without a summary: %+v", res)
	}
}

// TestTruncateToolResultCountsRunes is the A5/F8 regression: the prune
// threshold and the marker must both count runes, so a CJK result is judged
// by its character count and the reported number is accurate.
func TestTruncateToolResultCountsRunes(t *testing.T) {
	// 300 CJK runes = 900 bytes: shorter than pruneMinChars runes, stays whole.
	short := strings.Repeat("中", 300)
	if out, cut := truncateToolResult(short, nil, "c1"); cut {
		t.Fatalf("300-rune single line was pruned (out %d runes)", utf8.RuneCountInString(out))
	}
	// 670 CJK runes: pruned, keeps 100 runes at each end, reports 470 chars.
	long := strings.Repeat("中", 670)
	out, cut := truncateToolResult(long, nil, "c2")
	if !cut {
		t.Fatal("670-rune single line was not pruned")
	}
	if !strings.Contains(out, "[470 chars pruned]") {
		t.Errorf("marker = %q, want 470 chars pruned (runes dropped)", out)
	}
	if n := utf8.RuneCountInString(out); n > 300 {
		t.Errorf("pruned result is %d runes, want at most ~228", n)
	}
	// Multi-line CJK: the marker counts runes dropped, not bytes.
	lines := make([]string, 60)
	for i := range lines {
		lines[i] = strings.Repeat("中", 10)
	}
	multi := strings.Join(lines, "\n")
	out, cut = truncateToolResult(multi, nil, "c3")
	if !cut {
		t.Fatal("multi-line CJK result was not pruned")
	}
	if strings.Contains(out, "chars pruned") {
		// Parse the number and compare against actual runes removed.
		rest := out[strings.LastIndex(out, "\n…["):]
		var dropped int
		if _, err := fmt.Sscanf(rest, "\n…[%d", &dropped); err != nil {
			t.Fatalf("cannot parse marker %q: %v", rest, err)
		}
		// head and tail are 3 lines each; the rest of the runes were dropped.
		head := strings.Join(lines[:pruneKeepLines], "\n")
		tail := strings.Join(lines[len(lines)-pruneKeepLines:], "\n")
		want := utf8.RuneCountInString(multi) - utf8.RuneCountInString(head) - utf8.RuneCountInString(tail)
		if dropped != want {
			t.Errorf("marker reports %d pruned, actual runes dropped %d", dropped, want)
		}
	}
}

// TestClearOldToolResultsClearsBeyondBudget checks the clearing step after a
// summary: the newest protected turn keeps its result whole, older results
// are replaced once the kept results fill the budget, each cleared result
// hands its full text to the saver and names the saved path, and the
// caller's history is left alone.
func TestClearOldToolResultsClearsBeyondBudget(t *testing.T) {
	items := toolHistory(6, 0, 4000)
	saved := map[string]string{}
	out, n := clearOldToolResults(items, func(callID, full string) string {
		saved[callID] = full
		return "/chat/outputs/cleared-" + callID + ".txt"
	}, 1, 1500)
	if n != 5 {
		t.Fatalf("cleared %d results, want 5 (turns 1-5; turn 6 is protected)", n)
	}
	if len(out) != len(items) {
		t.Fatalf("item count changed: %d -> %d", len(items), len(out))
	}
	for i, m := range out {
		fr, ok := m.Contents[0].(*message.FunctionResultContent)
		if !ok {
			continue
		}
		turn := i/3 + 1
		s := fr.Result.(string)
		cleared := strings.Contains(s, "[tool output cleared")
		if turn <= 5 && !cleared {
			t.Fatalf("turn %d result was not cleared: %.80q", turn, s)
		}
		if turn == 6 && cleared {
			t.Fatalf("the protected newest turn was cleared")
		}
		if turn == 1 && !strings.Contains(s, "full result saved to /chat/outputs/cleared-c1.txt") {
			t.Fatalf("cleared marker has no saved path: %q", s)
		}
	}
	if len(saved) != 5 {
		t.Fatalf("saver called for %d results, want 5", len(saved))
	}
	if full := saved["c1"]; !strings.Contains(full, "line 000:") || len(full) < 4000 {
		t.Fatalf("saver got %d chars, want the complete result", len(full))
	}
	if s := items[2].Contents[0].(*message.FunctionResultContent).Result.(string); strings.Contains(s, "cleared") {
		t.Fatalf("clearOldToolResults mutated the input history")
	}
	// A second pass finds nothing left to clear.
	if _, again := clearOldToolResults(out, nil, 1, 1500); again != 0 {
		t.Fatalf("second pass cleared %d results, want 0", again)
	}
}

// TestClearToolResultReusesSavedPath checks a result the prune layer already
// saved keeps that path in its cleared marker instead of calling the saver
// again (which would overwrite the full text with the shortened one).
func TestClearToolResultReusesSavedPath(t *testing.T) {
	pruned := "line 000: x\n…[900 chars pruned; full result saved to /chat/outputs/pruned-c1.txt]\nline 099: y"
	called := false
	got, cleared := clearToolResult(pruned, func(callID, full string) string {
		called = true
		return "/should/not/be/used"
	}, "c1")
	if !cleared {
		t.Fatal("a pruned result was not cleared")
	}
	if called {
		t.Fatal("the saver was called again for an already saved result")
	}
	if !strings.Contains(got, "full result saved to /chat/outputs/pruned-c1.txt") {
		t.Fatalf("cleared marker = %q, want the prune marker's saved path", got)
	}
	short, cleared := clearToolResult("tiny", nil, "c2")
	if cleared || short != "tiny" {
		t.Fatalf("short result was cleared: %q", short)
	}
}
