package library

import (
	"html"
	"regexp"
	"strings"
)

var (
	htmlTitleRe     = regexp.MustCompile(`(?is)<title\b[^>]*>(.*?)</title>`)
	htmlH1Re        = regexp.MustCompile(`(?is)<h1\b[^>]*>(.*?)</h1>`)
	htmlAnchorRe    = regexp.MustCompile(`(?is)<a\b([^>]*)>`)
	htmlHrefRe      = regexp.MustCompile(`(?is)\bhref\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s>]+))`)
	htmlRelRe       = regexp.MustCompile(`(?is)\brel\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s>]+))`)
	htmlAriaHidRe   = regexp.MustCompile(`(?is)\baria-hidden\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s>]+))`)
	htmlStyleRe     = regexp.MustCompile(`(?is)\bstyle\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s>]+))`)
	htmlMainRe      = regexp.MustCompile(`(?is)<main\b[^>]*>.*?</main>`)
	htmlArticleRe   = regexp.MustCompile(`(?is)<article\b[^>]*>.*?</article>`)
	hiddenStyleRe   = regexp.MustCompile(`(?is)(display\s*:\s*none|visibility\s*:\s*hidden)`)
	hiddenAttrRe    = regexp.MustCompile(`(?is)(?:^|\s)hidden(?:\s|=|/|$)`)
	htmlBlockTags   = map[string]bool{"p": true, "div": true, "br": true, "li": true, "tr": true, "h1": true, "h2": true, "h3": true, "h4": true, "section": true, "article": true, "blockquote": true, "pre": true, "table": true, "ul": true, "ol": true, "main": true, "header": true, "footer": true}
	htmlVoidTags    = map[string]bool{"area": true, "base": true, "br": true, "col": true, "embed": true, "hr": true, "img": true, "input": true, "link": true, "meta": true, "param": true, "source": true, "track": true, "wbr": true}
	htmlChromeTags  = map[string]bool{"nav": true, "header": true, "footer": true, "aside": true}
	htmlRawTagNames = map[string]bool{"script": true, "style": true, "noscript": true, "head": true}
)

// htmlText returns the readable text of an HTML document, one block per
// line, and the links a crawl may follow (see htmlLinks). Text is taken from
// the page's <main> (or <article> when there is no main) when it has one;
// navigation, page chrome and hidden elements are left out either way.
func htmlText(s string) (string, []string) {
	return htmlTextFor(s, false)
}

// htmlTextFor is htmlText with the page kind: on a listing page (a forum or
// thread listing identified by its URL) link-heavy blocks are content and
// stay; page chrome is removed by class and id instead.
func htmlTextFor(s string, listPage bool) (string, []string) {
	src := readableHTML(s, listPage)
	var b strings.Builder
	for i := 0; i < len(src); {
		if src[i] != '<' {
			j := strings.IndexByte(src[i:], '<')
			if j < 0 {
				j = len(src) - i
			}
			b.WriteString(src[i : i+j])
			i += j
			continue
		}
		if strings.HasPrefix(src[i:], "<!--") {
			if end := strings.Index(src[i+4:], "-->"); end >= 0 {
				i += 4 + end + 3
				continue
			}
			break
		}
		tagTo := tagEnd(src, i)
		if tagTo < 0 {
			break
		}
		inside := strings.TrimSpace(src[i+1 : tagTo-1])
		closing := strings.HasPrefix(inside, "/")
		if closing {
			inside = strings.TrimSpace(inside[1:])
		}
		lower := strings.ToLower(inside)
		name, attrs := lower, ""
		if k := strings.IndexAny(lower, " \t\r\n/"); k >= 0 {
			name, attrs = lower[:k], inside[k:]
		}
		i = tagTo
		if htmlRawTagNames[name] {
			if !closing {
				i = skipToClose(src, i, name)
			}
			continue
		}
		if !closing && (htmlChromeTags[name] || hiddenElement(attrs)) {
			if !htmlVoidTags[name] {
				i = skipElement(src, i, name)
			}
			continue
		}
		if htmlBlockTags[name] && !closing {
			b.WriteByte('\n')
		}
	}
	text := normalizeBlocks(html.UnescapeString(b.String()))
	if hasContentRegion(s) {
		return text, htmlLinks(s)
	}
	return text, htmlLinks(src)
}

