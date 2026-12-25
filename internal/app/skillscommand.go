package app

import "strings"

// skillsCommand lists the skills the chat's folder offers. A skill that
// turns off model invocation is marked: the model does not see it, but its
// /NAME command still works.
func (a *app) skillsCommand(cmd string) {
	found := a.skillsFor(a.cur)
	if len(found) == 0 {
		a.notice(cmd, tr("No skills found. Add a folder with a SKILL.md under the yy skills folder, or under .agents/skills or .yy/skills of a trusted project.", "未找到技能。请在 yy 的 skills 目录、受信任项目的 .agents/skills 或 .yy/skills 下添加包含 SKILL.md 的文件夹。"))
		return
	}
	var b strings.Builder
	b.WriteString(tr("Skills:", "技能："))
	for _, s := range found {
		b.WriteString("\n- /" + s.Name)
		if !s.ModelInvocation {
			b.WriteString(tr(" (slash only)", "（仅斜杠命令）"))
		}
		if s.Description != "" {
			b.WriteString(tr(": ", "：") + s.Description)
		}
	}
	a.notice(cmd, b.String())
}
