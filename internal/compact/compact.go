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
	"strings"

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

// SummaryPrompt asks the model for the three sections a summary must carry,
// so the next turn knows the goal, what happened and what comes next.
const SummaryPrompt = `You are a conversation summarizer. Summarize the older part of the conversation below so the assistant can continue the work without the original messages.

Preserve key facts, decisions, user preferences, file paths, commands and tool results that matter. Omit greetings and redundant exchanges. Be factual and brief.

Reply with Markdown that has exactly these three sections:

## Goal
What the user is trying to achieve.

## Progress
What has been done so far, including important findings and tool outcomes.

## Next Steps
What remains to be done or should happen next.`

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
}

// Compactor summarizes older history with a Summarizer.
type Compactor struct {
	cfg        Config
	summarizer compaction.Summarizer
}

// New makes a compactor. A nil summarizer leaves compaction a no-op.
func New(cfg Config, summarizer compaction.Summarizer) *Compactor {
	return &Compactor{cfg: cfg, summarizer: summarizer}
}

// Limit is the estimated token count above which compaction runs.
func (c *Compactor) Limit() int { return c.cfg.Limit() }

// Needs reports whether items are over the window minus the reserve.
func (c *Compactor) Needs(items []*message.Message) bool {
	return transcript.EstimateTokens(items) > int64(c.cfg.Limit())
}

// Compact summarizes the oldest message groups until the remaining history is
// below KeepRecentTokens. When force is false it does nothing unless Needs is
// true. It returns the original list when nothing was compacted.
func (c *Compactor) Compact(ctx context.Context, items []*message.Message, force bool) ([]*message.Message, Result, error) {
	res := Result{BeforeItems: len(items), BeforeTokens: transcript.EstimateTokens(items)}
	if !force && !c.Needs(items) {
		return items, res, nil
	}
	if c.summarizer == nil {
		return items, res, nil
	}
	index := compaction.CreateMessageIndex(items, tokenCounter{})
	minimumPreserved := 1
	prompt := SummaryPrompt
	strategy := &compaction.SummarizationStrategy{
		Trigger:                compaction.Always(),
		Target:                 compaction.TokensBelow(c.cfg.keepRecent()),
		Summarizer:             c.summarizer,
		MinimumPreservedGroups: &minimumPreserved,
		SummarizationPrompt:    &prompt,
	}
	changed, err := strategy.Compact(ctx, index)
	if err != nil {
		return items, res, err
	}
	if !changed {
		return items, res, nil
	}
	out := index.IncludedMessages()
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

// tokenCounter estimates tokens the same way the transcript store does: CJK
// characters about one token each, other text about four characters to a
// token (transcript.EstimateTextTokens).
type tokenCounter struct{}

func (tokenCounter) CountTokens(s string) int {
	return int(transcript.EstimateTextTokens(s))
}
