package app

import (
	"yy/internal/ui/kit"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// promptCard is one of the suggestions the empty chat offers: the question
// it fills in, the line under it and the icon of its tile.
type promptCard struct {
	text string
	desc string
	icon *ui.SVG
}

// promptCards are the questions the empty chat offers, in the interface
// language.
func promptCards() []promptCard {
	return []promptCard{
		{
			text: tr("Why did signups drop last week?", "上周注册量为什么下降？"),
			desc: tr("Trace the numbers to the cause", "查数据，找原因"),
			icon: kit.SparkIcon,
		},
		{
			text: tr("Explain this stack trace to me", "帮我解释这段堆栈"),
			desc: tr("Read the error, name the line", "读懂报错，指出出错行"),
			icon: kit.TerminalIcon,
		},
		{
			text: tr("Compare two caching designs", "比较两种缓存方案"),
			desc: tr("Compare both side by side", "并排列出取舍"),
			icon: kit.DiffIcon,
		},
	}
}

// promptSuggestions are the questions the empty chat offers, in the
// interface language.
func promptSuggestions() []string {
	cards := promptCards()
	out := make([]string, len(cards))
	for i, c := range cards {
		out[i] = c.text
	}
	return out
}

// empty is what a new conversation shows.
func (a *app) empty() {
	ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(8), s.Padding(24)).Children(func() {
		ui.Text("yy").Style(s.FontSize(30), s.FontWeight(s.Semibold), s.TextColor(fgText))
		ui.Text(tr("Ask anything. I'll read, compare, and summarize.", "随便问点什么，我来阅读、比较和总结。")).Style(s.FontSize(14), s.TextColor(fgMuted))
		ui.Row().Style(s.Gap(12), s.Wrap(true), s.Justify(s.Center), s.MaxWidth(640), s.PaddingTop(12)).Children(func() {
			for _, c := range promptCards() {
				a.chip(c)
			}
		})
	})
}

// chip is one suggestion card: a tinted icon tile, the question and a line
// saying what it does. Clicking it fills the composer with the question.
func (a *app) chip(c promptCard) {
	ui.ButtonBase().Label(c.text).OnClick(func() { a.draft.Set(c.text) }).
		Style(s.Direction(s.Vertical), s.Align(s.Start), s.Justify(s.Start), s.NoShrink(false),
			s.Width(200), s.Gap(6), s.Padding(12), s.Radius(12), s.Background(bgCard),
			s.BorderWidth(1), s.BorderColor(fgBorder), s.Cursor(s.CursorPointer),
			s.Hover(s.Background(bgFieldHover)),
			ui.Animate(kit.PressTransition()), s.Pressed(s.Scale(0.97))).
		Children(func() {
			ui.Row().Style(s.Width(28), s.Height(28), s.Radius(8), s.Background(bgField),
				s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				ui.Icon(func() *ui.SVG { return c.icon }).Style(s.FontSize(15), s.TextColor(fgAccent))
			})
			ui.Text(c.text).Style(s.FontSize(12.5), s.FontWeight(s.Medium), s.TextColor(fgText), s.MaxLines(2))
			ui.Text(c.desc).Style(s.FontSize(11), s.TextColor(fgMuted), s.MaxLines(2))
		})
}
