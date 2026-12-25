// Running the fallback summary over a chat's transcript: what the runtime's
// automatic compaction calls, and the lines the window shows about it.
package app

import (
	"context"
	"fmt"
	"strings"

	"github.com/microsoft/agent-framework-go/message"

	"yy/internal/applog"
	"yy/internal/approval"
	"yy/internal/compact"
	"yy/internal/session"
	"yy/internal/transcript"
)

// compactHistory runs the fallback summary over the chat's transcript. With
// force false it only runs when the estimated context is over the window
// minus the reserve; a successful summary replaces the transcript and is
// written to transcript.json. The summary replaces the first message, which
// carried the <context> block (AGENTS.md, skills, memory index), so a fresh
// context block is put back in front of the summary: after compaction the
// model still knows the folder and its long-term memory.
func (a *app) compactHistory(ctx context.Context, c *conversation, store *transcript.Store, force bool) (compact.Result, error) {
	comp := a.model.getCompactor()
	if comp == nil {
		return compact.Result{}, nil
	}
	items := store.ItemsCopy()
	if dir := store.Dir(); dir != "" {
		// A tool result the prune layer shortens keeps its full text under
		// the chat's outputs folder, with the path in the prune marker.
		ctx = compact.WithPrunedSaver(ctx, func(callID, full string) string {
			return savePrunedOutput(dir, callID, full)
		})
	}
	// The provider's count of the last request is the truest measure of
	// how full the window is: it counts the system prompt and the tool
	// schemas too, and its tokenizer can count far more than the local
	// estimate of the history alone.
	var observed int64
	if m := store.MetaCopy(); m.LastContextTokens > 0 {
		observed = m.LastContextTokens
	}
	out, res, err := comp.CompactObserved(ctx, items, force, observed)
	if err != nil {
		return res, err
	}
	if res.Compacted {
		// Keep the turns compaction is about to drop searchable: archive
		// every message leaving the window with its turn number, skipping
		// anything already archived.
		if dir := store.Dir(); dir != "" {
			if _, aerr := transcript.ArchiveItems(dir, items, turnNumbers(items, store.MetaCopy().Turn)); aerr != nil {
				applog.Printf("transcript archive not saved: %v", aerr)
			} else {
				// The summary is lossy: point the model at the archive of
				// what compaction just dropped, so exact paths, commands
				// and errors stay one grep away.
				out = compact.WithArchivePointer(out, []string{transcript.ArchivePath(dir)})
			}
		}
		if c != nil && !(a.approval != nil && a.mode() == approval.Unsafe) {
			// A prune-only pass leaves the first message (with its <context>
			// block) in place, so putting a fresh block after it would stack
			// duplicates on every prune. Only inject when the first message
			// no longer carries the block, e.g. after a summary replaced it.
			if block := a.contextBlockFor(c, openingPrompt(out)); block != "" && !hasContextBlock(out) {
				note := userMessage(block, nil)
				if len(out) > 0 {
					out = append([]*message.Message{out[0], note}, out[1:]...)
				} else {
					out = []*message.Message{note}
				}
			}
		}
		store.Compact(out)
		// The meter shows the compacted count at once, as the note above the
		// reply does, instead of waiting for the turn to end.
		a.post(a.bumpContext)
	}
	return res, nil
}

// openingPrompt is the first prompt in a history that is not a <context>
// block: the message the zero-injection memory gate matches on when a fresh
// context block is injected after compaction.
func openingPrompt(items []*message.Message) string {
	for _, m := range items {
		if m == nil || m.Role != message.RoleUser {
			continue
		}
		if text := transcript.ShownPrompt(m); text != "" {
			return text
		}
	}
	return ""
}

// hasContextBlock reports whether the first message already starts with a
// <context> block, in which case a compaction pass that kept it must not
// add another copy.
func hasContextBlock(items []*message.Message) bool {
	if len(items) == 0 || items[0] == nil {
		return false
	}
	for _, c := range items[0].Contents {
		if tc, ok := c.(*message.TextContent); ok && tc != nil {
			return strings.HasPrefix(strings.TrimSpace(tc.Text), "<context>")
		}
	}
	return false
}

// midTurnCompactKey carries the callback the history provider runs before
// each model call of a turn: when the history has grown over the compaction
// threshold while the turn is still running, it is compacted there instead
// of waiting for the next turn.
type midTurnCompactKey struct{}

// withMidTurnCompact attaches fn to ctx so the model calls made under it
// check the history before sending it.
func withMidTurnCompact(ctx context.Context, fn func(context.Context, *transcript.Store)) context.Context {
	return context.WithValue(ctx, midTurnCompactKey{}, fn)
}

// beforeModelCall is the history provider's hook before each model call: it
// runs the mid-turn compaction attached to the call's context, when there is
// one.
func (a *app) beforeModelCall(ctx context.Context, store *transcript.Store) {
	if fn, ok := ctx.Value(midTurnCompactKey{}).(func(context.Context, *transcript.Store)); ok && fn != nil {
		fn(ctx, store)
	}
}

