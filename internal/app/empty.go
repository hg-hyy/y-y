package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// promptSuggestions are the questions the empty chat offers, in the
// interface language.
func promptSuggestions() []string {
	return []string{
		tr("Why did signups drop last week?", "上周注册量为什么下降？"),
		tr("Explain this stack trace to me", "帮我解释这段堆栈"),
		tr("Compare two caching designs", "比较两种缓存方案"),
	}
}

// empty is what a new conversation shows.
func (a *app) empty() {
	ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(8), s.Padding(24)).Children(func() {
		ui.Text("yy").Style(s.FontSize(30), s.FontWeight(s.Semibold), s.TextColor(fgText))
		ui.Text(tr("Ask anything. I'll read, compare, and summarize.", "随便问点什么，我来阅读、比较和总结。")).Style(s.FontSize(14), s.TextColor(fgMuted))
		ui.Row().Style(s.Gap(8), s.Wrap(true), s.Justify(s.Center), s.MaxWidth(580), s.PaddingTop(12)).Children(func() {
			for _, p := range promptSuggestions() {
				a.chip(p)
			}
		})
	})
}

// chip fills the composer with a question.
func (a *app) chip(text string) {
	ui.ButtonBase().Label(text).OnClick(func() { a.draft.Set(text) }).
		Style(s.Padding(6, 12), s.Radius(999), s.Background(bgCard), s.BorderWidth(1), s.BorderColor(fgBorder),
			s.Cursor(s.CursorPointer), s.Hover(s.Background(bgFieldHover))).
		Children(func() {
			ui.Text(text).Style(s.FontSize(12.5), s.TextColor(fgMuted))
		})
}
