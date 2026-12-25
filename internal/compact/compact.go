// Package compact is the fallback summary when a chat's history outgrows the
// model's context window: older message groups are summarized by the model
// into one summary message, while the most recent messages stay intact.
//
// The grouping and summarization come from the framework's compaction
// package; this package chooses the thresholds, the prompt and the tokens
// kept, and works on a plain message list so the transcript store can write
// the result back.
package compact

import (
	"context"
	"fmt"
	"strings"
	"sync"

	"github.com/microsoft/agent-framework-go/agent/compaction"
	"github.com/microsoft/agent-framework-go/message"

	"yy/internal/transcript"
)

const (
	// DefaultReserveTokens is the room left for the next answer when the
	// context window is checked.
	DefaultReserveTokens = 16384
	// DefaultKeepRecentTokens is how much of the newest history is kept
	// verbatim after a summary.
	DefaultKeepRecentTokens = 20000
	// DefaultWindowTokens is used when the model's window is not known.
	DefaultWindowTokens = 128000
)

// SummarySections are the seven Markdown headings a summary must carry, so
// the next turn knows the goal, the rules it works under, the exact facts it
// must not lose, what happened, the files involved, what is still open and
// what comes next.
var SummarySections = []string{"Goal", "Constraints", "Hard Facts", "Progress", "Files", "Open Questions", "Next Steps"}

// SummaryPrompt asks the model for the seven sections a summary must carry.
const SummaryPrompt = `You are a conversation summarizer. Summarize the older part of the conversation below so the assistant can continue the work without the original messages.

Preserve key facts, decisions, user preferences, file paths, commands and tool results that matter. Omit greetings and redundant exchanges. Be factual and brief.

Reply with Markdown that has exactly these seven sections:

## Goal
What the user is trying to achieve.

## Constraints
Rules, limits and preferences the user stated that must keep being respected.

## Hard Facts
Exact values that must survive verbatim: file paths, commands, identifiers, error messages and numbers. Copy them in backticks, one per line with a short label, e.g. "- build: go test ./...".

## Progress
What has been done so far, including important findings and tool outcomes.

## Files
Files, folders and paths that were read, written or mentioned, and what changed in them.

## Open Questions
Anything still unclear or unverified.

## Next Steps
What remains to be done or should happen next.

Do not write a <compaction_archives> block or archive paths yourself; it is added automatically.` + "\n\n" + summaryAnchorRules

// Config is when compaction runs and how much history it keeps.
type Config struct {
	// WindowTokens is the model's context window; zero uses
	// DefaultWindowTokens.
	WindowTokens int
	// ReserveTokens is the room kept free for the answer; zero uses
	// DefaultReserveTokens.
	ReserveTokens int
	// KeepRecentTokens is the newest history kept verbatim; zero uses
	// DefaultKeepRecentTokens.
	KeepRecentTokens int
	// Tiers turns on the three-layer budget instead of a single summary
	// threshold: old tool results are pruned past TierPrunePercent, older
	// history is summarized past TierSummaryPercent, and everything but the
	// summary and the last few messages is dropped past TierCollapsePercent.
	Tiers bool
	// PrunePercent, SummaryPercent and CollapsePercent are the tier
	// thresholds as a share of the window in percent (5 to 99); zero uses
	// TierPrunePercent (50), TierSummaryPercent (70) and TierCollapsePercent
	// (90).
	PrunePercent    int
	SummaryPercent  int
	CollapsePercent int
	// ProtectTurns is how many of the newest turns keep their tool results
	// whole when pruning; zero uses tierProtectedTurns (2).
	ProtectTurns int
}

// prunePercent is the prune tier's threshold, clamped to 5..99.
func (c Config) prunePercent() int { return clampTierPercent(c.PrunePercent, TierPrunePercent) }

// summaryPercent is the summary tier's threshold, clamped to 5..99.
func (c Config) summaryPercent() int { return clampTierPercent(c.SummaryPercent, TierSummaryPercent) }

// collapsePercent is the collapse tier's threshold, clamped to 5..99.
func (c Config) collapsePercent() int {
	return clampTierPercent(c.CollapsePercent, TierCollapsePercent)
}

