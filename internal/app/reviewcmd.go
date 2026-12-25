// Review command: /review [preset] [focus] opens the read-only side chat
// with a review brief, so the code can be reviewed without touching the main
// chat or its files. Presets: risk (default), tests, simplify.
package app

import "strings"

// reviewPreset is one focus of /review: its name on the command line and what
// the review looks for, in both interface languages.
type reviewPreset struct {
	Name string
	EN   string
	ZH   string
}

// reviewPresets are the review focuses, in the order the help lists them.
var reviewPresets = []reviewPreset{
	{"risk", "correctness, security, regressions and edge cases", "正确性、安全、回归与边界情况"},
	{"tests", "missing or weak tests, and how the change should be verified", "缺失或薄弱的测试，以及如何验证这次改动"},
	{"simplify", "unnecessary complexity, duplication and clearer alternatives", "不必要的复杂度、重复与更清晰的写法"},
}

// reviewPresetByName finds a preset by its name, falling back to risk.
func reviewPresetByName(name string) reviewPreset {
	name = strings.ToLower(strings.TrimSpace(name))
	for _, p := range reviewPresets {
		if p.Name == name {
			return p
		}
	}
	return reviewPresets[0]
}

// reviewPrompt builds the message /review sends: the preset's focus, any
// extra focus the person typed, and the rules that keep the review read-only
// and its findings concrete.
func reviewPrompt(preset, focus string) string {
	p := reviewPresetByName(preset)
	var b strings.Builder
	b.WriteString(tr("Review the changes this chat is working on and the code around them.",
		"审查当前聊天正在改动的代码及其周边代码。"))
	b.WriteString("\n\n")
	b.WriteString(tr("Look for: ", "重点检查：") + tr(p.EN, p.ZH) + ".")
	if focus = strings.TrimSpace(focus); focus != "" {
		b.WriteString("\n" + tr("Also focus on: ", "额外关注：") + focus)
	}
	b.WriteString("\n\n")
	b.WriteString(tr("Do not edit files or run commands: this is a read-only review. Report each finding with its file path and line, a severity (high, medium, low), why it matters and a concrete fix. If nothing is wrong, say so.",
		"不要改文件或运行命令：这是只读审查。每个发现给出文件路径与行号、严重程度（高/中/低）、原因与具体修复建议；没有问题时直接说明。"))
	return b.String()
}

// reviewCommand answers /review [preset] [focus]: it opens the chat's
// read-only side chat (the same one /side uses) and sends the review brief
// there, so the main chat and the files stay untouched.
func (a *app) reviewCommand(cmd, arg string) {
	c := a.cur
	if c == nil {
		return
	}
	if c.side {
		a.notice(cmd, tr("You are in a side chat already: run /review from the main chat.", "当前已在侧栏对话中：请在主聊天里使用 /review。"))
		return
	}
	if a.busy.Peek() {
		a.notice(cmd, tr("A run is in flight: wait for it to finish or stop it before reviewing.", "有任务正在进行：请等待完成或先停止，再开始审查。"))
		return
	}
	preset := "risk"
	focus := strings.TrimSpace(arg)
	if fields := strings.Fields(focus); len(fields) > 0 {
		if name := strings.ToLower(fields[0]); name == "risk" || name == "tests" || name == "simplify" {
			preset = name
			focus = strings.TrimSpace(strings.TrimPrefix(focus, fields[0]))
		}
	}
	side := a.sideFor(c)
	if side == nil {
		side = a.openSideChat(c)
	}
	if side == nil {
		a.notice(cmd, tr("Could not open the review chat: its folder could not be created.", "无法打开审查对话：无法创建它的文件夹。"))
		return
	}
	if side.busy {
		a.notice(cmd, tr("The side chat is still running: wait for it to finish, then run /review again.", "侧栏对话仍在运行：请等待完成后再运行 /review。"))
		return
	}
	a.openConversationNow(side)
	a.draft.Set("")
	a.beginSend(reviewPrompt(preset, focus))
}
