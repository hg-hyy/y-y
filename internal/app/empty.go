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
			text: tr("Show me what yy can do and walk me through a first task", "介绍一下 yy 能做什么，并带我完成第一个任务"),
			desc: tr("Learn what yy does, try a first task", "了解 yy 的能力，上手第一个任务"),
			icon: kit.AssistantIcon,
		},
		{
			text: tr("Design a clean, modern personal homepage and preview it", "帮我设计一个简洁现代的个人主页，并生成网页预览"),
			desc: tr("Build an HTML page with a live preview", "生成网页，在右侧实时预览"),
			icon: kit.WebIcon,
		},
		{
			text: tr("Review this project's changes from the past week and write a weekly summary", "看看这个项目最近一周的改动，帮我写一份工作总结"),
			desc: tr("Turn commits and changes into a summary", "从提交和改动中提炼要点"),
			icon: kit.FileIcon,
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

// empty is what a new conversation shows. It scrolls when the window is too
// short for it, as the handover card can make it.
func (a *app) empty() {
	ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(8), s.Padding(24)).Children(func() {
			ui.Text("yy").Style(s.FontSize(30), s.FontWeight(s.Semibold), s.TextColor(fgText))
			ui.Text(tr("Ask anything. I'll read, compare, and summarize.", "随便问点什么，我来阅读、比较和总结。")).Style(s.FontSize(14), s.TextColor(fgMuted))
			ui.Row().Style(s.Gap(12), s.Wrap(true), s.Justify(s.Center), s.MaxWidth(640), s.PaddingTop(12)).Children(func() {
				for _, c := range promptCards() {
					a.chip(c)
				}
			})
			ui.Text(tr("Or start with a command", "或者直接试个命令")).Style(s.FontSize(11.5), s.TextColor(fgMuted), s.PaddingTop(6))
			ui.Row().Style(s.Gap(8), s.Wrap(true), s.Justify(s.Center), s.MaxWidth(640)).Children(func() {
				for _, t := range tipCards() {
					a.tipChip(t)
				}
			})
			a.handoverView()
		})
	})
}

// tipChip is one command the empty chat offers: a small pill that fills the
// composer with the command and says what it does on hover. Like a
// suggestion card it only fills the draft, so nothing runs until the person
// sends it.
func (a *app) tipChip(t tip) {
	ui.ButtonBase().Label(t.text).OnClick(func() { a.draft.Set(t.text) }).Tooltip(t.desc).
		Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(false),
			s.Padding(4, 12), s.Radius(999), s.Background(bgCard), s.BorderWidth(1),
			s.BorderColor(fgBorder), s.Cursor(s.CursorPointer),
			s.Hover(s.Background(bgFieldHover)),
			ui.Animate(kit.PressTransition()), s.Pressed(s.Scale(0.97))).
		Children(func() {
			ui.Text(t.text).Style(s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(fgText), s.MaxLines(1))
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
