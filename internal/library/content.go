package library

import (
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"
)

const (
	// linkBlockMinRunes: a block shorter than this is not judged a menu.
	linkBlockMinRunes = 80
	// linkBlockPercent: a block whose link text is at least this share of its
	// visible text is a menu or link list and is dropped from an unscoped page.
	linkBlockPercent = 72
)

// linkBlock is one open candidate element while stripBlocks scans.
type linkBlock struct {
	name  string
	start int
	text  int
	link  int
	attrs string
}

var chromeAttrRe = regexp.MustCompile(`(?is)\b(?:class|id)\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s>]+))`)

// stripLinkBlocks removes block elements (div, section, table, ul, ol) whose
// visible text is mostly link text: the menus, link lists and breadcrumbs that
// pages without <main>/<article> wrap in plain divs. A page that would lose
// most of its text (a pure link index) is returned unchanged.
func stripLinkBlocks(s string) string {
	return stripBlocks(s, func(_ string, text, link int) bool {
		return text >= linkBlockMinRunes && link*100 >= text*linkBlockPercent
	})
}

// stripChromeBlocks removes page chrome by class or id (header, footer, nav*,
// menu, crumb*, sidebar, banner, copyright, topbar, login). It is the listing
// page's cleaner: there the link-heavy blocks are the content and stay.
func stripChromeBlocks(s string) string {
	return stripBlocks(s, func(attrs string, text, _ int) bool {
		return text > 0 && isChromeAttrs(attrs)
	})
}

// stripBlocks cuts the matching block elements out of s. A page that would
// lose most of its text is returned unchanged.
func stripBlocks(s string, drop func(attrs string, text, link int) bool) string {
	var stack []*linkBlock
	var cuts [][2]int
	inLink := 0
	for i := 0; i < len(s); {
		if s[i] != '<' {
			j := strings.IndexByte(s[i:], '<')
			if j < 0 {
				j = len(s) - i
			}
			if n := visibleRunes(s[i : i+j]); n > 0 {
				for _, b := range stack {
					b.text += n
					if inLink > 0 {
						b.link += n
					}
				}
			}
			i += j
			continue
		}
		if strings.HasPrefix(s[i:], "<!--") {
			if end := strings.Index(s[i+4:], "-->"); end >= 0 {
				i += 4 + end + 3
				continue
			}
			break
		}
		tagTo := tagEnd(s, i)
		if tagTo < 0 {
			break
		}
		raw := strings.TrimSpace(s[i+1 : tagTo-1])
		closing := strings.HasPrefix(raw, "/")
		if closing {
			raw = strings.TrimSpace(raw[1:])
		}
		lower := strings.ToLower(raw)
		name := lower
		attrs := ""
		if k := strings.IndexAny(lower, " \t\r\n/"); k >= 0 {
			name, attrs = lower[:k], raw[k:]
		}
		start := i
		selfClose := strings.HasSuffix(strings.TrimSpace(s[i+1:tagTo-1]), "/")
		i = tagTo
		if htmlRawTagNames[name] {
			if !closing {
				i = skipToClose(s, i, name)
			}
			continue
		}
		if name == "a" {
			if closing {
				if inLink > 0 {
					inLink--
				}
			} else {
				inLink++
			}
			continue
		}
		if name != "div" && name != "section" && name != "table" && name != "ul" && name != "ol" {
			continue
		}
		if !closing {
			if selfClose {
				continue
			}
			stack = append(stack, &linkBlock{name: name, start: start, attrs: strings.ToLower(attrs)})
			continue
		}
		match := -1
		for k := len(stack) - 1; k >= 0; k-- {
			if stack[k].name == name {
				match = k
				break
			}
		}
		if match < 0 {
			continue
		}
		// Only the frame this closing tag matches is balanced enough to cut;
		// frames left open above it stay in the document.
		if b := stack[match]; drop(b.attrs, b.text, b.link) {
			cuts = append(cuts, [2]int{b.start, i})
		}
		stack = stack[:match]
	}
	if len(cuts) == 0 {
		return s
	}
	sort.Slice(cuts, func(a, b int) bool { return cuts[a][0] < cuts[b][0] })
	var merged [][2]int
	for _, c := range cuts {
		if n := len(merged); n > 0 && c[0] <= merged[n-1][1] {
			if c[1] > merged[n-1][1] {
				merged[n-1][1] = c[1]
			}
			continue
		}
		merged = append(merged, c)
	}
	kept := cutRanges(s, merged)
	if before := plainRunes(s); before > 0 && plainRunes(kept)*4 < before {
		return s
	}
	return kept
}

// isChromeAttrs reports whether a tag's class or id names page chrome: header,
// footer, nav*, menu, crumb*, sidebar, banner, copyright, topbar, login.
func isChromeAttrs(attrs string) bool {
	for _, m := range chromeAttrRe.FindAllStringSubmatch(attrs, -1) {
		v := m[1]
		if v == "" {
			v = m[2]
		}
		if v == "" {
			v = m[3]
		}
		for _, tok := range strings.FieldsFunc(strings.ToLower(v), func(r rune) bool {
			return !((r >= 'a' && r <= 'z') || (r >= '0' && r <= '9'))
		}) {
			switch {
			case strings.HasPrefix(tok, "header"), strings.HasPrefix(tok, "footer"),
				strings.HasPrefix(tok, "nav"), strings.HasPrefix(tok, "menu"),
				strings.HasPrefix(tok, "crumb"), strings.HasPrefix(tok, "sidebar"),
				strings.HasPrefix(tok, "banner"), strings.HasPrefix(tok, "copyright"),
				strings.HasPrefix(tok, "topbar"), strings.HasPrefix(tok, "submenu"),
				tok == "login":
				return true
			}
		}
	}
	return false
}

// visibleRunes counts the non-space runes of a text fragment.
func visibleRunes(s string) int {
	n := 0
	for _, f := range strings.Fields(s) {
		n += utf8.RuneCountInString(f)
	}
	return n
}

// cutRanges returns s without the byte ranges.
func cutRanges(s string, cuts [][2]int) string {
	var b strings.Builder
	last := 0
	for _, c := range cuts {
		if c[0] > last {
			b.WriteString(s[last:c[0]])
		}
		last = c[1]
	}
	if last < len(s) {
		b.WriteString(s[last:])
	}
	return b.String()
}

// plainRunes is the amount of visible text in s with tags and raw blocks left
// out; it only feeds the stripBlocks guard.
func plainRunes(s string) int {
	total := 0
	for i := 0; i < len(s); {
		if s[i] != '<' {
			j := strings.IndexByte(s[i:], '<')
			if j < 0 {
				j = len(s) - i
			}
			total += visibleRunes(s[i : i+j])
			i += j
			continue
		}
		if strings.HasPrefix(s[i:], "<!--") {
			if end := strings.Index(s[i+4:], "-->"); end >= 0 {
				i += 4 + end + 3
				continue
			}
			break
		}
		tagTo := tagEnd(s, i)
		if tagTo < 0 {
			break
		}
		raw := strings.TrimSpace(s[i+1 : tagTo-1])
		closing := strings.HasPrefix(raw, "/")
		if closing {
			raw = strings.TrimSpace(raw[1:])
		}
		name := strings.ToLower(raw)
		if k := strings.IndexAny(name, " \t\r\n/"); k >= 0 {
			name = name[:k]
		}
		i = tagTo
		if htmlRawTagNames[name] && !closing {
			i = skipToClose(s, i, name)
		}
	}
	return total
}