// withMidTurnCompaction wires the history provider's before-model-call hook
// and returns the app, so the constructor keeps its single return.
func (a *app) withMidTurnCompaction() *app {
	a.history.BeforeInvoke = a.beforeModelCall
	return a
}

// midTurnCompactor returns the check run before every model call of a turn:
// when the history has grown over the compaction threshold mid-turn (a long
// turn's tool results add up), the same automatic compaction the turn start
// runs happens now, so the rest of the turn sends the smaller history
// instead of paying for the whole growth on every call. Once a summary or
// collapse pass leaves the history still over the threshold, it stops trying
// for the rest of the turn, so one oversized tool result does not run the
// summarizer on every call; the next turn start tries again.
func (a *app) midTurnCompactor(conv int, c *conversation, sink runSink) func(context.Context, *transcript.Store) {
	stopped := false
	return func(ctx context.Context, store *transcript.Store) {
		if stopped || store == nil {
			return
		}
		res, err := a.compactHistory(ctx, c, store, false)
		if err != nil {
			stopped = true
			applog.Printf("mid-turn compaction failed (chat %d): %v", conv, err)
			return
		}
		if !res.Compacted {
			return
		}
		applog.Printf("automatic compaction (chat %d, %s, mid-turn): %d -> %d items, %d -> %d tokens", conv, res.Tier,
			res.BeforeItems, res.AfterItems, res.BeforeTokens, res.AfterTokens)
		if sink.note != nil {
			sink.note(res)
		}
		if a.c != nil {
			a.post(func() {
				if a.c != nil {
					a.c.Toast(compactedNote(res))
				}
			})
		}
		if res.Tier == "summary" || res.Tier == "collapse" {
			if comp := a.model.getCompactor(); comp != nil && comp.Needs(store.ItemsCopy()) {
				stopped = true
			}
		}
	}
}

// compactFailedToast tells the person in the window that the summary could
// not be made; the log already holds the reason. Headless runs have no
// window to tell.
func (a *app) compactFailedToast() {
	if a.c == nil {
		return
	}
	a.post(func() {
		if a.c != nil {
			a.c.Toast(tr("Automatic compaction failed; the chat was left as it was.", "自动压缩失败，对话保持原样。"))
		}
	})
}

// compactedNote is the line a chat shows when automatic compaction changed
// its history: which layer ran and how much the history shrank.
func compactedNote(res compact.Result) string {
	var what string
	switch res.Tier {
	case "prune":
		what = tr("older tool outputs were trimmed", "已裁剪较早的工具输出")
	case "collapse":
		what = tr("the history was reduced to the summary and the newest messages", "已折叠为摘要和最近几条消息")
	default:
		what = tr("older history was summarized", "较早的历史已总结为摘要")
	}
	return fmt.Sprintf(tr("Context compacted: %s (%d → %d messages, %s → %s tokens).",
		"上下文已压缩：%s（%d → %d 条消息，%s → %s tokens）。"),
		what, res.BeforeItems, res.AfterItems, fmtTokens(res.BeforeTokens), fmtTokens(res.AfterTokens))
}

// compactCommand summarizes the chat's older history now, whether or not
// automatic compaction is on, and writes the summary to the transcript.
func (a *app) compactCommand(cmd string) {
	if a.busy.Peek() {
		a.notice(cmd, tr("A run is in flight: wait for it to finish or stop it before compacting.", "有任务正在进行：请等待完成或先停止，再压缩上下文。"))
		return
	}
	c := a.cur
	if c == nil {
		return
	}
	store := a.ensureStore(c)
	if store == nil {
		a.notice(cmd, tr("Could not open this chat: ", "无法打开此聊天：")+
			storeErrorText(c, tr("its transcript folder could not be opened.", "无法打开聊天记录文件夹。")))
		return
	}
	if store.Empty() {
		a.notice(cmd, tr("Nothing to compact yet.", "暂无可压缩的内容。"))
		return
	}
	res, err := a.compactHistory(context.Background(), c, store, true)
	if err != nil {
		a.notice(cmd, tr("Could not compact this chat: ", "无法压缩此聊天：")+err.Error())
		return
	}
	if !res.Compacted {
		a.notice(cmd, tr("Nothing to compact yet: the history is already short enough to keep as it is.", "暂无可压缩的内容：历史记录已经足够短，无需压缩。"))
		return
	}
	_ = session.AppendEvent(store.Dir(), session.Event{
		Type: "compact",
		Text: fmt.Sprintf("%d -> %d messages, %d -> %d tokens", res.BeforeItems, res.AfterItems, res.BeforeTokens, res.AfterTokens),
	})
	a.notice(cmd, fmt.Sprintf(tr("Compacted the history: %d messages (%d tokens) became %d messages (%d tokens).", "已压缩历史记录：%d 条消息（%d tokens）压缩为 %d 条消息（%d tokens）。"),
		res.BeforeItems, res.BeforeTokens, res.AfterItems, res.AfterTokens))
}
