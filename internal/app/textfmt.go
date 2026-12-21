// Small text helpers the chat lists and the settings pages share.
package app

import (
	"fmt"
	"time"
)

// when says when a chat began, as a list of chats does.
func when(t time.Time) string {
	d := time.Since(t)
	switch {
	case d < time.Minute:
		return tr("just now", "刚刚")
	case d < time.Hour:
		return plural(int(d.Minutes()), tr("min ago", "分钟前"))
	case d < 24*time.Hour:
		return t.Format("15:04")
	case d < 48*time.Hour:
		return tr("yesterday", "昨天")
	}
	if isChinese() {
		return fmt.Sprintf("%d月%d日", int(t.Month()), t.Day())
	}
	return t.Format("Jan 2")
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
