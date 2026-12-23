// Search query matching: terms (words AND, quoted phrases), per-text
// snippets with highlight spans, turn numbering and hit lines.
package app

import (
	"fmt"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/microsoft/agent-framework-go/message"
)

// How much of a match a snippet shows before and after the words, how many
// snippets one text may contribute and how many hits a search keeps.
const (
	searchSnippetBefore = 30
	searchSnippetAfter  = 60
	searchMaxPerText    = 3
	searchMaxHits       = 200
)

// textSpan is a rune range in a snippet to highlight.
type textSpan struct{ start, end int }

// snippetHit is one snippet of a text with the term occurrences to
// highlight, in rune offsets of the snippet.
type snippetHit struct {
	text  string
	spans []textSpan
}

// searchTerms splits a query into its terms: unquoted words and quoted
// phrases (straight or curly double quotes), lowercased. Every term must
// appear in the text (AND); a phrase must appear as written.
func searchTerms(query string) []string {
	var terms []string
	var cur strings.Builder
	inQuote := false
	flush := func() {
		if t := strings.ToLower(strings.TrimSpace(cur.String())); t != "" {
			terms = append(terms, t)
		}
		cur.Reset()
	}
	for _, r := range query {
		switch {
		case r == '"' || r == '“' || r == '”':
			flush()
			inQuote = !inQuote
		case !inQuote && (r == ' ' || r == '\t' || r == '\n' || r == '\r'):
			flush()
		default:
			cur.WriteRune(r)
		}
	}
	flush()
	return terms
}

// termPositions lists every byte offset of term in text, ignoring case.
func termPositions(text, term string) []int {
	if term == "" || text == "" {
		return nil
	}
	low := strings.ToLower(text)
	var out []int
	for from := 0; from <= len(low)-len(term); {
		i := strings.Index(low[from:], term)
		if i < 0 {
			break
		}
		p := from + i
		out = append(out, p)
		from = p + len(term)
	}
	return out
}

// textMatches reports whether every term appears in text and how many
// occurrences the text holds in total.
func textMatches(text string, terms []string) (int, bool) {
	total := 0
	for _, term := range terms {
		n := len(termPositions(text, term))
		if n == 0 {
			return 0, false
		}
		total += n
	}
	return total, true
}

// allTermSpans finds every term occurrence in s and returns merged rune
// spans to highlight, sorted by start.
func allTermSpans(s string, terms []string) []textSpan {
	var raw []textSpan
	for _, term := range terms {
		for _, p := range termPositions(s, term) {
			start := utf8.RuneCountInString(s[:p])
			end := start + utf8.RuneCountInString(term)
			if end > utf8.RuneCountInString(s) {
				end = utf8.RuneCountInString(s)
			}
			if end > start {
				raw = append(raw, textSpan{start: start, end: end})
			}
		}
	}
	sort.Slice(raw, func(i, j int) bool { return raw[i].start < raw[j].start })
	var out []textSpan
	for _, sp := range raw {
		if n := len(out); n > 0 && sp.start <= out[n-1].end {
			if sp.end > out[n-1].end {
				out[n-1].end = sp.end
			}
			continue
		}
		out = append(out, sp)
	}
	return out
}

// searchTextHits returns up to searchMaxPerText snippets of text, one per
// occurrence of the query's first term (every term must appear in the text),
// and the total number of matches in text (0 when a term is missing). Every
// term occurrence inside a snippet is highlighted.
func searchTextHits(text string, terms []string) ([]snippetHit, int) {
	if len(terms) == 0 {
		return nil, 0
	}
	for _, term := range terms {
		if len(termPositions(text, term)) == 0 {
			return nil, 0
		}
	}
	occs := termPositions(text, terms[0])
	if len(occs) == 0 {
		return nil, 0
	}
	r := []rune(text)
	var out []snippetHit
	for _, pos := range occs {
		if len(out) >= searchMaxPerText {
			break
		}
		start := utf8.RuneCountInString(text[:pos])
		if start > len(r) {
			start = len(r)
		}
		end := start + utf8.RuneCountInString(terms[0])
		if end > len(r) {
			end = len(r)
		}
		lo := start - searchSnippetBefore
		if lo < 0 {
			lo = 0
		}
		hi := end + searchSnippetAfter
		if hi > len(r) {
			hi = len(r)
		}
		snip := strings.Join(strings.Fields(string(r[lo:hi])), " ")
		if lo > 0 {
			snip = "…" + snip
		}
		if hi < len(r) {
			snip += "…"
		}
		out = append(out, snippetHit{text: snip, spans: allTermSpans(snip, terms)})
	}
	return out, len(occs)
}

// searchSnippet is the text around the first match of low in text, with
// whitespace squeezed to single spaces and ellipses where it was cut. ok is
// false when text does not hold the query.
func searchSnippet(text, low string) (string, bool) {
	terms := searchTerms(low)
	if len(terms) == 0 || text == "" {
		return "", false
	}
	hits, _ := searchTextHits(text, terms)
	if len(hits) == 0 {
		return "", false
	}
	return hits[0].text, true
}

// turnNumbers numbers every message of items as the window numbers turns: a
// shown user prompt opens a turn, counting back from the store's last turn
// when compaction trimmed older ones. A message before the first prompt
// gets turn 1.
func turnNumbers(items []*message.Message, metaTurn int) []int {
	shown := 0
	for _, m := range items {
		if m != nil && m.Role == message.RoleUser && shownPrompt(m) != "" {
			shown++
		}
	}
	next := metaTurn - shown
	if next < 0 {
		next = 0
	}
	cur := 0
	out := make([]int, len(items))
	for i, m := range items {
		if m != nil && m.Role == message.RoleUser && shownPrompt(m) != "" {
			next++
			cur = next
		}
		if cur < 1 {
			out[i] = 1
		} else {
			out[i] = cur
		}
	}
	return out
}

// searchHitLine is how one match reads in the panel: the chat's title, the
// turn (or title/output kind) it is in and the text around the words.
func searchHitLine(h searchHit) string {
	head := h.title
	switch {
	case h.titleHit:
		head += " · " + tr("title", "标题")
	case h.output:
		head += " · " + tr("saved output", "保存的输出")
	default:
		head += " · " + fmt.Sprintf(tr("turn %d", "第 %d 轮"), h.turn)
		if h.archived {
			head += " · " + tr("archived", "已压缩")
		}
	}
	return head + " · " + h.snippet
}
