// Inline credential masking for the chat: a key or token in a message, a
// command or a step label shows as a block with its ink transparent, so
// revealing it with the eye button changes no layout and moves no text
// around it.
package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"yy/internal/audit"
	"yy/internal/ui/kit"
)

// textPart is one styled run of a line that may hold credentials.
type textPart struct {
	text string
	attr s.Attr
}

// maskedParts splits each part around credentials. A secret run keeps its
// glyphs (so its width and line breaks do not change) under a block
// background; while hidden its ink is transparent, and revealing it paints
// it in the part's own color.
func maskedParts(parts []textPart, reveal bool) []ui.Span {
	var out []ui.Span
	for _, p := range parts {
		for _, seg := range audit.SecretSegments(p.text) {
			if !seg.Secret {
				out = append(out, ui.Span{Text: seg.Text, Style: p.attr})
				continue
			}
			st := s.Of(p.attr, s.Background(bgFieldHover), s.Padding(0, 3), s.Radius(4), s.Font("monospace"))
			if !reveal {
				st = s.Of(st, s.TextColor(s.Transparent))
			}
			out = append(out, ui.Span{Text: seg.Text, Style: st})
		}
	}
	return out
}

// maskedText shows text with credentials hidden behind blocks until the
// reader presses the eye button beside them.
func (a *app) maskedText(text func() string, size float32, color s.Color) {
	reveal := ui.NewSignal(false)
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Start), s.Gap(4)).Children(func() {
		ui.Spans(func() []ui.Span {
			return maskedParts([]textPart{{text(), s.Of(s.FontSize(size), s.TextColor(color))}}, reveal.Get())
		}).Style(s.Shrink(1))
		ui.Show(func() bool { return audit.HasSecret(text()) }, func() { a.secretEye(reveal) }, nil)
	})
}

// secretEye toggles whether the credentials of its line are readable.
func (a *app) secretEye(reveal *ui.Signal[bool]) {
	label := func() string {
		if reveal.Peek() {
			return tr("Hide secrets", "隐藏凭据")
		}
		return tr("Show secrets", "显示凭据")
	}
	ui.ButtonBase().Label(func() string { return label() }).Tooltip(func() string { return label() }).
		OnClick(func() { reveal.Set(!reveal.Peek()) }).
		Style(s.Width(20), s.Height(20), s.Radius(6), s.Cursor(s.CursorPointer),
			s.Hover(s.Background(bgFieldHover)), ui.Animate(kit.FadeTransition()), s.Pressed(s.Scale(0.94))).
		Children(func() {
			ui.Icon(func() *ui.SVG {
				if reveal.Get() {
					return kit.HideIcon
				}
				return kit.RevealIcon
			}).Style(s.FontSize(12), s.TextColor(fgMuted))
		})
}
