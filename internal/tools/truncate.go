// Output caps for shell and command results: TruncateTail keeps the end for
// shell text (test summaries and errors live there), TruncateMiddle keeps
// both ends for the other capped results.
package tools

import (
	"fmt"
	"unicode/utf8"
)

// TruncateTail caps text at max runes by keeping a short head (the status
// line and first lines) and the end of the text, where test summaries and
// errors are, and dropping the middle with a marker. The head is at most
// max/6 runes and never more than 400, so the tail always gets the larger
// share of the budget.
func TruncateTail(text string, max int) string {
	r := []rune(text)
	if max <= 0 || len(r) <= max {
		return text
	}
	marker := func(omitted int) string {
		return fmt.Sprintf("\n…[%d characters omitted]…\n", omitted)
	}
	if utf8.RuneCountInString(marker(len(r))) >= max {
		// Too small for a marker: keep the last max runes, hard cut.
		return string(r[len(r)-max:])
	}
	head := max / 6
	if head > 400 {
		head = 400
	}
	tail := max - head - utf8.RuneCountInString(marker(len(r)-head))
	for tail < 0 && head > 0 {
		head /= 2
		tail = max - head - utf8.RuneCountInString(marker(len(r)-head))
	}
	if tail < 0 {
		tail = 0
	}
	omitted := len(r) - head - tail
	if omitted <= 0 {
		return string(r[:max])
	}
	cut := ""
	if tail > 0 {
		cut = string(r[len(r)-tail:])
	}
	return string(r[:head]) + marker(omitted) + cut
}

// TruncateMiddle caps text at max runes by dropping the middle and marking
// how much was left out, so the start and the end (where errors are) stay.
func TruncateMiddle(text string, max int) string {
	r := []rune(text)
	if max <= 0 || len(r) <= max {
		return text
	}
	head := max * 3 / 5
	tail := max * 2 / 5
	marker := func(omitted int) string {
		return fmt.Sprintf("\n…[%d characters omitted]…\n", omitted)
	}
	if utf8.RuneCountInString(marker(len(r))) >= max {
		// Too small for a marker: keep the last max runes, hard cut. Without
		// this, a max below the marker length would return more than max.
		return string(r[len(r)-max:])
	}
	if over := head + tail + utf8.RuneCountInString(marker(len(r)-head-tail)) - max; over > 0 {
		if tail >= over {
			tail -= over
		} else {
			head -= over - tail
			tail = 0
			if head < 0 {
				head = 0
			}
		}
	}
	omitted := len(r) - head - tail
	if omitted <= 0 {
		return string(r[:max])
	}
	cut := string(r[len(r)-tail:])
	if tail == 0 {
		cut = ""
	}
	return string(r[:head]) + marker(omitted) + cut
}
