// The reply style setting: how yy talks in its replies (cute, lively,
// strict, or its built-in default tone).
package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"yy/internal/prompt"
)

// replyStyleOptions are the reply styles the settings offer, in the order of
// the drop-down: the default tone first, then the three named styles.
func replyStyleOptions() []choiceOption {
	return []choiceOption{
		{prompt.StyleDefault, tr("Default", "默认")},
		{prompt.StyleCute, tr("Cute", "可爱")},
		{prompt.StyleLively, tr("Lively", "活泼")},
		{prompt.StyleStrict, tr("Strict", "严谨")},
	}
}

// replyStyleHint is the one-line description under the drop-down of the
// style picked, so the choice can be made without saving first.
func replyStyleHint(style string) string {
	switch prompt.NormalizeStyle(style) {
	case prompt.StyleCute:
		return tr("Soft and friendly with a little playfulness; facts, commands and paths stay exact.",
			"软萌亲切、略带俏皮；结论、命令和路径保持准确。")
	case prompt.StyleLively:
		return tr("Light and energetic, short sentences, conclusion first; details stay exact.",
			"轻快有精神，短句为主，结论先行；细节保持准确。")
	case prompt.StyleStrict:
		return tr("Calm and objective: conclusion, evidence, then what is still uncertain.",
			"克制客观：先结论，再依据，不确定的直说。")
	}
	return tr("yy's built-in tone: clear and direct, evidence first.",
		"yy 默认语气：清楚直接，先给结论与依据。")
}

// settingsReplyStyle is the card of the reply style drop-down and the hint
// that follows the style picked. Save keeps it for the next run; Cancel puts
// the saved style back.
func (a *app) settingsReplyStyle() {
	settingsCard(tr("Reply style", "回复风格"), func() {
		settingsRow(tr("Style", "风格"), func() {
			a.settingsSelect(a.fReplyStyle, replyStyleOptions(), tr("Reply style", "回复风格"))
		})
		ui.Dynamic(func() {
			ui.Text(replyStyleHint(a.fReplyStyle.Get())).Style(s.FontSize(11.5), s.TextColor(fgFaint))
		})
	})
}
