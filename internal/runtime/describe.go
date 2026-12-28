package runtime

import (
	"fmt"
	"strings"
	"unicode"
)

// OneLineText squashes whitespace and cuts a long argument to max runes.
// It builds the result in one pass and stops at the cut, so a long
// command or script is not split into words and copied whole just to show
// its first line.
func OneLineText(s string, max int) string {
	var b strings.Builder
	n := 0
	space := false
	for _, r := range s {
		if unicode.IsSpace(r) {
			if n > 0 {
				space = true
			}
			continue
		}
		if space {
			if n == max {
				return b.String() + "…"
			}
			b.WriteByte(' ')
			n++
			space = false
		}
		if n == max {
			return b.String() + "…"
		}
		b.WriteRune(r)
		n++
	}
	return b.String()
}

// BrowserTargetText names the element a browser_click or browser_type call
// acts on: its CSS selector, or its snapshot ref as #N.
func BrowserTargetText(ref int, selector string) string {
	if s := OneLineText(selector, 60); s != "" {
		return s
	}
	if ref > 0 {
		return fmt.Sprintf("#%d", ref)
	}
	return ""
}
