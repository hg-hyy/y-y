// Search mark helpers: the inline code span rewriting that lets a match
// inside `code` be marked, and the anchor that scrolls a long reply to the
// block holding the matched words.
package app

import (
	"sort"
	"strings"
	"time"
	"unicode"

	"github.com/egoist/mygo/ui/markdown/parser"
)

// byteEdit replaces the bytes [start, end) of a line with text.
type byteEdit struct {
	start, end int
	text       string
}

// codeSpan is one inline code span of a line: the bytes from its opening
// backticks through its closing run, and the content between them.
type codeSpan struct{ start, end, innerStart, innerEnd int }

// inlineCodeSpans lists the inline code spans of one line, as CommonMark
// reads them: a closing run of backticks as long as the opening one. An
// unclosed run is text.
func inlineCodeSpans(line string) []codeSpan {
	var out []codeSpan
	for i := 0; i < len(line); {
		if line[i] != '`' {
			i++
			continue
		}
		j := i
		for j < len(line) && line[j] == '`' {
			j++
		}
		width := j - i
		closed := false
		for k := j; k < len(line); {
			if line[k] != '`' {
				k++
				continue
			}
			e := k
			for e < len(line) && line[e] == '`' {
				e++
			}
			if e-k == width {
				out = append(out, codeSpan{start: i, end: e, innerStart: j, innerEnd: k})
				i = e
				closed = true
				break
			}
			k = e
		}
		if !closed {
			i = j
		}
	}
	return out
}

// codeMarkSafe reports whether a code span's text can sit between <code>
// tags as inline HTML without being read as Markdown or HTML: letters,
// digits, spaces and path punctuation only. Anything else (emphasis,
// brackets, HTML characters, backticks) stays in backticks, unmarked.
func codeMarkSafe(s string) bool {
	if strings.TrimSpace(s) == "" {
		return false
	}
	for _, r := range s {
		switch {
		case unicode.IsLetter(r), unicode.IsDigit(r):
		case strings.ContainsRune(" ./-:@,()", r):
		default:
			return false
		}
	}
	return true
}

// markPlainTerms wraps every occurrence of terms in text with <mark> and
// reports whether there was one.
func markPlainTerms(text string, terms []string) (string, bool) {
	var spans []byteSpan
	for _, term := range terms {
		for _, pos := range termPositions(text, term) {
			spans = append(spans, byteSpan{pos, pos + len(term)})
		}
	}
	if len(spans) == 0 {
		return "", false
	}
	var b strings.Builder
	at := 0
	for _, m := range mergeByteSpans(spans) {
		b.WriteString(text[at:m.start])
		b.WriteString("<mark>")
		b.WriteString(text[m.start:m.end])
		b.WriteString("</mark>")
		at = m.end
	}
	b.WriteString(text[at:])
	return b.String(), true
}

// mergeByteSpans sorts spans by start and merges the overlapping ones.
func mergeByteSpans(spans []byteSpan) []byteSpan {
	if len(spans) == 0 {
		return nil
	}
	sort.Slice(spans, func(i, j int) bool {
		if spans[i].start == spans[j].start {
			return spans[i].end < spans[j].end
		}
		return spans[i].start < spans[j].start
	})
	out := spans[:1]
	for _, m := range spans[1:] {
		if last := &out[len(out)-1]; m.start <= last.end {
			if m.end > last.end {
				last.end = m.end
			}
			continue
		}
		out = append(out, m)
	}
	return out
}

// searchHitAnchor is the anchor name an opened search result scrolls a long
// reply to: the first block holding the matched words. The thread can only
// scroll to the top of a reply's row; a match deep in the reply would sit
// below the fold without this.
const searchHitAnchor = "yy-search-hit"

// searchHitAnchorBlock is the markdown Options.AnchorBlock of chat replies:
// it finds the first top-level block of d whose source holds one of the
// terms the opened search result marks, or -1 for any other anchor.
func (a *app) searchHitAnchorBlock(d *parser.Document, name string) int {
	if name != searchHitAnchor {
		return -1
	}
	terms := a.searchMarkUI().terms.Peek()
	if len(terms) == 0 {
		return -1
	}
	src := d.Source()
	for i := 1; i < d.Len(); i++ {
		b := d.Block(i)
		if b.Parent != 0 || b.Start < 0 || b.End > len(src) || b.End <= b.Start {
			continue
		}
		low := strings.ToLower(src[b.Start:b.End])
		for _, term := range terms {
			if term != "" && strings.Contains(low, term) {
				return i
			}
		}
	}
	return -1
}

// scrollReplyToHit scrolls the reply view of t to the block holding the
// matched words. The view may be built on a later frame after a chat switch,
// so it is tried again once the frame has laid the chat out.
func (a *app) scrollReplyToHit(t *turn) {
	try := func() {
		if t.mdView != nil {
			t.mdView.ScrollToAnchor(searchHitAnchor)
		}
	}
	try()
	if a.c != nil {
		a.c.After(100*time.Millisecond, try)
	}
}
