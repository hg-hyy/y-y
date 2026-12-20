package prompt

import "strings"

// The reply styles the settings offer, as config.json spells them. The
// default style is the empty string: yy's built-in tone, with no line added
// to the instructions.
const (
	StyleDefault = ""
	StyleCute    = "cute"
	StyleLively  = "lively"
	StyleStrict  = "strict"
)

// NormalizeStyle maps a configured reply style to one of the Style
// constants. Anything unknown, including an empty or older value, is the
// default style, so a hand-edited or future value never breaks a run.
func NormalizeStyle(style string) string {
	switch strings.ToLower(strings.TrimSpace(style)) {
	case StyleCute, "可爱":
		return StyleCute
	case StyleLively, "活泼":
		return StyleLively
	case StyleStrict, "严谨", "serious":
		return StyleStrict
	}
	return StyleDefault
}

// StyleNote is the line appended to the instructions for a reply style; it
// is empty for the default style, so the default prompt is unchanged. Each
// note stays within 70 characters and only changes the tone: facts, commands,
// paths and code still have to be exact.
func StyleNote(style string) string {
	switch NormalizeStyle(style) {
	case StyleCute:
		return "回复风格：可爱。语气软萌亲切，可少量用「呀、啦、哦、～」和 1 个表情；命令、路径、代码与结论保持准确；其他语言同样保持。"
	case StyleLively:
		return "回复风格：活泼。语气轻快有精神，多用短句，可少量用感叹号和表情；先给结论，技术细节保持准确；其他语言同样保持。"
	case StyleStrict:
		return "回复风格：严谨。语气克制客观，先结论后依据，区分事实与推测，不确定就直说；少用感叹号、表情和语气词，结论与引用保持准确；其他语言同样保持。"
	}
	return ""
}
