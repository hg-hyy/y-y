// Long tool output in the chat: the head and the tail lines are kept, the
// middle is counted, and the terminal colors active where the cut falls
// are restored for the tail so colored output stays readable and resets
// cleanly at the end.
package app

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

const (
	// outputHeadLines is how many lines from the start a long output keeps.
	outputHeadLines = 60
	// outputTailLines is how many lines from the end it keeps: more than the
	// head, because errors and summaries sit at the end of a tool's output.
	outputTailLines = 140
	// outputHeadRunes and outputTailRunes cap the kept text of each part
	// when the lines are very long.
	outputHeadRunes = 2000
	outputTailRunes = 4000
)

// clipOutput cuts a tool's output for the chat: the first outputHeadLines
// lines and the last outputTailLines lines, with a marker naming how many
// lines were left out; shorter output is only cut to detailMaxRunes. CRLF
// is folded to LF. SGR (terminal color) state left open before the cut is
// closed at the head and restored at the tail, and the tail ends reset.
func clipOutput(text string) string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	lines := strings.Split(text, "\n")
	if len(lines) <= outputHeadLines+outputTailLines {
		return clipDetail(text, detailMaxRunes)
	}
	cutFrom := outputHeadLines
	cutTo := len(lines) - outputTailLines
	headLines, midLines, tailLines := lines[:cutFrom], lines[cutFrom:cutTo], lines[cutTo:]
	head := clipHeadRunes(strings.Join(headLines, "\n"), outputHeadRunes)
	tail := clipTailRunes(strings.Join(tailLines, "\n"), outputTailRunes)
	omitted := cutTo - cutFrom
	var b strings.Builder
	b.WriteString(head)
	if sgrState(headLines) != "" {
		b.WriteString("\x1b[0m")
	}
	b.WriteString(fmt.Sprintf(tr("\n… (%d lines omitted) …\n", "\n…（省略 %d 行）…\n"), omitted))
	// The state active where the tail starts is what the head and the
	// omitted lines leave open, not the omitted lines alone: a color
	// opened before the cut goes on into the tail.
	mid := sgrState(append(append([]string(nil), headLines...), midLines...))
	if mid != "" {
		b.WriteString(mid)
	}
	b.WriteString(tail)
	if sgrState(tailLines) != "" || mid != "" {
		b.WriteString("\x1b[0m")
	}
	return b.String()
}

// clipHeadRunes keeps the first max runes of text and says how many more
// there were, on the same line.
func clipHeadRunes(text string, max int) string {
	if utf8.RuneCountInString(text) <= max {
		return text
	}
	r := []rune(text)
	return string(r[:max]) + fmt.Sprintf(tr(" … (%d more characters)", " …（还有 %d 个字符）"), len(r)-max)
}

// clipTailRunes keeps the last max runes of text and says how many earlier
// ones were left out, on the same line.
func clipTailRunes(text string, max int) string {
	if utf8.RuneCountInString(text) <= max {
		return text
	}
	r := []rune(text)
	return fmt.Sprintf(tr("(%d earlier characters) … ", "（前面还有 %d 个字符）… "), len(r)-max) + string(r[len(r)-max:])
}

// sgrState is the SGR (escape sequences ending in m) state that lines leave
// active: the sequences since the last reset, empty when none is open. A
// reset (ESC[m, or a sequence with a 0 parameter) clears it; other
// sequences are remembered in order so later settings win.
func sgrState(lines []string) string {
	var active []string
	for _, line := range lines {
		active = sgrScan(line, active)
	}
	return strings.Join(active, "")
}

// sgrScan folds the SGR sequences of one line into the active state.
func sgrScan(line string, active []string) []string {
	for i := 0; i < len(line); {
		if line[i] != 0x1b || i+1 >= len(line) || line[i+1] != '[' {
			i++
			continue
		}
		j := i + 2
		for j < len(line) && (line[j] >= '0' && line[j] <= '9' || line[j] == ';' || line[j] == ':') {
			j++
		}
		if j >= len(line) {
			break
		}
		if line[j] != 'm' {
			i = j + 1
			continue
		}
		params := line[i+2 : j]
		seq := line[i : j+1]
		// A sequence's parameters run in order: the last reset and the last
		// setting decide whether the state ends empty, replaced by this
		// sequence, or added to.
		lastReset, lastSet := -1, -1
		if params == "" {
			lastReset = 0
		} else {
			for k, p := range strings.Split(params, ";") {
				if p == "0" || p == "" {
					lastReset = k
				} else {
					lastSet = k
				}
			}
		}
		switch {
		case lastReset < 0:
			active = append(active, seq)
		case lastSet < 0 || lastReset > lastSet:
			active = active[:0]
		default:
			active = active[:0]
			active = append(active, seq)
		}
		i = j + 1
	}
	return active
}
