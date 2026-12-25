package app

import (
	"fmt"

	"yy/internal/applog"
	"yy/internal/compact"
	"yy/internal/session"
)

func compactTriggerName(force bool) string {
	if force {
		return "overflow"
	}
	return "auto"
}

// appendCompactEvent records one completed compaction pass (any tier or
// trigger) in the session journal with a trigger-prefixed summary.
func appendCompactEvent(dir string, res compact.Result, trigger string) {
	if dir == "" {
		return
	}
	tier := res.Tier
	if tier == "" {
		tier = "summary"
	}
	text := fmt.Sprintf("%s: %d -> %d messages, %d -> %d tokens (%s)",
		trigger, res.BeforeItems, res.AfterItems, res.BeforeTokens, res.AfterTokens, tier)
	if err := session.AppendEvent(dir, session.Event{Type: "compact", Text: text}); err != nil {
		applog.Printf("compact journal event not saved: %v", err)
	}
}
