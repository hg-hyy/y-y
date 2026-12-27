// Retry notes: a model request that fails transiently is retried, and the
// chat shows each wait so a rate-limited turn does not look stuck. The
// transport reads the callback from the request context, which runTurn
// attaches to the turn it belongs to.
package app

import (
	"context"
	"fmt"
	"time"

	"yy/internal/remote"
)

// RetryNotice is one wait before a retried model request. Attempt 0 means
// the retry succeeded and the status line can go.
type RetryNotice struct {
	Attempt  int
	Attempts int
	Wait     time.Duration
	Reason   string
}

// retryNoteKey carries the callback that shows a retry in the turn's note.
type retryNoteKey struct{}

// noteRetry reports a retry wait to the turn attached to ctx, if any.
func noteRetry(ctx context.Context, n RetryNotice) {
	if fn, ok := ctx.Value(retryNoteKey{}).(func(RetryNotice)); ok && fn != nil {
		fn(n)
	}
}

// retryNoteText is the line shown while a model request waits to be retried.
func retryNoteText(n RetryNotice) string {
	return fmt.Sprintf(tr("Model request failed (%s); retrying in %s (attempt %d/%d)",
		"模型请求失败（%s），%s 后重试（第 %d/%d 次）"),
		n.Reason, n.Wait.Round(100*time.Millisecond), n.Attempt, n.Attempts)
}

// withRetryNote makes the model retries of this turn show in t's note line
// while they wait. The returned clear drops the line once the turn moves on;
// the caller calls it when the run returns.
func (a *app) withRetryNote(ctx context.Context, t *turn) (context.Context, func()) {
	var last string
	clear := func() {
		prev := last
		last = ""
		if prev == "" {
			return
		}
		a.post(func() {
			if t.note != nil && t.note.Peek() == prev {
				t.note.Set("")
			}
		})
	}
	ctx = context.WithValue(ctx, retryNoteKey{}, func(n RetryNotice) {
		io := remote.TurnIOFrom(ctx)
		if n.Attempt == 0 {
			if io != nil {
				io.Publish(remote.Event{Type: remote.EventStatus, Phase: "running", Text: "yy 正在处理…"})
			}
			clear()
			return
		}
		msg := retryNoteText(n)
		if io != nil {
			io.Publish(remote.Event{Type: remote.EventStatus, Phase: "retrying", Text: msg})
		}
		last = msg
		a.post(func() {
			if t.note != nil {
				t.note.Set(msg)
			}
		})
	})
	return ctx, clear
}
