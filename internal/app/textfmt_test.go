package app

import (
	"strings"
	"testing"
	"time"
)

// TestWhenUsesCalendarDays pins the chat list's time: a chat from today
// shows its time, a chat from before today shows the day even when it is
// less than 24 hours ago, and a chat from another year carries the year.
func TestWhenUsesCalendarDays(t *testing.T) {
	loc := time.FixedZone("CST", 8*3600)
	now := time.Date(2026, 12, 29, 12, 49, 0, 0, loc)
	if got := whenAt(time.Date(2026, 12, 29, 10, 5, 0, 0, loc), now); got != "10:05" {
		t.Errorf("today's chat = %q, want 10:05", got)
	}
	if got, want := whenAt(now.Add(-5*time.Minute), now), plural(5, tr("min ago", "分钟前")); got != want {
		t.Errorf("five minutes ago = %q, want %q", got, want)
	}
	if got, want := whenAt(now.Add(-20*time.Second), now), tr("just now", "刚刚"); got != want {
		t.Errorf("just now = %q, want %q", got, want)
	}
	// Yesterday afternoon is less than 24 hours ago, yet it is not today:
	// it must show the day, not "13:27" as if it were today's chat.
	for _, at := range []time.Time{
		time.Date(2026, 12, 28, 13, 27, 0, 0, loc),
		time.Date(2026, 12, 28, 23, 0, 0, 0, loc),
	} {
		if got, want := whenAt(at, now), tr("yesterday", "昨天"); got != want {
			t.Errorf("yesterday's chat at %s = %q, want %q", at.Format("15:04"), got, want)
		}
	}
	// Two days ago is less than 48 hours ago: still a date, not "yesterday".
	if got := whenAt(time.Date(2026, 12, 27, 23, 0, 0, 0, loc), now); !strings.Contains(got, "27") {
		t.Errorf("two days ago = %q, want a date with the day", got)
	}
	// A chat from another year carries the year.
	if got := whenAt(time.Date(2025, 12, 28, 13, 27, 0, 0, loc), now); !strings.Contains(got, "2025") {
		t.Errorf("last year's chat = %q, want the year in it", got)
	}
}

// TestMessageTimeAddsDateForOlderMessages checks a message from before today
// carries its day beside its time, while today's message keeps the time only.
func TestMessageTimeAddsDateForOlderMessages(t *testing.T) {
	loc := time.FixedZone("CST", 8*3600)
	now := time.Date(2026, 12, 29, 12, 49, 0, 0, loc)
	if got := messageTimeAt(time.Date(2026, 12, 29, 9, 3, 0, 0, loc), now); got != "09:03" {
		t.Errorf("today's message = %q, want 09:03", got)
	}
	if got := messageTimeAt(time.Date(2026, 12, 28, 22, 59, 0, 0, loc), now); got != "2026-12-28 22:59" {
		t.Errorf("yesterday's message = %q, want 2026-12-28 22:59", got)
	}
}
