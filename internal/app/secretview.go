// Inline credential masking for the chat: a key or token in a message, a
// command or a step label shows as a block with its ink transparent, so
// revealing it with the eye button changes no layout and moves no text
// around it.
package app

import (
	"unicode"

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
// reader presses the eye button beside them. A message holding a token too
// long to fit the bubble (a key, a URL) breaks between any characters, as
// word-break: break-all does, so it wraps inside the bubble instead of
// running past its edge; ordinary prose keeps its words whole.
func (a *app) maskedText(text func() string, size float32, color s.Color) {
	a.maskedTextMarked(text, nil, size, color)
}

// maskedTextMarked is maskedText with the words terms returns highlighted
// in the text, as a prompt holds the match an opened search result marked.
func (a *app) maskedTextMarked(text func() string, terms func() []string, size float32, color s.Color) {
	reveal := ui.NewSignal(false)
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Start), s.Gap(4)).Children(func() {
		ui.Spans(func() []ui.Span {
			txt := text()
			base := s.Of(s.FontSize(size), s.TextColor(color))
			parts := []textPart{{text: txt, attr: base}}
			if terms != nil {
				if ts := terms(); len(ts) > 0 {
					parts = highlightedTextParts(txt, ts, base)
				}
			}
			return maskedParts(parts, reveal.Get())
		}).Style(s.Shrink(1), s.BreakAll(func() bool { return hasOverlongToken(text()) }))
		ui.Show(func() bool { return audit.HasSecret(text()) }, func() { a.secretEye(reveal) }, nil)
	})
}

// overlongTokenRunes is the length past which a run of characters default
// wrapping keeps whole is broken between graphemes: a key, a URL or a path
// that long is wider than the bubble.
const overlongTokenRunes = 32

// hasOverlongToken reports whether text holds a run of more than
// overlongTokenRunes characters without a space or a CJK character, which
// default wrapping would let overflow the bubble. CJK characters break
// anywhere already, so they end a run.
func hasOverlongToken(text string) bool {
	run := 0
	for _, r := range text {
		if r <= ' ' || breaksAnywhere(r) {
			run = 0
			continue
		}
		run++
		if run > overlongTokenRunes {
			return true
		}
	}
	return false
}

// breaksAnywhere reports whether the default wrapping may break around r:
// CJK scripts and their punctuation break without spaces.
func breaksAnywhere(r rune) bool {
	return unicode.Is(unicode.Han, r) || unicode.Is(unicode.Hiragana, r) ||
		unicode.Is(unicode.Katakana, r) || unicode.Is(unicode.Hangul, r) ||
		(r >= 0x3000 && r <= 0x303F) || (r >= 0xFF00 && r <= 0xFFEF)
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
