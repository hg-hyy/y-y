// Small text helpers the chat lists and the settings pages share.
package app

import (
	"fmt"
	"time"
)

// when says when a chat began, as a list of chats does: a chat from today
// shows the time it began, and anything older shows the day. The day is the
// calendar day, not the last 24 hours: a chat from yesterday afternoon read
// this morning is yesterday's, not "13:27" as if it were today.
func when(t time.Time) string {
	return whenAt(t, time.Now())
}

// whenAt is when with now as the reference time, so a test can pin it.
func whenAt(t, now time.Time) string {
	d := now.Sub(t)
	if sameDay(now, t) {
		switch {
		case d < time.Minute:
			return tr("just now", "刚刚")
		case d < time.Hour:
			return plural(int(d.Minutes()), tr("min ago", "分钟前"))
		}
		return t.Format("15:04")
	}
	if sameDay(now.AddDate(0, 0, -1), t) {
		return tr("yesterday", "昨天")
	}
	if isChinese() {
		if t.Year() != now.Year() {
			return fmt.Sprintf("%d年%d月%d日", t.Year(), int(t.Month()), t.Day())
		}
		return fmt.Sprintf("%d月%d日", int(t.Month()), t.Day())
	}
	if t.Year() != now.Year() {
		return t.Format("Jan 2, 2006")
	}
	return t.Format("Jan 2")
}

// messageTime says when a message was sent, beside the reader's own
// messages: the time for today, and the day with it for anything older, so
// a chat read later still says when the message happened.
func messageTime(t time.Time) string {
	return messageTimeAt(t, time.Now())
}

// messageTimeAt is messageTime with now as the reference day.
func messageTimeAt(t, now time.Time) string {
	if sameDay(now, t) {
		return t.Format("15:04")
	}
	return t.Format("2006-01-02 15:04")
}

// sameDay reports whether a and b fall on the same calendar day in local time.
func sameDay(a, b time.Time) bool {
	a, b = a.Local(), b.Local()
	return a.Year() == b.Year() && a.Month() == b.Month() && a.Day() == b.Day()
}

func plural(n int, unit string) string {
	if n == 1 {
		return "1 " + unit
	}
	return itoa(n) + " " + unit
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	return string(b)
}
