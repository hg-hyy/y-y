// Hard-fact carry-over for summaries. A summary is regenerated from scratch
// (or merged) on every compaction, and a model may quietly drop a standing
// rule or an identifier it judged stale. finalizeSummary makes one property
// hold in code: a line of the previous summary's Constraints or Hard Facts
// whose verbatim values (code spans, quotes) are no longer anywhere in the
// new summary comes back, unless the new summary has a line with the same
// label in that section (the value was updated). Carried-over lines are
// capped per section so repeated compactions of a long chat stay bounded.
package compact

import (
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/microsoft/agent-framework-go/message"
)

const (
	// maxConstraintsLines and maxConstraintsChars bound what Constraints may
	// carry over into one summary.
	maxConstraintsLines = 25
	maxConstraintsChars = 3000
	// maxHardFactLines and maxHardFactChars bound Hard Facts the same way.
	maxHardFactLines = 30
	maxHardFactChars = 3600
)

// hardTokenRes find the verbatim values of a line: `code spans`, "quotes",
// curly quotes and corner brackets.
var hardTokenRes = []*regexp.Regexp{
	regexp.MustCompile("`([^`\\n]+)`"),
	regexp.MustCompile("\"([^\"\\n]+)\""),
	regexp.MustCompile("“([^”\\n]+)”"),
	regexp.MustCompile("「([^」\\n]+)」"),
}

// previousSummaryText returns the body of the first [Summary] message after
// the prompt, or "" when the history carries none.
func previousSummaryText(msgs []*message.Message) string {
	for i := 1; i < len(msgs); i++ {
		m := msgs[i]
		if m == nil {
			continue
		}
		text := m.String()
		if strings.HasPrefix(text, "[Summary]\n") {
			return strings.TrimPrefix(text, "[Summary]\n")
		}
	}
	return ""
}

// finalizeSummary returns text with the hard facts of prev carried over: a
// line of prev's Constraints or Hard Facts whose verbatim values are gone
// from text is appended to the same section of text, unless text already has
// a line with the same label there. Lines without a verbatim value are left
// alone (nothing to check them by), and the section caps keep repeated
// compactions bounded.
func finalizeSummary(text, prev string) string {
	if strings.TrimSpace(text) == "" || strings.TrimSpace(prev) == "" {
		return text
	}
	prevSecs := sectionRanges(prev)
	newSecs := sectionRanges(text)
	carried := map[string][]string{}
	for _, name := range []string{"Constraints", "Hard Facts"} {
		old, ok := prevSecs[name]
		if !ok {
			continue
		}
		current, ok := newSecs[name]
		if !ok {
			continue
		}
		labels := map[string]bool{}
		for _, l := range sectionBullets(text, current) {
			if lab := lineLabel(l); lab != "" {
				labels[lab] = true
			}
		}
		for _, l := range sectionBullets(prev, old) {
			tokens := hardTokens(l)
			if len(tokens) == 0 {
				continue
			}
			if lab := lineLabel(l); lab != "" && labels[lab] {
				continue
			}
			missing := false
			for _, tok := range tokens {
				if !strings.Contains(text, tok) {
					missing = true
					break
				}
			}
			if missing {
				carried[name] = append(carried[name], l)
			}
		}
	}
	if len(carried) == 0 {
		return text
	}
	return insertCarried(text, newSecs, carried)
}

// insertCarried appends the carried lines to the end of their sections,
// dropping any line that would push the section past its line or character
// cap. Sections are edited bottom-up so earlier line numbers stay valid.
func insertCarried(text string, secs map[string]sectionRange, carried map[string][]string) string {
	lines := strings.Split(text, "\n")
	type edit struct {
		at    int
		lines []string
	}
	var edits []edit
	for name, add := range carried {
		rng, ok := secs[name]
		if !ok || len(add) == 0 {
			continue
		}
		maxLines, maxChars := maxConstraintsLines, maxConstraintsChars
		if name == "Hard Facts" {
			maxLines, maxChars = maxHardFactLines, maxHardFactChars
		}
		body := lines[rng.start+1 : rng.end]
		usedLines, usedChars := 0, 0
		for _, l := range body {
			usedLines++
			usedChars += utf8.RuneCountInString(l) + 1
		}
		var keep []string
		for _, l := range add {
			n := utf8.RuneCountInString(l) + 1
			if usedLines+1 > maxLines || usedChars+n > maxChars {
				break
			}
			keep = append(keep, l)
			usedLines++
			usedChars += n
		}
		if len(keep) > 0 {
			edits = append(edits, edit{at: rng.end, lines: keep})
		}
	}
	if len(edits) == 0 {
		return text
	}
	for i := 0; i < len(edits); i++ {
		for j := i + 1; j < len(edits); j++ {
			if edits[j].at > edits[i].at {
				edits[i], edits[j] = edits[j], edits[i]
			}
		}
	}
	for _, e := range edits {
		if e.at > len(lines) {
			e.at = len(lines)
		}
		next := make([]string, 0, len(lines)+len(e.lines))
		next = append(next, lines[:e.at]...)
		next = append(next, e.lines...)
		next = append(next, lines[e.at:]...)
		lines = next
	}
	return strings.Join(lines, "\n")
}