// protectTurns is how many of the newest turns pruning leaves whole.
func (c Config) protectTurns() int {
	if c.ProtectTurns > 0 {
		return c.ProtectTurns
	}
	return tierProtectedTurns
}

// clampTierPercent keeps a tier threshold in 5..99, else the default.
func clampTierPercent(v, def int) int {
	if v >= 5 && v <= 99 {
		return v
	}
	return def
}

func (c Config) window() int {
	if c.WindowTokens > 0 {
		return c.WindowTokens
	}
	return DefaultWindowTokens
}

func (c Config) reserve() int {
	if c.ReserveTokens > 0 {
		return c.ReserveTokens
	}
	return DefaultReserveTokens
}

func (c Config) keepRecent() int {
	if c.KeepRecentTokens > 0 {
		return c.KeepRecentTokens
	}
	keep := DefaultKeepRecentTokens
	// A window smaller than the default keeps at most a quarter of itself
	// verbatim; otherwise the target would sit above the whole history and
	// the summary would never drop anything.
	if quarter := c.window() / 4; quarter > 0 && quarter < keep {
		keep = quarter
	}
	return keep
}

// Limit is the largest estimated token count that needs no compaction: the
// window minus the reserve.
func (c Config) Limit() int {
	limit := c.window() - c.reserve()
	if limit < 0 {
		return 0
	}
	return limit
}

// Result says what one Compact call did.
type Result struct {
	Compacted    bool
	BeforeItems  int
	AfterItems   int
	BeforeTokens int64
	AfterTokens  int64
	// Summary is the text of the summary message without its [Summary] prefix.
	Summary string
	// Tier names the deepest layer that changed the history: "prune",
	// "summary" or "collapse"; empty when nothing ran.
	Tier string
}

// Compactor summarizes older history with a Summarizer.
type Compactor struct {
	cfg        Config
	summarizer compaction.Summarizer
	// observed is the provider's own count of the last request's input
	// tokens. It counts the system prompt and the tool schemas too, and
	// tokenizes differently, so it can sit well above the local estimate
	// of the history; the thresholds measure whichever is larger.
	observed int64
	// learned is the window clamp learned from a provider refusal. It is a
	// pointer so withObserved's copy shares it with every chat.
	learned *learnedWindow
}

// learnedWindow is the tightest window a provider refusal has taught; zero
// means nothing was learned and the configured window stands.
type learnedWindow struct {
	mu     sync.RWMutex
	window int
}

// New makes a compactor. A nil summarizer leaves compaction a no-op.
func New(cfg Config, summarizer compaction.Summarizer) *Compactor {
	return &Compactor{cfg: cfg, summarizer: summarizer, learned: &learnedWindow{}}
}

// ClampWindow lowers the window to a bound learned from a provider refusal
// (compact.ParseRejectedLimit). Only a tighter bound is kept, and every chat
// sharing the compactor sees it at once.
func (c *Compactor) ClampWindow(limit int) {
	if c.learned == nil || limit <= 0 {
		return
	}
	c.learned.mu.Lock()
	defer c.learned.mu.Unlock()
	if c.learned.window == 0 || limit < c.learned.window {
		c.learned.window = limit
	}
}

// window is the context window the thresholds measure against: the
// configured window, lowered by a learned bound when there is one.
func (c *Compactor) window() int {
	w := c.cfg.window()
	if c.learned != nil {
		c.learned.mu.RLock()
		l := c.learned.window
		c.learned.mu.RUnlock()
		if l > 0 && l < w {
			w = l
		}
	}
	return w
}

// reserve is the room kept for the answer: the configured reserve, shrunk to
// a quarter of the window when a learned bound made the window smaller than
// the reserve itself.
func (c *Compactor) reserve() int {
	w := c.window()
	r := c.cfg.reserve()
	if w > 0 && r >= w {
		r = w / 4
	}
	return r
}

// Limit is the estimated token count above which compaction runs.
func (c *Compactor) Limit() int {
	limit := c.window() - c.reserve()
	if limit < 0 {
		return 0
	}
	return limit
}

