package app

import (
	"context"
	"testing"

	"yy/internal/approval"
)

// TestDesktopFocusAskPassesOtherToolsThrough checks the wrapper does not
// touch tools outside the desktop_* family.
func TestDesktopFocusAskPassesOtherToolsThrough(t *testing.T) {
	calls := 0
	wrapped := desktopFocusAsk(func(_ context.Context, c approval.Call) approval.Reply {
		calls++
		if c.Name != "bash" {
			t.Errorf("ask got %q, want bash", c.Name)
		}
		return approval.Reply{Answer: approval.AnswerDeny}
	})
	if got := wrapped(context.Background(), approval.Call{Name: "bash"}); got.Answer != approval.AnswerDeny {
		t.Errorf("answer = %v, want deny", got.Answer)
	}
	if calls != 1 {
		t.Errorf("ask called %d times, want 1", calls)
	}
}

// TestDesktopFocusAskReturnsTheAnswerForDesktopTools checks a desktop_* call
// still gets the person's answer back after the focus restore step.
func TestDesktopFocusAskReturnsTheAnswerForDesktopTools(t *testing.T) {
	for _, answer := range []approval.Answer{approval.AnswerDeny, approval.AnswerAllow} {
		calls := 0
		wrapped := desktopFocusAsk(func(_ context.Context, c approval.Call) approval.Reply {
			calls++
			if c.Name != "desktop_keyboard" {
				t.Errorf("ask got %q, want desktop_keyboard", c.Name)
			}
			return approval.Reply{Answer: answer}
		})
		if got := wrapped(context.Background(), approval.Call{Name: "desktop_keyboard"}); got.Answer != answer {
			t.Errorf("answer = %v, want %v", got.Answer, answer)
		}
		if calls != 1 {
			t.Errorf("ask called %d times, want 1", calls)
		}
	}
}
