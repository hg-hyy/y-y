package app

import "yy/internal/runtime"

// oneLineText squashes whitespace and cuts a long argument to max runes.
func oneLineText(s string, max int) string { return runtime.OneLineText(s, max) }

// browserTargetText names the element a browser_click or browser_type call
// acts on: its CSS selector, or its snapshot ref as #N.
func browserTargetText(ref int, selector string) string {
	return runtime.BrowserTargetText(ref, selector)
}