// keepRecent is how much of the newest history stays verbatim: the
// configured amount, or at most a quarter of the (possibly learned) window
// when none was set.
func (c *Compactor) keepRecent() int {
	if c.cfg.KeepRecentTokens > 0 {
		return c.cfg.KeepRecentTokens
	}
	keep := DefaultKeepRecentTokens
	if quarter := c.window() / 4; quarter > 0 && quarter < keep {
		keep = quarter
	}
	return keep
}

// tokens is the size the thresholds measure: the larger of the local
// estimate of items and the provider's count when one was given.
func (c *Compactor) tokens(items []*message.Message) int64 {
	n := transcript.EstimateTokens(items)
	if c.observed > n {
		return c.observed
	}
	return n
}

// Needs reports whether items are over the window minus the reserve; with
// Tiers on, whether they are over the first layer's share of the window.
func (c *Compactor) Needs(items []*message.Message) bool {
	if c.cfg.Tiers {
		return c.percent(items) >= c.cfg.prunePercent()
	}
	return c.tokens(items) > int64(c.Limit())
}

// Compact summarizes the oldest message groups until the remaining history is
// below KeepRecentTokens. When force is false it does nothing unless Needs is
// true. With Tiers on it runs the three layers instead: prune, summarize,
// collapse. It returns the original list when nothing was compacted.
func (c *Compactor) Compact(ctx context.Context, items []*message.Message, force bool) ([]*message.Message, Result, error) {
	return c.CompactObserved(ctx, items, force, 0)
}

// CompactObserved is Compact with the provider's own count of the request's
// input tokens (observed; 0 when unknown). The thresholds measure the larger
// of that count and the local estimate, so a history the provider already
// sees near the window is compacted even when the local estimate is low.
func (c *Compactor) CompactObserved(ctx context.Context, items []*message.Message, force bool, observed int64) ([]*message.Message, Result, error) {
	c = c.withObserved(observed)
	// The "before" count is what the thresholds measured: the larger of the
	// local estimate and the provider's count, so the reported shrink matches
	// what the meter showed.
	res := Result{BeforeItems: len(items), BeforeTokens: c.tokens(items)}
	if c.cfg.Tiers {
		return c.compactTiers(ctx, items, force, res)
	}
	if !force && !c.Needs(items) {
		return items, res, nil
	}
	return c.summarize(ctx, items, res)
}

// withObserved returns a copy of c measuring against observed; the compactor
// itself is shared by every chat, so one call's count never leaks into
// another.
func (c *Compactor) withObserved(observed int64) *Compactor {
	if observed <= 0 {
		// Still a copy: the layers clear the count after a summary, and
		// the compactor itself is shared by every chat.
		observed = 0
	}
	cp := *c
	cp.observed = observed
	return &cp
}

// summarize is the single-threshold layer: it summarizes the oldest message
// groups until the remaining history is below KeepRecentTokens.
func (c *Compactor) summarize(ctx context.Context, items []*message.Message, res Result) ([]*message.Message, Result, error) {
	if c.summarizer == nil {
		return items, res, nil
	}
	index := compaction.CreateMessageIndex(items, tokenCounter{})
	minimumPreserved := 1
	prompt := SummaryPrompt
	checked := &structuredSummarizer{inner: c.summarizer}
	strategy := &compaction.SummarizationStrategy{
		Trigger:                compaction.Always(),
		Target:                 compaction.TokensBelow(c.keepRecent()),
		Summarizer:             checked,
		MinimumPreservedGroups: &minimumPreserved,
		SummarizationPrompt:    &prompt,
	}
	changed, err := strategy.Compact(ctx, index)
	if err != nil {
		return items, res, err
	}
	if !changed {
		// The framework swallows a summarizer error and leaves the history
		// as it was; hand the reason back so the caller can log it.
		if checked.lastErr != nil {
			return items, res, checked.lastErr
		}
		return items, res, nil
	}
	out := index.IncludedMessages()
	// The summary replaced the older history: the kept tail still holds the
	// tool results of the last turns, and the oldest of those are cleared to
	// one-line markers so only the newest keepTokens worth stay whole.
	if cleared, n := clearOldToolResults(out, prunedSaverFrom(ctx), c.cfg.protectTurns(), clearKeepToolTokens); n > 0 {
		out = cleared
	}
	res.Compacted = true
	res.AfterItems = len(out)
	res.AfterTokens = transcript.EstimateTokens(out)
	for _, m := range out {
		if m == nil {
			continue
		}
		if text := m.String(); strings.HasPrefix(text, "[Summary]\n") {
			res.Summary = strings.TrimPrefix(text, "[Summary]\n")
			break
		}
	}
	return out, res, nil
}

