package app

import (
	"context"

	"yy/internal/applog"
	"yy/internal/approval"
	"yy/internal/desktop"
	"yy/internal/policy"
)

// desktopFocusAsk wraps the approval ask so a desktop_* tool runs with the
// window the person was looking at still in front. The approval dialog lives
// inside yy's window, so clicking Allow activates yy; without putting the
// earlier foreground window back, desktop_keyboard would type into yy's own
// chat box and desktop_mouse would click yy instead of the target window.
func desktopFocusAsk(ask func(context.Context, approval.Call) approval.Reply) func(context.Context, approval.Call) approval.Reply {
	return func(ctx context.Context, call approval.Call) approval.Reply {
		if !policy.IsDesktopTool(call.Name) {
			return ask(ctx, call)
		}
		front := desktop.ForegroundWindow()
		reply := ask(ctx, call)
		if reply.Answer == approval.AnswerAllow && front != 0 {
			if err := desktop.FocusWindow(ctx, front); err != nil {
				applog.Printf("desktop: could not put window %d back in front after approval: %v", front, err)
			}
		}
		return reply
	}
}
