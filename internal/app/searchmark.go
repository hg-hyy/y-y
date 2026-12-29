// Search result marking: the words a search result matched are marked in the
// text of its turn, and the chat list shows the chat it belongs to while the
// search box still filters titles on the query.
package app

import (
	"regexp"
	"sort"
	"strings"
	"sync"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"yy/internal/audit"
)

// searchMarkBg is the background of a matched word in a message: the same
// mark Markdown draws for <mark>, so a prompt and a reply look alike.
var searchMarkBg = s.RGBA(250, 204, 21, 0.35)

// searchMarkState is the turn and words the last opened search result
// highlights in the thread. Its zero value is safe; the signals are made on
// first use.
type searchMarkState struct {
	once  sync.Once
	conv  *ui.Signal[int]
	user  *ui.Signal[int]
	reply *ui.Signal[int]
	terms *ui.Signal[[]string]
}

// searchMarkUI returns the state's signals, making them on first use.
func (a *app) searchMarkUI() *searchMarkState {
	st := &a.searchMark
	st.once.Do(func() {
		st.conv = ui.NewSignal(0)
		st.user = ui.NewSignal(0)
		st.reply = ui.NewSignal(0)
		st.terms = ui.NewSignalFunc[[]string](nil, nil)
	})
	return st
}

// clearSearchMark drops the highlight left by an opened search result.
func (a *app) clearSearchMark() {
	st := a.searchMarkUI()
	if st.conv.Peek() == 0 && st.user.Peek() == 0 && st.reply.Peek() == 0 && len(st.terms.Peek()) == 0 {
		return
	}
	st.conv.Set(0)
	st.user.Set(0)
	st.reply.Set(0)
	st.terms.Set(nil)
}

// markSearchHit marks the words the hit matched in the turn of h in the chat
// on show. An archived hit or one whose turn is no longer in the window
// leaves no highlight.
func (a *app) markSearchHit(c *conversation, h searchHit) {
	if c == nil || a.cur != c || h.titleHit || h.turn <= 0 || len(h.terms) == 0 {
		a.clearSearchMark()
		return
	}
	user, reply := searchTurnsForHit(a.turns.Peek(), h)
	if user == nil {
		a.clearSearchMark()
		return
	}
	st := a.searchMarkUI()
	st.user.Set(user.id)
	if reply != nil {
		st.reply.Set(reply.id)
	} else {
		st.reply.Set(0)
	}
	st.terms.Set(h.terms)
	st.conv.Set(c.id)
}

// searchTurnsForHit finds the question and the reply of h's turn in a
// chat's turns. A question with no reply in the window comes back with a
// nil reply.
func searchTurnsForHit(turns []*turn, h searchHit) (user, reply *turn) {
	user = turnByNumber(turns, h.turn)
	if user == nil {
		return nil, nil
	}
	after := false
	for _, t := range turns {
		if t == user {
			after = true
			continue
		}
		if !after {
			continue
		}
		if t.mine {
			break
		}
		if t.num == h.turn {
			reply = t
			break
		}
	}
	return user, reply
}

// searchTermsFor returns the terms a search result highlights in turn t,
// reading the signals so the view follows the highlight changing.
func (a *app) searchTermsFor(t *turn) []string {
	st := a.searchMarkUI()
	conv := st.conv.Get()
	if t == nil || conv == 0 || conv != t.conv {
		return nil
	}
	terms := st.terms.Get()
	if t.id != st.user.Get() && t.id != st.reply.Get() {
		return nil
	}
	return terms
}

// replyDisplay is the Markdown of a reply as the thread shows it: credentials
// masked, and the terms of an opened search result marked when this reply is
// the one the result highlighted.
func (a *app) replyDisplay(t *turn) string {
	if t == nil {
		return audit.MaskSecrets(a.replyMarkdown(t), false)
	}
	// Read every input first, so the view keeps following each of them,
	// then reuse the text made from the same inputs: masking and linkifying
	// a long reply is not work to redo every time its row mounts.
	key := replyDisplayKey{}
	if t.text != nil {
		key.text = t.text.Get()
	}
	if t.done != nil {
		key.done = t.done.Get()
	}
	key.follow = a.followUpsOn()
	if t.artifacts != nil {
		arts := t.artifacts.Get()
		if len(arts) > 0 {
			var b strings.Builder
			for _, art := range arts {
				if art != nil {
					b.WriteString(art.path)
					b.WriteByte('\n')
				}
			}
			key.arts = b.String()
			key.root = a.stepRoot(t)
		}
	}
	terms := a.searchTermsFor(t)
	key.terms = strings.Join(terms, "\x00")
	if t.disp.ok && t.disp.key == key {
		return t.disp.out
	}
	text := audit.MaskSecrets(a.replyMarkdown(t), false)
	if len(terms) > 0 {
		text = highlightMarkdownTerms(text, terms)
	}
	t.disp = replyDisplayCache{key: key, out: text, ok: true}
	return text
}

// replyDisplayKey is what replyDisplay's text was made from: the reply's
// text, whether it is finished, the follow-up switch, the files it names
// with their root, and the terms of an opened search result.
type replyDisplayKey struct {
	text, root, arts, terms string
	done, follow            bool
}

// replyDisplayCache is the last replyDisplay result and its inputs.
type replyDisplayCache struct {
	key replyDisplayKey
	out string
	ok  bool
}

