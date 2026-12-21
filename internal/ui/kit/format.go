package kit

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// FormatTokens formats a token count the way the UI shows it everywhere:
// 999, 1,234, 8.4K, 43K, 500K, 1.05M, 100M. K and M are used in every
// interface language (never 万 or 亿), so a number reads the same in all
// of them.
func FormatTokens(n int64) string {
	sign := ""
	if n < 0 {
		sign = "-"
		n = -n
	}
	if n < 1000 {
		return sign + groupDigits(n)
	}
	if n < 1_000_000 {
		k := float64(n) / 1000
		// 43K and 500K stay whole; below 100 one decimal reads better (8.4K).
		var text string
		if k >= 100 {
			text = strconv.FormatFloat(k, 'f', 0, 64)
		} else {
			text = trimZeros(strconv.FormatFloat(k, 'f', 1, 64))
		}
		// 999,900…999,999 would round up to 1000K: show the carry as M instead.
		if text != "1000" {
			return sign + text + "K"
		}
	}
	return sign + trimZeros(strconv.FormatFloat(float64(n)/1e6, 'f', 2, 64)) + "M"
}

// FormatSpan formats a duration the way the run status shows it: under a
// minute in seconds with at most one decimal, under an hour in minutes
// and whole seconds, and beyond that in hours and minutes.
func FormatSpan(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	switch {
	case d < time.Minute:
		return trimZeros(strconv.FormatFloat(d.Seconds(), 'f', 1, 64)) + "s"
	case d < time.Hour:
		return fmt.Sprintf("%dm %ds", int(d/time.Minute), int((d%time.Minute)/time.Second))
	default:
		return fmt.Sprintf("%dh %dm", int(d/time.Hour), int((d%time.Hour)/time.Minute))
	}
}

// FormatClock formats a time of day on a 24-hour clock: 09:05.
func FormatClock(t time.Time) string { return t.Format("15:04") }

// ContextLevel is how full the context window is, in the three bands the
// meter colors by.
type ContextLevel int

const (
	// ContextNormal is under 60%: the accent color.
	ContextNormal ContextLevel = iota
	// ContextWarn is 60% to 85%: the warning color.
	ContextWarn
	// ContextDanger is above 85%: the danger color.
	ContextDanger
)

// ContextTone classifies a share of the context window: under 60% is
// normal, 60% to 85% warns, and above 85% is danger. The boundaries match
// dsh-Go's contextTone (over 85% danger, 60% and up warning, else primary).
func ContextTone(percent float64) ContextLevel {
	switch {
	case percent > 85:
		return ContextDanger
	case percent >= 60:
		return ContextWarn
	default:
		return ContextNormal
	}
}

// trimZeros drops a trailing ".0", ".50" or "." from a decimal string.
func trimZeros(text string) string {
	if !strings.Contains(text, ".") {
		return text
	}
	end := len(text)
	for end > 0 && text[end-1] == '0' {
		end--
	}
	if end > 0 && text[end-1] == '.' {
		end--
	}
	return text[:end]
}

// groupDigits writes an integer with a comma every three digits: 1,234.
func groupDigits(n int64) string {
	digits := strconv.FormatInt(n, 10)
	if len(digits) <= 3 {
		return digits
	}
	var b strings.Builder
	first := len(digits) % 3
	if first == 0 {
		first = 3
	}
	b.WriteString(digits[:first])
	for i := first; i < len(digits); i += 3 {
		b.WriteByte(',')
		b.WriteString(digits[i : i+3])
	}
	return b.String()
}