// structuredSummarizer checks that a summary carries every SummarySections
// heading. One that misses any is asked for again once with the missing
// headings named; when the second attempt still misses sections the summary
// is refused, so the history is left as it was rather than replaced by a
// broken summary. A valid summary then gets the previous summary's hard
// facts carried over (finalizeSummary) before it is returned.
type structuredSummarizer struct {
	inner   compaction.Summarizer
	lastErr error
}

// MissingSections returns the SummarySections that text does not carry as a
// Markdown heading. Heading level, a leading number ("## 1. Goal") and a
// trailing colon are accepted, and case is ignored.
func MissingSections(text string) []string {
	found := map[string]bool{}
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimSpace(strings.TrimLeft(line, "#"))
		line = strings.TrimRight(line, ":：")
		line = strings.TrimSpace(line)
		// Drop a leading list number such as "1." or "1)".
		for i := 0; i < len(line) && line[i] >= '0' && line[i] <= '9'; i++ {
			if i+1 < len(line) && (line[i+1] == '.' || line[i+1] == ')') {
				line = strings.TrimSpace(line[i+2:])
				break
			}
		}
		found[strings.ToLower(line)] = true
	}
	var missing []string
	for _, sec := range SummarySections {
		if !found[strings.ToLower(sec)] {
			missing = append(missing, sec)
		}
	}
	return missing
}

func (s *structuredSummarizer) Summarize(ctx context.Context, msgs []*message.Message) (string, error) {
	s.lastErr = nil
	// The previous summary's hard facts are checked against the new answer,
	// so it is read before the request rewrite drops its message.
	prev := previousSummaryText(msgs)
	// When the history already carries a previous summary, the request
	// becomes incremental: the old summary moves into the system prompt and
	// only the new messages follow it.
	req, inc := incrementalRequest(msgs)
	if !inc {
		// First summary: hand the model the concrete handles mentioned in the
		// source so identifiers mentioned once cannot vanish silently.
		if block := identifiersBlock(msgs); block != "" && len(req) > 0 {
			req = append([]*message.Message(nil), req...)
			req[0] = replacePromptText(req[0], SummaryPrompt+"\n\n"+block)
		}
	}
	text, err := s.inner.Summarize(ctx, req)
	if err != nil {
		s.lastErr = err
		return "", err
	}
	missing := MissingSections(text)
	if len(missing) == 0 {
		return finalizeSummary(text, prev), nil
	}
	asst := message.NewText(text)
	asst.Role = message.RoleAssistant
	fix := message.NewText(fmt.Sprintf("Your summary is missing these sections: %s. Reply again with the complete summary, using exactly the seven Markdown headings: %s.",
		strings.Join(missing, ", "), strings.Join(SummarySections, ", ")))
	fix.Role = message.RoleUser
	second, err := s.inner.Summarize(ctx, append(append([]*message.Message(nil), req...), asst, fix))
	if err != nil {
		s.lastErr = err
		return "", err
	}
	if still := MissingSections(second); len(still) > 0 {
		s.lastErr = fmt.Errorf("summary is missing sections after a retry: %s", strings.Join(still, ", "))
		return "", s.lastErr
	}
	return finalizeSummary(second, prev), nil
}

// tokenCounter estimates tokens the same way the transcript store does: CJK
// characters about one token each, other text about four characters to a
// token (transcript.EstimateTextTokens).
type tokenCounter struct{}

func (tokenCounter) CountTokens(s string) int {
	return int(transcript.EstimateTextTokens(s))
}
