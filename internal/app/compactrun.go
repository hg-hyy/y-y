// Running the fallback summary over a chat's transcript: what the runtime's
// automatic compaction calls, and the lines the window shows about it.
package app

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/microsoft/agent-framework-go/message"

	"yy/internal/applog"
	"yy/internal/approval"
	"yy/internal/compact"
	"yy/internal/transcript"
)

// errCompactSuperseded reports that the transcript changed while the summary
// was being made (the chat was cleared or rewound), so the summary was not
// written over the new history.
var errCompactSuperseded = errors.New("the chat changed while the summary was being made")

// compactHistory runs the fallback summary over the chat's transcript. With
// force false it only runs when the estimated context is over the window
// minus the reserve; a successful summary replaces the transcript and is
// written to transcript.json. The summary replaces the first message, which
// carried the <context> block (AGENTS.md, skills, memory index), so a fresh
// context block is put back in front of the summary: after compaction the
// model still knows the folder and its long-term memory.
//
// The replacement is applied only when the transcript is still the one the
// summary was built from: a chat cleared, rewound or edited while the model
// was answering keeps its new history and errCompactSuperseded is returned.
func (a *app) compactHistory(ctx context.Context, c *conversation, store *transcript.Store, force bool, trigger string) (compact.Result, error) {
	if trigger == "" {
		trigger = "auto"
		if force {
			trigger = "overflow"
		}
	}
	comp := a.chatModel(c).getCompactor()
	if comp == nil {
		return compact.Result{}, nil
	}
	items, rev := store.Snapshot()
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
	if !res.Compacted {
		return res, nil
	}
	// Keep the turns compaction is about to drop searchable: archive every
	// message leaving the window with its turn number, skipping anything
	// already archived. The archive and the summary are built under the
	// store's lock, so they are only written while the transcript is still
	// the one the summary was made from.
	dir := store.Dir()
	turns := turnNumbers(items, store.MetaCopy().Turn)
	if _, applied := store.CompactIfRev(rev, func() []*message.Message {
		if dir != "" {
			if _, aerr := transcript.ArchiveItems(dir, items, turns); aerr != nil {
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
		return out
	}); !applied {
		return res, errCompactSuperseded
	}
	appendCompactEvent(dir, res, trigger)
	// The meter shows the compacted count at once, as the note above the
	// reply does, instead of waiting for the turn to end.
	a.post(a.bumpContext)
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
		res, err := a.compactHistory(ctx, c, store, false, "mid-turn")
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
			if comp := a.chatModel(c).getCompactor(); comp != nil && comp.Needs(store.ItemsCopy()) {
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

// compactTimeout bounds the one model call /compact makes, so a stalled
// endpoint gives the pending guard back instead of holding it forever. It is
// a variable so a test can shorten it.
var compactTimeout = 2 * time.Minute

// compactCommand summarizes the chat's older history now, whether or not
// automatic compaction is on, and writes the summary to the transcript.
//
// The model call runs in the background: it can stream for a long time, and
// doing it on the window's thread froze yy until the model answered. The
// exchange starts with a "compacting" notice whose text becomes the result
// when the call returns.
func (a *app) compactCommand(cmd string) {
	if a.busy.Peek() {
		a.notice(cmd, tr("A run is in flight: wait for it to finish or stop it before compacting.", "有任务正在进行：请等待完成或先停止，再压缩上下文。"))
		return
	}
	c := a.cur
	if c == nil {
		return
	}
	if c.compactPending.Load() {
		a.notice(cmd, tr("A compaction is running already: wait for it to finish.", "已在压缩上下文：请等待完成。"))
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
	if !c.compactPending.CompareAndSwap(false, true) {
		a.notice(cmd, tr("A compaction is running already: wait for it to finish.", "已在压缩上下文：请等待完成。"))
		return
	}
	pending := a.notice(cmd, tr("Compacting the context…", "正在压缩上下文…"))
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), compactTimeout)
		defer cancel()
		res, err := a.compactHistory(ctx, c, store, true, "manual")
		notice := compactCommandResult(res, err, ctx.Err() == context.DeadlineExceeded)
		a.post(func() {
			c.compactPending.Store(false)
			pending.text.Set(notice)
		})
	}()
}

// compactCommandResult turns the manual compaction's result into the notice
// the chat shows. It touches no window state, so it runs in the background
// call's goroutine.
func compactCommandResult(res compact.Result, err error, timedOut bool) string {
	if errors.Is(err, errCompactSuperseded) {
		return tr("Could not compact this chat: it changed while the summary was being made, so its new history was left as it is.",
			"无法压缩此聊天：生成摘要期间聊天发生了变化，新历史保持原样。")
	}
	if err != nil {
		if timedOut {
			return tr("Could not compact this chat: the model call timed out and was stopped, so the history was left as it was.",
				"无法压缩此聊天：模型调用超时已停止，历史记录保持原样。")
		}
		return tr("Could not compact this chat: ", "无法压缩此聊天：") + err.Error()
	}
	if !res.Compacted {
		return tr("Nothing to compact yet: the history is already short enough to keep as it is.", "暂无可压缩的内容：历史记录已经足够短，无需压缩。")
	}
	return fmt.Sprintf(tr("Compacted the history: %d messages (%d tokens) became %d messages (%d tokens).", "已压缩历史记录：%d 条消息（%d tokens）压缩为 %d 条消息（%d tokens）。"),
		res.BeforeItems, res.BeforeTokens, res.AfterItems, res.AfterTokens)
}
