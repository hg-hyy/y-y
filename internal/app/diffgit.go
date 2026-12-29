package app

import (
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"yy/internal/ui/kit"
)

// diffGitList is a git source's list: the changed files newest first as
// flat rows, scrolling when there are many.
func (a *app) diffGitList() {
	ui.DynamicOn(func() int { return len(a.diffChanges.Get()) }, func(n int) {
		ui.Row().Style(s.Width(s.Fill), s.Height(22), s.Align(s.Center), s.Padding(0, 10)).Children(func() {
			ui.Text(func() string { return diffSummaryText(a.diffChanges.Get()) }).
				Style(s.FontSize(10.5), s.TextColor(fgFaint), s.MaxLines(1))
		})
		ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Padding(4), s.Gap(1)).Children(func() {
				ui.For(a.diffChanges, func(c diffChange) string { return c.ID }, func(c diffChange) {
					a.diffRow(c)
				})
			})
		})
	})
}

// diffRow is one changed file in the changes list: a press shows its diff.
// Its label names the turn for the chat's changes, so two changes of one
// file are told apart; every row shows the lines added and deleted (+N -M).
func (a *app) diffRow(c diffChange) {
	selected := func() bool { return a.diffSel.Get() == c.ID }
	turn := fmt.Sprintf(tr("turn %d", "第 %d 轮"), c.Turn)
	label := c.Name
	if c.Turn > 0 {
		label += " (" + turn + ")"
	}
	ui.ButtonBase().Label(label).Tooltip(c.Path).OnClick(func() { a.diffSel.Set(c.ID) }).
		Style(s.Width(s.Fill), s.Height(30), s.Align(s.Center), s.Gap(8), s.Padding(0, 8),
			s.Radius(7), s.Cursor(s.CursorPointer),
			s.Background(func() s.Color {
				if selected() {
					return bgFieldHover
				}
				return s.Transparent
			}),
			s.Hover(s.Background(bgField))).
		Children(func() {
			ui.Icon(kit.FileIcon).Style(s.FontSize(13), s.TextColor(func() s.Color {
				if c.Undone {
					return fgFaint
				}
				return fgAccent
			}))
			ui.Text(c.Name).Style(s.Grow(1), s.MinWidth(0), s.FontSize(12), s.TextColor(fgText), s.MaxLines(1))
			a.diffStatsTexts(c)
			ui.Text(artifactActionName(c.Action)).Style(s.FontSize(10), s.TextColor(fgMuted),
				s.Padding(2, 6), s.Radius(999), s.Background(bgField))
			if c.Undone {
				ui.Text(tr("Undone", "已撤销")).Style(s.FontSize(10), s.TextColor(fgMuted),
					s.Padding(2, 6), s.Radius(999), s.Background(bgField))
			}
			if c.Turn > 0 {
				ui.Text(turn).Style(s.FontSize(10), s.TextColor(fgFaint))
			}
		})
}

// diffStatsTexts adds the +N and -M counts of a change that can be shown
// and has lines to count; a binary or unreadable change shows none.
func (a *app) diffStatsTexts(c diffChange) {
	if c.Err != "" || (c.Add == 0 && c.Del == 0) {
		return
	}
	ui.Text(fmt.Sprintf("+%d", c.Add)).Style(s.FontSize(10.5), s.TextColor(fgStepAdd), s.MaxLines(1), s.NoShrink(true))
	ui.Text(fmt.Sprintf("-%d", c.Del)).Style(s.FontSize(10.5), s.TextColor(fgDanger), s.MaxLines(1), s.NoShrink(true))
}
