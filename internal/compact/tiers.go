// The three-layer context budget (Config.Tiers): a cheap local layer that
// prunes old tool results, the existing six-section summary, and a hard
// collapse that keeps only the summary and the newest few messages. Every
// layer is triggered by the share of the model's window the history takes,
// so a long chat sheds weight before the summarizer gets expensive and the
// history never outgrows the window after a summary.

package compact

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/microsoft/agent-framework-go/agent/compaction"
	"github.com/microsoft/agent-framework-go/message"

	"yy/internal/transcript"
)

const (
	// TierPrunePercent is the share of the window at which old tool results
	// are pruned to their first and last lines.
	TierPrunePercent = 50
	// TierSummaryPercent is the share of the window at which older history
	// is summarized.
	TierSummaryPercent = 70
	// TierCollapsePercent is the share of the window at which the history
	// is cut down to the summary and the newest messages.
	TierCollapsePercent = 90

	// tierProtectedTurns is how many of the newest turns keep their tool
	// results whole: pruning only touches turns older than these.
	tierProtectedTurns = 2
	// pruneKeepLines is how many lines of a pruned tool result are kept at
	// each end.
	pruneKeepLines = 3
	// pruneMinChars is the shortest tool result that is worth pruning.
	pruneMinChars = 400
	// tierCollapseKeepMessages is how many of the newest non-system messages
	// survive the hard collapse next to the summary.
	tierCollapseKeepMessages = 4
)

// percent is the share of the model's window the items take, in percent:
// the larger of the local estimate and the provider's count when one was
// given, so the layers measure what the meter shows.
func (c *Compactor) percent(items []*message.Message) int {
	window := c.cfg.window()
	if window <= 0 {
		return 0
	}
	return int(c.tokens(items) * 100 / int64(window))
}

// compactTiers runs the three layers in order: prune old tool results past
// the first threshold, summarize past the second, and hard-collapse past the
// third. A failed summary leaves the history exactly as it was, pruning
// included, so the caller retries on a later turn.
func (c *Compactor) compactTiers(ctx context.Context, items []*message.Message, force bool, res Result) ([]*message.Message, Result, error) {
	work := items
	if force || c.percent(work) >= c.cfg.prunePercent() {
		before := transcript.EstimateTokens(work)
		if out, n := pruneToolResults(work, prunedSaverFrom(ctx), c.cfg.protectTurns()); n > 0 {
			work = out
			res.Compacted = true
			res.Tier = "prune"
			// The provider's count described the request with the full tool
			// outputs: scale it by how much the local estimate shrank, so the
			// summary layer measures the trimmed history rather than the old.
			if c.observed > 0 && before > 0 {
				c.observed = c.observed * transcript.EstimateTokens(work) / before
			}
		}
	}
	if force || c.percent(work) >= c.cfg.summaryPercent() {
		if c.summarizer != nil {
			out, sres, err := c.summarize(ctx, work, Result{BeforeItems: len(work), BeforeTokens: transcript.EstimateTokens(work)})
			if err != nil {
				return items, Result{BeforeItems: len(items), BeforeTokens: transcript.EstimateTokens(items)}, err
			}
			if sres.Compacted {
				work = out
				res.Compacted = true
				res.Tier = "summary"
				res.Summary = sres.Summary
				// The summary replaced the older history: the provider's
				// count of the old request no longer describes what is
				// left, so the collapse layer measures the new history
				// locally rather than against the old size.
				if c.observed > 0 {
					c.observed = 0
				}
			}
		}
	}
	if c.percent(work) >= c.cfg.collapsePercent() || (force && hasSummary(work)) {
		if out, note, changed := hardCollapse(work); changed {
			work = out
			res.Compacted = true
			res.Tier = "collapse"
			if note != "" {
				if res.Summary == "" {
					res.Summary = note
				} else {
					res.Summary = strings.TrimRight(res.Summary, "\n") + "\n\n" + note
				}
			}
		}
	}
	res.AfterItems = len(work)
	res.AfterTokens = transcript.EstimateTokens(work)
	return work, res, nil
}

