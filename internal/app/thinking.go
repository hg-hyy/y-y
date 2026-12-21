// The reasoning fold above a reply. While the model is still thinking, its
// reasoning scrolls in a fixed three-line window that follows the newest
// text, so the reply below does not jump with every line. Once the reply is
// done the fold collapses to its title and a one-line preview of the first
// line; opening it shows the whole reasoning with a fade and a short rise
// rather than a height animation.
package app

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"yy/internal/ui/kit"
)

const (
	// thinkWindowLines is how many lines of reasoning the live window shows.
	thinkWindowLines = 3
	// thinkLineHeight is the line height of the reasoning text, in DIPs.
	thinkLineHeight float32 = 18
	// thinkWindowPadY is the vertical padding of the reasoning window.
	thinkWindowPadY float32 = 9
	// thinkWindowHeight is the fixed height of the live window: three lines
	// and the panel's padding.
	thinkWindowHeight = thinkWindowLines*thinkLineHeight + 2*thinkWindowPadY
	// thinkPreviewMax is how long the closed fold's preview may be, in runes.
	thinkPreviewMax = 90
)

// thinkTail returns the last n lines of the reasoning text, CRLF folded and
// trailing blank lines dropped, so the window shows the newest words.
func thinkTail(text string, n int) string {
	if n <= 0 {
		return ""
	}
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.TrimRight(text, "\n")
	if strings.TrimSpace(text) == "" {
		return ""
	}
	lines := strings.Split(text, "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n")
}

// thinkPreview is the first non-empty line of the reasoning, shortened to
// max runes for the closed fold.
func thinkPreview(text string, max int) string {
	for _, line := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		if line = strings.TrimSpace(line); line != "" {
			return oneLineText(line, max)
		}
	}
	return ""
}

// thinkingBlock is the fold above a reply's steps: a title row with a
// chevron and, while the reply is done and the fold closed, the first line
// of the reasoning; a fixed-height window of the latest reasoning while the
// model is still thinking; and the full reasoning in a scrolling panel when
// opened after the reply finished.
func (a *app) thinkingBlock(t *turn) {
	if t == nil || t.think == nil || t.thinkOpen == nil {
		return
	}
	ui.Show(func() bool { return strings.TrimSpace(t.think.Get()) != "" }, func() {
		live := func() bool { return t.done != nil && !t.done.Get() }
		open := func() bool { return live() || t.thinkOpen.Get() }
		ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
			ui.ButtonBase().Label(tr("Thinking", "深度思考")).
				Tooltip(tr("Show the model's reasoning", "查看模型思考过程")).
				OnClick(func() { t.thinkOpen.Set(!t.thinkOpen.Peek()) }).
				Style(s.AlignSelf(s.Start), s.MinHeight(28), s.Align(s.Center), s.Justify(s.Start), s.Gap(6),
					s.Padding(2, 6), s.Radius(6), s.Cursor(s.CursorPointer), s.Hover(s.Background(bgField))).
				Children(func() {
					ui.Icon(func() *ui.SVG {
						if open() {
							return kit.ChevronDownIcon
						}
						return kit.ChevronRightIcon
					}).Style(s.FontSize(11), s.TextColor(fgMuted))
					ui.Text(func() string {
						if live() {
							return tr("Thinking…", "深度思考中…")
						}
						return tr("Thinking", "深度思考")
					}).Style(s.FontSize(12), s.TextColor(fgMuted))
					ui.Show(func() bool { return !open() }, func() {
						ui.Text(func() string { return thinkPreview(t.think.Get(), thinkPreviewMax) }).
							Style(s.FontSize(12), s.TextColor(fgFaint), s.MaxLines(1), s.Shrink(1), s.MinWidth(0))
					}, nil)
				})
			ui.Show(live, func() {
				ui.Column().Style(s.Width(s.Fill), s.MaxWidth(560), s.Height(thinkWindowHeight),
					s.Padding(8, 11), s.Radius(10), s.Background(bgField), s.BorderWidth(1), s.BorderColor(fgLine),
					s.Overflow(s.Clip), s.Justify(s.End)).Children(func() {
					ui.Text(func() string { return thinkTail(t.think.Get(), thinkWindowLines) }).
						Style(s.FontSize(12), s.TextColor(fgMuted), s.FixedLineHeight(thinkLineHeight))
				})
			}, nil)
			ui.Show(func() bool { return !live() && open() }, func() {
				ui.Column().Style(s.Width(s.Fill), s.MaxWidth(560), s.Padding(9, 11), s.Radius(10),
					s.Background(bgField), s.BorderWidth(1), s.BorderColor(fgLine),
					ui.Animate(kit.FadeTransition()),
					s.Enter(s.Opacity(0), s.Y(-3)),
					s.Exit(s.Opacity(0), s.Y(-3))).Children(func() {
					ui.ScrollView().Style(s.MaxHeight(thinkMaxHeight)).Children(func() {
						ui.Text(func() string { return strings.TrimSpace(t.think.Get()) }).
							Style(s.FontSize(12), s.TextColor(fgMuted))
					})
				})
			}, nil)
		})
	}, nil)
}