// sectionRange is a top-level summary section in the lines of a summary:
// start is the heading's line index, end the line index just past it.
type sectionRange struct {
	start, end int
}

// sectionRanges maps each recognised SummarySections heading in text to its
// line range. An unrecognised heading closes the section before it.
func sectionRanges(text string) map[string]sectionRange {
	lines := strings.Split(text, "\n")
	out := map[string]sectionRange{}
	cur, start := "", 0
	for i, line := range lines {
		if title, ok := headingTitle(line); ok {
			if cur != "" {
				out[cur] = sectionRange{start, i}
			}
			cur, start = title, i
			continue
		}
		if cur != "" && isTopHeading(line) {
			out[cur] = sectionRange{start, i}
			cur = ""
		}
	}
	if cur != "" {
		out[cur] = sectionRange{start, len(lines)}
	}
	return out
}

// headingTitle returns the SummarySections entry line names as a heading, if
// any: heading level, a leading list number ("## 1. Goal") and a trailing
// colon are accepted, and case is ignored.
func headingTitle(line string) (string, bool) {
	t := strings.TrimSpace(line)
	if !strings.HasPrefix(t, "#") {
		return "", false
	}
	t = strings.TrimSpace(strings.TrimLeft(t, "#"))
	t = strings.TrimRight(t, ":：")
	t = strings.TrimSpace(t)
	for i := 0; i < len(t) && t[i] >= '0' && t[i] <= '9'; i++ {
		if i+1 < len(t) && (t[i+1] == '.' || t[i+1] == ')') {
			t = strings.TrimSpace(t[i+2:])
			break
		}
	}
	for _, sec := range SummarySections {
		if strings.EqualFold(t, sec) {
			return sec, true
		}
	}
	return "", false
}

// isTopHeading reports whether line is a Markdown heading of any level.
func isTopHeading(line string) bool {
	return strings.HasPrefix(strings.TrimSpace(line), "#")
}

// sectionBullets returns the list lines ("- ", "* ", "1. ") of a section.
func sectionBullets(text string, rng sectionRange) []string {
	lines := strings.Split(text, "\n")
	if rng.start+1 >= len(lines) {
		return nil
	}
	end := rng.end
	if end > len(lines) {
		end = len(lines)
	}
	var out []string
	for _, l := range lines[rng.start+1 : end] {
		t := strings.TrimSpace(l)
		if isBullet(t) {
			out = append(out, t)
		}
	}
	return out
}

// isBullet reports whether a trimmed line starts with a list marker.
func isBullet(t string) bool {
	if strings.HasPrefix(t, "- ") || strings.HasPrefix(t, "* ") {
		return true
	}
	for i := 0; i < len(t) && t[i] >= '0' && t[i] <= '9'; i++ {
		if i+1 < len(t) && (t[i+1] == '.' || t[i+1] == ')') && i+2 < len(t) && t[i+2] == ' ' {
			return true
		}
	}
	return false
}

// hardTokens returns the verbatim values of a line: its code spans and
// quoted text, each at least two runes long.
func hardTokens(line string) []string {
	var out []string
	for _, re := range hardTokenRes {
		for _, m := range re.FindAllStringSubmatch(line, -1) {
			if t := strings.TrimSpace(m[1]); utf8.RuneCountInString(t) >= 2 {
				out = append(out, t)
			}
		}
	}
	return out
}

// lineLabel is the label a bullet line carries: its text before the first
// colon, with the bullet, bold markers and surrounding space stripped, in
// lower case. "- **iOS build:** `x`" and "- iOS build: `y`" share a label.
func lineLabel(line string) string {
	t := strings.TrimSpace(line)
	if isBullet(t) {
		t = strings.TrimSpace(t[2:])
	}
	t = strings.ReplaceAll(t, "**", "")
	for i, r := range t {
		if r == ':' || r == '：' {
			t = t[:i]
			break
		}
	}
	return strings.ToLower(strings.TrimSpace(t))
}
