package runtime

import (
	"fmt"
	"strings"
)

// OneLineText squashes whitespace and cuts a long argument to max runes.
func OneLineText(s string, max int) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > max {
		return string(r[:max]) + "…"
	}
	return s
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