// pruneToolResults shortens the results of tool calls older than the newest
// tierProtectedTurns turns: each long result keeps its first and last
// pruneKeepLines lines with a marker saying how many characters went. It
// returns the new list and how many messages changed; the original list is
// returned when nothing was pruned.
func pruneToolResults(items []*message.Message, save func(callID, full string) string, protectTurns int) ([]*message.Message, int) {
	index := compaction.CreateMessageIndex(items, tokenCounter{})
	maxTurn := -1
	for _, g := range index.Groups {
		if g.TurnIndex != nil && *g.TurnIndex > maxTurn {
			maxTurn = *g.TurnIndex
		}
	}
	if protectTurns < 0 {
		protectTurns = 0
	}
	cutoff := maxTurn - protectTurns
	if cutoff < 0 {
		return items, 0
	}
	pos := make(map[*message.Message]int, len(items))
	for i, m := range items {
		if m != nil {
			pos[m] = i
		}
	}
	out := append([]*message.Message(nil), items...)
	pruned := 0
	for _, g := range index.Groups {
		if g.Kind != compaction.GroupKindToolCall || g.TurnIndex == nil || *g.TurnIndex > cutoff {
			continue
		}
		for _, m := range g.Messages {
			idx, ok := pos[m]
			if !ok {
				continue
			}
			if clone, changed := pruneMessage(m, save); changed {
				out[idx] = clone
				pruned++
			}
		}
	}
	if pruned == 0 {
		return items, 0
	}
	return out, pruned
}

// pruneMessage replaces each long tool result in the message with its
// shortened form; the message is cloned, so the caller's history is not
// touched.
func pruneMessage(m *message.Message, save func(callID, full string) string) (*message.Message, bool) {
	changed := false
	contents := make(message.Contents, len(m.Contents))
	for i, c := range m.Contents {
		fr, ok := c.(*message.FunctionResultContent)
		if !ok || fr == nil {
			contents[i] = c
			continue
		}
		s, ok := fr.Result.(string)
		if !ok {
			contents[i] = c
			continue
		}
		short, cut := truncateToolResult(s, save, fr.CallID)
		if !cut {
			contents[i] = c
			continue
		}
		clone := *fr
		clone.Result = short
		contents[i] = &clone
		changed = true
	}
	if !changed {
		return m, false
	}
	clone := m.Clone()
	clone.Contents = contents
	return clone, true
}

// truncateToolResult keeps the first and last pruneKeepLines lines of a long
// tool result (or the first and last runes of a long single-line result) and
// puts a marker between them naming how many characters were dropped. Every
// length and count here is in runes: mixing bytes for the threshold with
// runes for the kept text made CJK results prune at the wrong size and report
// a "chars pruned" number that was really bytes.
func truncateToolResult(s string, save func(callID, full string) string, callID string) (string, bool) {
	if utf8.RuneCountInString(s) <= pruneMinChars {
		return s, false
	}
	trimmed := strings.TrimRight(s, "\n")
	lines := strings.Split(trimmed, "\n")
	var head, tail string
	if len(lines) > pruneKeepLines*2 {
		head = strings.Join(lines[:pruneKeepLines], "\n")
		tail = strings.Join(lines[len(lines)-pruneKeepLines:], "\n")
	} else {
		runes := []rune(trimmed)
		keep := pruneMinChars / 4
		if keep < 40 {
			keep = 40
		}
		if len(runes) <= keep*2 {
			return s, false
		}
		head = string(runes[:keep])
		tail = string(runes[len(runes)-keep:])
	}
	dropped := utf8.RuneCountInString(s) - utf8.RuneCountInString(head) - utf8.RuneCountInString(tail)
	if dropped < 0 {
		dropped = 0
	}
	marker := fmt.Sprintf("\n…[%d chars pruned]\n", dropped)
	if save != nil {
		if saved := save(callID, s); saved != "" {
			marker = fmt.Sprintf("\n…[%d chars pruned; full result saved to %s]\n", dropped, saved)
		}
	}
	return head + marker + tail, true
}

// prunedSaverKey carries the prune saver through the context.
type prunedSaverKey struct{}

// WithPrunedSaver puts a saver in ctx: the prune layer calls it with the call
// id and the complete text of every tool result it shortens, and puts the
// returned path in the prune marker. A nil saver or an empty return leaves
// the marker as it was.
func WithPrunedSaver(ctx context.Context, save func(callID, full string) string) context.Context {
	if save == nil {
		return ctx
	}
	return context.WithValue(ctx, prunedSaverKey{}, save)
}

// prunedSaverFrom returns the prune saver in ctx, or nil.
func prunedSaverFrom(ctx context.Context) func(callID, full string) string {
	save, _ := ctx.Value(prunedSaverKey{}).(func(callID, full string) string)
	return save
}

// summaryGroupIndex returns the index of the first summary group in index: a
// group the framework marked as a summary, or one holding a message that
// starts with "[Summary]\n". It returns -1 when the history has none.
func summaryGroupIndex(index *compaction.MessageIndex) int {
	for i, g := range index.Groups {
		if g.Kind == compaction.GroupKindSummary {
			return i
		}
	}
	for i, g := range index.Groups {
		for _, m := range g.Messages {
			if m != nil && strings.HasPrefix(m.String(), "[Summary]\n") {
				return i
			}
		}
	}
	return -1
}

// hasSummary reports whether items carry a summary message.
func hasSummary(items []*message.Message) bool {
	return summaryGroupIndex(compaction.CreateMessageIndex(items, tokenCounter{})) >= 0
}

