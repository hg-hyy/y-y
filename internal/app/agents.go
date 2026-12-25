package app

import (
	"os"
	"path/filepath"
	"strings"
)

// starterAgentsMD is what /init writes when the person has no user-level
// AGENTS.md to copy yet.
const starterAgentsMD = `# AGENTS.md

Project instructions for yy. They are added to the first message of every chat in this folder.

- Think before coding: state assumptions, ambiguities and trade-offs; stop and ask when unclear.
- Keep it simple: write the smallest change that solves the task; no unrequested features or abstractions.
- Make precise edits: touch only what the task needs; do not refactor unrelated code.
- Work toward a verifiable goal: turn the task into checks and iterate until they pass.
- Name the checks: write the fast command every change must pass and the full one before a release into this file.

- Add the rules this project should follow.
`

// initCommand creates the project's AGENTS.md from the person's own
// (%USERPROFILE%\.yy\AGENTS.md), the way /init seeds a project file in other
// coding agents. It never overwrites: an AGENTS.md already in the project
// folder wins. Without a user-level file it writes a starter to
// %USERPROFILE%\.yy\AGENTS.md first and copies that.
func (a *app) initCommand(cmd string) {
	c := a.cur
	if c == nil || c.proj == 0 {
		a.notice(cmd, tr("Open a chat in a project first: /init writes the project's AGENTS.md.", "请先打开某个项目下的聊天：/init 会写入该项目的 AGENTS.md。"))
		return
	}
	p := a.projectByID(c.proj)
	if p == nil || p.path == "" {
		a.notice(cmd, tr("This chat has no project folder.", "当前聊天没有所属的项目文件夹。"))
		return
	}
	path := filepath.Join(p.path, "AGENTS.md")
	if info, err := os.Stat(path); err == nil && !info.IsDir() {
		a.notice(cmd, path+tr(" already exists: edit it to change the project's instructions.", " 已存在：可直接编辑它来修改项目指令。"))
		return
	}
	user := a.folderFor(c).userFile()
	if user == "" {
		a.notice(cmd, tr("Could not find the user-level AGENTS.md folder.", "找不到用户级 AGENTS.md 所在的目录。"))
		return
	}
	data, err := os.ReadFile(user)
	created := false
	if err != nil || strings.TrimSpace(string(data)) == "" {
		data = []byte(starterAgentsMD)
		if err := os.MkdirAll(filepath.Dir(user), 0o755); err != nil {
			a.notice(cmd, tr("Could not make ", "无法创建目录 ")+filepath.Dir(user)+tr(": ", "：")+err.Error())
			return
		}
		if err := os.WriteFile(user, data, 0o644); err != nil {
			a.notice(cmd, tr("Could not write ", "无法写入 ")+user+tr(": ", "：")+err.Error())
			return
		}
		created = true
	}
	target := filepath.Join(p.path, "AGENTS.md")
	if err := os.WriteFile(target, data, 0o644); err != nil {
		a.notice(cmd, tr("Could not write ", "无法写入 ")+target+tr(": ", "：")+err.Error())
		return
	}
	msg := tr("Wrote ", "已写入 ") + target + tr(" from ", "，来源：") + user + tr(".", "。")
	if created {
		msg = tr("Wrote ", "已写入 ") + user + tr(" with a starter and copied it to ", "（初始模板），并已复制到 ") + target + tr(".", "。")
	}
	if !p.trusted {
		msg += tr(" Trust this folder to have yy read it.", " 信任此文件夹后 yy 才会读取它。")
	}
	a.notice(cmd, msg)
}
