package runtime

import (
	"strings"
	"testing"
)

// TestHTMLTextKeepsTextAfterScripts pins the script skip: a closing tag ends
// the block, so one script at the top of a page no longer swallows the body.
// The old counter treated "</script>" as an empty tag name and never
// decremented, which emptied every page that had a script.
func TestHTMLTextKeepsTextAfterScripts(t *testing.T) {
	page := `<!DOCTYPE html><html><head><title>T</title>
<script>var a = "<p>not text</p>"; if (x < 3) { y(); }</script>
<style>p { color: red }</style>
</head><body><h1>Heading</h1><p>Hello &amp; goodbye</p>
<noscript><iframe src="x"></iframe></noscript>
<script src="/app.js"></script><footer>Foot</footer></body></html>`
	got := HTMLText(page)
	for _, want := range []string{"Heading", "Hello & goodbye", "Foot"} {
		if !strings.Contains(got, want) {
			t.Errorf("HTMLText dropped %q:\n%s", want, got)
		}
	}
	for _, bad := range []string{"var a", "color: red", "iframe", "app.js"} {
		if strings.Contains(got, bad) {
			t.Errorf("HTMLText kept %q:\n%s", bad, got)
		}
	}
}

// TestHTMLTextSkipsCommentsAndEntities checks comments are markup, not text,
// and the common entities are decoded.
func TestHTMLTextSkipsCommentsAndEntities(t *testing.T) {
	got := HTMLText(`<div><!-- <p>hidden</p> -->a&nbsp;b &mdash; &quot;q&quot;</div>`)
	if strings.Contains(got, "hidden") {
		t.Errorf("comment text leaked: %q", got)
	}
	if !strings.Contains(got, "a b") || !strings.Contains(got, "— \"q\"") {
		t.Errorf("entities not decoded: %q", got)
	}
}
