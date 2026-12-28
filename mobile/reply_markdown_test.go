package main

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestYyReplyRendersMarkdown checks yy's replies on the phone are drawn as
// Markdown: headings, bold text, inline code and lists show their text
// without the Markdown punctuation.
func TestYyReplyRendersMarkdown(t *testing.T) {
	a := newApp()
	tt := ui.NewTester(a.view, 420, 800)
	defer tt.Close()
	tt.Frame()
	a.screen.Set("chat")
	a.sessionTitle.Set("My chat")
	a.lines.Set([]chatLine{{kind: "yy", text: "# 标题\n\n**粗体** 和 `code`\n\n- 第一项\n- 第二项"}})
	tt.Frame()
	for _, want := range []string{"标题", "粗体", "code", "第一项", "第二项"} {
		if !tt.HasText(want) {
			t.Fatalf("Markdown reply lacks %q: %q", want, tt.Texts())
		}
	}
	for _, raw := range []string{"# 标题", "**粗体**", "- 第一项"} {
		if tt.HasText(raw) {
			t.Fatalf("Markdown reply still shows raw syntax %q: %q", raw, tt.Texts())
		}
	}
}