// highlightedTextParts splits plain text into parts with every occurrence
// of terms carrying the search mark, so a prompt shows its match as a reply
// does.
func highlightedTextParts(text string, terms []string, base s.Attr) []textPart {
	spans := allTermSpans(text, terms)
	if len(spans) == 0 {
		return []textPart{{text: text, attr: base}}
	}
	marked := s.Of(base, s.Background(searchMarkBg))
	runes := []rune(text)
	out := make([]textPart, 0, len(spans)*2+1)
	at := 0
	for _, sp := range spans {
		start, end := sp.start, sp.end
		if start < at || start >= len(runes) {
			continue
		}
		if end > len(runes) {
			end = len(runes)
		}
		if start > at {
			out = append(out, textPart{text: string(runes[at:start]), attr: base})
		}
		if end > start {
			out = append(out, textPart{text: string(runes[start:end]), attr: marked})
		}
		at = end
	}
	if at < len(runes) {
		out = append(out, textPart{text: string(runes[at:]), attr: base})
	}
	return out
}

// searchMarkUnsafe are the characters whose match in Markdown could change
// the markup rather than the text, so a term carrying one is left unmarked.
const searchMarkUnsafe = "`*_~[]<>\\|"

// markableTerms drops empty terms and those carrying Markdown syntax.
func markableTerms(terms []string) []string {
	out := make([]string, 0, len(terms))
	for _, term := range terms {
		if term == "" || strings.ContainsAny(term, searchMarkUnsafe) {
			continue
		}
		out = append(out, term)
	}
	return out
}

// byteSpan is a byte range in one line of Markdown.
type byteSpan struct{ start, end int }

var searchURLPattern = regexp.MustCompile(`https?://[^\s<>()]+`)

// highlightMarkdownTerms marks every occurrence of terms in Markdown text
// with <mark>...</mark>, skipping code fences, indented code, inline code,
// link markup, inline HTML tags and URLs, so marking never changes what a
// line means.
func highlightMarkdownTerms(text string, terms []string) string {
	terms = markableTerms(terms)
	if text == "" || len(terms) == 0 {
		return text
	}
	lines := strings.Split(text, "\n")
	inFence := false
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			inFence = !inFence
			continue
		}
		if inFence || strings.HasPrefix(line, "    ") || strings.HasPrefix(line, "\t") {
			continue
		}
		lines[i] = highlightMarkdownLine(line, terms)
	}
	return strings.Join(lines, "\n")
}

// highlightMarkdownLine marks terms outside the protected spans of one line.
// A term inside an inline code span is marked by rewriting that span as
// <code> inline HTML with <mark> around the term: a <mark> between backticks
// would show as literal text. Code whose text could be read as Markdown or
// HTML stays in backticks, unmarked.
func highlightMarkdownLine(line string, terms []string) string {
	if line == "" {
		return line
	}
	protected := markdownProtectedSpans(line)
	var edits []byteEdit
	for _, cs := range inlineCodeSpans(line) {
		if spanOverlapsAny(cs.start, cs.end, linkOrURLSpans(line)) {
			continue
		}
		inner := line[cs.innerStart:cs.innerEnd]
		if !codeMarkSafe(inner) {
			continue
		}
		marked, ok := markPlainTerms(inner, terms)
		if !ok {
			continue
		}
		edits = append(edits, byteEdit{start: cs.start, end: cs.end, text: "<code>" + marked + "</code>"})
	}
	var marks []byteSpan
	for _, term := range terms {
		for _, pos := range termPositions(line, term) {
			end := pos + len(term)
			if spanOverlapsAny(pos, end, protected) {
				continue
			}
			marks = append(marks, byteSpan{pos, end})
		}
	}
	for _, m := range mergeByteSpans(marks) {
		edits = append(edits, byteEdit{start: m.start, end: m.end, text: "<mark>" + line[m.start:m.end] + "</mark>"})
	}
	if len(edits) == 0 {
		return line
	}
	sort.Slice(edits, func(i, j int) bool { return edits[i].start < edits[j].start })
	var b strings.Builder
	at := 0
	for _, e := range edits {
		if e.start < at {
			continue
		}
		b.WriteString(line[at:e.start])
		b.WriteString(e.text)
		at = e.end
	}
	b.WriteString(line[at:])
	return b.String()
}

// linkOrURLSpans lists the Markdown links and images and bare URLs of one
// line. A code span inside a link's text or a URL stays backticks, since
// rewriting it would break the link.
func linkOrURLSpans(line string) []byteSpan {
	var out []byteSpan
	for _, loc := range mdLinkPattern.FindAllStringIndex(line, -1) {
		out = append(out, byteSpan{loc[0], loc[1]})
	}
	for _, loc := range searchURLPattern.FindAllStringIndex(line, -1) {
		out = append(out, byteSpan{loc[0], loc[1]})
	}
	return out
}

// markdownProtectedSpans lists the byte ranges of one line that must not be
// wrapped in <mark> directly: links and images, bare URLs, inline code and
// inline HTML tags.
func markdownProtectedSpans(line string) []byteSpan {
	out := linkOrURLSpans(line)
	for _, cs := range inlineCodeSpans(line) {
		out = append(out, byteSpan{cs.start, cs.end})
	}
	for i := 0; i < len(line); {
		if line[i] != '<' {
			i++
			continue
		}
		if i+1 < len(line) {
			c := line[i+1]
			if c == '/' || c == '!' || c == '?' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') {
				if k := strings.IndexByte(line[i:], '>'); k >= 0 {
					out = append(out, byteSpan{i, i + k + 1})
					i += k + 1
					continue
				}
			}
		}
		i++
	}
	return out
}

// spanOverlapsAny reports whether [start, end) crosses any span.
func spanOverlapsAny(start, end int, spans []byteSpan) bool {
	for _, sp := range spans {
		if start < sp.end && end > sp.start {
			return true
		}
	}
	return false
}