// readableHTML keeps the content regions (<main>, else <article>) when the
// page has them; a page with neither is read whole after its link-heavy
// blocks (menus, link lists) are cut out, and the scanner still drops its
// chrome and hidden elements.
func readableHTML(s string, listPage bool) string {
	regions := contentRegions(s)
	if len(regions) == 0 {
		if listPage {
			return stripChromeBlocks(s)
		}
		return stripLinkBlocks(s)
	}
	var b strings.Builder
	for _, r := range regions {
		b.WriteString(s[r[0]:r[1]])
		b.WriteByte('\n')
	}
	return b.String()
}

// contentRegions are the byte ranges of every <main>, or of every <article>
// when the page has no <main>.
func contentRegions(s string) [][]int {
	if r := htmlMainRe.FindAllStringIndex(s, -1); len(r) > 0 {
		return r
	}
	return htmlArticleRe.FindAllStringIndex(s, -1)
}

// hasContentRegion reports whether the page marks its content with main or
// article.
func hasContentRegion(s string) bool { return len(contentRegions(s)) > 0 }

// hiddenElement reports whether an element's attributes hide it: the hidden
// attribute, aria-hidden="true", or an inline display:none / visibility:hidden.
func hiddenElement(attrs string) bool {
	if hiddenAttrRe.MatchString(attrs) {
		return true
	}
	if strings.EqualFold(attrValue(htmlAriaHidRe, attrs), "true") {
		return true
	}
	return hiddenStyleRe.MatchString(attrValue(htmlStyleRe, attrs))
}

// skipToClose moves past the closing tag of a raw-text element (script,
// style, noscript, head). Without a closing tag it returns len(s), which
// ends the scan.
func skipToClose(s string, i int, name string) int {
	close := indexClosingTag(s[i:], name)
	if close < 0 {
		return len(s)
	}
	i += close
	if gt := strings.IndexByte(s[i:], '>'); gt >= 0 {
		return i + gt + 1
	}
	return len(s)
}

// skipElement returns the offset just past the closing tag matching an
// element whose opening tag ended at i. Nested elements of the same name are
// counted; comments are skipped.
func skipElement(s string, i int, name string) int {
	depth := 1
	for i < len(s) {
		j := strings.IndexByte(s[i:], '<')
		if j < 0 {
			return len(s)
		}
		p := i + j
		if strings.HasPrefix(s[p:], "<!--") {
			end := strings.Index(s[p+4:], "-->")
			if end < 0 {
				return len(s)
			}
			i = p + 4 + end + 3
			continue
		}
		tagTo := tagEnd(s, p)
		if tagTo < 0 {
			return len(s)
		}
		inside := strings.TrimSpace(s[p+1 : tagTo-1])
		self := strings.HasSuffix(inside, "/")
		closing := strings.HasPrefix(inside, "/")
		if closing {
			inside = strings.TrimSpace(inside[1:])
		}
		nm := strings.ToLower(inside)
		if k := strings.IndexAny(nm, " \t\r\n/"); k >= 0 {
			nm = nm[:k]
		}
		if nm == name && !self && !htmlVoidTags[nm] {
			if closing {
				depth--
				if depth == 0 {
					return tagTo
				}
			} else {
				depth++
			}
		}
		i = tagTo
	}
	return len(s)
}