// hardCollapse keeps the summary, the system messages and the newest
// tierCollapseKeepMessages non-system messages, dropping every older group
// whole so tool calls stay paired with their results. The summary gets a
// note naming the range that was dropped; without a summary the collapse
// still runs and leaves a [Summary] notice saying the older history went
// without one, so a history over the window never stays past it. It reports
// the note and whether anything changed.
func hardCollapse(items []*message.Message) ([]*message.Message, string, bool) {
	index := compaction.CreateMessageIndex(items, tokenCounter{})
	summaryIdx := summaryGroupIndex(index)
	keep := make(map[int]bool, len(index.Groups))
	for i, g := range index.Groups {
		if g.Kind == compaction.GroupKindSystem {
			keep[i] = true
		}
	}
	if summaryIdx >= 0 {
		keep[summaryIdx] = true
	}
	keptMsgs := 0
	for i := len(index.Groups) - 1; i >= 0 && keptMsgs < tierCollapseKeepMessages; i-- {
		g := index.Groups[i]
		if keep[i] || i == summaryIdx {
			continue
		}
		keep[i] = true
		keptMsgs += len(g.Messages)
	}
	var dropped []*message.Message
	minTurn, maxTurn := -1, -1
	for i, g := range index.Groups {
		if keep[i] || g.Kind == compaction.GroupKindSystem || g.Kind == compaction.GroupKindSummary {
			continue
		}
		if g.TurnIndex != nil {
			if minTurn < 0 || *g.TurnIndex < minTurn {
				minTurn = *g.TurnIndex
			}
			if *g.TurnIndex > maxTurn {
				maxTurn = *g.TurnIndex
			}
		}
		dropped = append(dropped, g.Messages...)
	}
	if len(dropped) == 0 {
		return items, "", false
	}
	note := collapseNote(minTurn, maxTurn, len(dropped))
	if summaryIdx < 0 {
		note = collapseNoSummaryNote(minTurn, maxTurn, len(dropped))
	}
	out := make([]*message.Message, 0, len(items)-len(dropped)+1)
	inserted := false
	for i, g := range index.Groups {
		if !keep[i] {
			continue
		}
		if summaryIdx < 0 && !inserted && g.Kind != compaction.GroupKindSystem {
			out = append(out, collapseNotice(note))
			inserted = true
		}
		for _, m := range g.Messages {
			if i == summaryIdx && m != nil {
				out = append(out, annotateSummary(m, note))
				continue
			}
			out = append(out, m)
		}
	}
	if summaryIdx < 0 && !inserted {
		out = append(out, collapseNotice(note))
	}
	return out, note, true
}

// collapseNote names what the hard collapse dropped: the turns it covered
// when the groups carry turn numbers, and how many messages went.
func collapseNote(minTurn, maxTurn, dropped int) string {
	span := ""
	if minTurn >= 0 && maxTurn >= 0 {
		if minTurn == maxTurn {
			span = fmt.Sprintf("turn %d, ", minTurn)
		} else {
			span = fmt.Sprintf("turns %d-%d, ", minTurn, maxTurn)
		}
	}
	return fmt.Sprintf("(older history dropped: %s%d messages)", span, dropped)
}

// collapseNoSummaryNote is the note a collapse without a summary records:
// it names the dropped range and says plainly that no summary was made.
func collapseNoSummaryNote(minTurn, maxTurn, dropped int) string {
	span := ""
	if minTurn >= 0 && maxTurn >= 0 {
		if minTurn == maxTurn {
			span = fmt.Sprintf("turn %d, ", minTurn)
		} else {
			span = fmt.Sprintf("turns %d-%d, ", minTurn, maxTurn)
		}
	}
	return fmt.Sprintf("(older history dropped without a summary: %s%d messages)", span, dropped)
}

// collapseNotice is the summary-shaped message a collapse without a summary
// puts in front of the newest messages, so the model sees the older history
// is gone and no summary replaced it. The [Summary] prefix lets a later
// collapse find and annotate it like any other summary.
func collapseNotice(note string) *message.Message {
	return &message.Message{
		Role:     message.RoleAssistant,
		Contents: message.Contents{&message.TextContent{Text: "[Summary]\n" + note}},
	}
}

// annotateSummary clones the summary message and appends the collapse note
// to its text, keeping the [Summary] prefix first.
func annotateSummary(m *message.Message, note string) *message.Message {
	clone := m.Clone()
	for i, c := range clone.Contents {
		if tc, ok := c.(*message.TextContent); ok && tc != nil {
			n := *tc
			n.Text = strings.TrimRight(n.Text, "\n") + "\n\n" + note
			clone.Contents[i] = &n
			return clone
		}
	}
	return clone
}
