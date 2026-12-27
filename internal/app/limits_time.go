// Call timing for one turn: how long its model calls and tool calls took,
// kept on the turn's limiter so the turn stats, the reply's usage detail and
// the usage page can show where the time went.

package app

import (
	"time"

	"yy/internal/applog"
)

// NoteModelDuration records how long one model call took and logs it next to
// the call's token line, so a slow call is visible in the call log.
func (l *turnLimits) NoteModelDuration(d time.Duration) {
	if d <= 0 {
		return
	}
	l.mu.Lock()
	l.modelMS += d.Milliseconds()
	n, conv, model := l.usageCalls, l.lastConv, l.lastModel
	l.mu.Unlock()
	applog.Printf("model call %d (chat %d, model %s) took %d ms", n, conv, model, d.Milliseconds())
}

// NoteToolDuration records how long one tool call took; the per-call time
// is journaled with the tool event and the turn total reaches the usage line.
func (l *turnLimits) NoteToolDuration(d time.Duration) {
	if d <= 0 {
		return
	}
	l.mu.Lock()
	l.toolMS += d.Milliseconds()
	l.mu.Unlock()
}

// Durations returns the time spent in model calls and in tool calls so far,
// in milliseconds.
func (l *turnLimits) Durations() (modelMS, toolMS int64) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.modelMS, l.toolMS
}

// Calls returns how many tool calls this limiter has counted so far.
func (l *turnLimits) Calls() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.calls
}