// tagEnd returns the offset just past the ">" that ends the tag starting at
// s[i]. A ">" inside a quoted attribute value does not end the tag; an
// unmatched quote ends the tag at the first ">" before the next "<", since
// hand-written CMS markup sometimes leaves one open.
func tagEnd(s string, i int) int {
	var quote byte
	firstGT := -1
	for j := i + 1; j < len(s); j++ {
		c := s[j]
		if quote != 0 {
			if c == quote {
				quote = 0
			} else if c == '>' && firstGT < 0 {
				firstGT = j
			} else if c == '<' && firstGT >= 0 {
				return firstGT + 1
			}
			continue
		}
		switch c {
		case '"', '\'':
			quote = c
		case '>':
			return j + 1
		}
	}
	return -1
}

// htmlTitle reads <title>, then <h1>, and returns the plain text.
func htmlTitle(s string) string {
	for _, re := range []*regexp.Regexp{htmlTitleRe, htmlH1Re} {
		if m := re.FindStringSubmatch(s); len(m) == 2 {
			if t := normalizeBlocks(html.UnescapeString(m[1])); t != "" {
				return strings.SplitN(t, "\n", 2)[0]
			}
		}
	}
	return ""
}

// normalizeBlocks trims each line, folds runs of whitespace to one space and
// drops empty lines, so one paragraph is one citable line.
func normalizeBlocks(s string) string {
	var out []string
	for _, line := range strings.Split(s, "\n") {
		line = strings.Join(strings.Fields(line), " ")
		if line != "" {
			out = append(out, line)
		}
	}
	return strings.Join(out, "\n")
}

// htmlLinks picks the links a crawl follows: anchors inside <main>, or inside
// <article> when the page has no main, plus any rel="next" anchor anywhere on
// the page. A page with neither region offers every anchor. Links to the site
// root ("/") and rel="home" anchors are never offered.
func htmlLinks(s string) []string {
	regions := contentRegions(s)
	var links []string
	for _, m := range htmlAnchorRe.FindAllStringSubmatchIndex(s, -1) {
		attrs := ""
		if m[2] >= 0 {
			attrs = s[m[2]:m[3]]
		}
		href := attrValue(htmlHrefRe, attrs)
		if href == "" {
			continue
		}
		rel := attrValue(htmlRelRe, attrs)
		if relHas(rel, "home") || isRootHref(href) {
			continue
		}
		ok := len(regions) == 0
		if !ok {
			for _, r := range regions {
				if m[0] >= r[0] && m[1] <= r[1] {
					ok = true
					break
				}
			}
		}
		if !ok && relHas(rel, "next") {
			ok = true
		}
		if ok {
			links = append(links, strings.TrimSpace(html.UnescapeString(href)))
		}
	}
	return links
}

func attrValue(re *regexp.Regexp, attrs string) string {
	m := re.FindStringSubmatch(attrs)
	if len(m) == 0 {
		return ""
	}
	for _, v := range m[1:] {
		if v != "" {
			return v
		}
	}
	return ""
}

func relHas(rel, want string) bool {
	for _, f := range strings.Fields(strings.ToLower(rel)) {
		if f == want {
			return true
		}
	}
	return false
}

// isRootHref reports whether href points at the site root ("/" or "/#x").
func isRootHref(href string) bool {
	h := strings.TrimSpace(href)
	if i := strings.IndexByte(h, '#'); i >= 0 {
		h = h[:i]
	}
	return h == "/"
}

// indexClosingTag finds "</name" in s, ignoring case, followed by ">",
// whitespace or "/". It returns the offset of "<", or -1.
func indexClosingTag(s, name string) int {
	for i := 0; i+2+len(name) <= len(s); i++ {
		if s[i] != '<' || s[i+1] != '/' || !strings.EqualFold(s[i+2:i+2+len(name)], name) {
			continue
		}
		after := i + 2 + len(name)
		if after >= len(s) {
			return i
		}
		switch s[after] {
		case ' ', '\t', '\r', '\n', '>', '/':
			return i
		}
	}
	return -1
}
