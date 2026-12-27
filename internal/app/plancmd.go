// Plan mode: a session-only read-only mode for exploring and writing a plan
// before carrying it out. Only read tools are mounted and the prompt asks for
// a plan; turning it off restores the normal tools at once.
package app

import "strings"

// planInstructions is put in front of the normal prompt while plan mode is
// on: read-only exploration and a written plan, no edits, commands or
// installs until the person turns it off.
const planInstructions = "# Plan mode\n\nYou are in PLAN mode for this session: explore with read-only tools only (read_file, rg, search_chats, calculate, now" +
	", web reads and ask_user when available). Do not modify files, run shell commands, use ssh or ssh_file, MCP tools, skills scripts or install anything. " +
	"Before proposing, state the assumptions you made, any ambiguity in the request and the trade-offs between options; if a simpler approach exists, say so and recommend it. " +
	"For each step, say how it will be verified (a test, command or check). " +
	"Return a clear, concrete plan with the files and changes you would make; put exact proposed edits in a fenced diff block (```diff) so the person can review them inline on the plan card. The person approves the card or turns plan mode off when they want it carried out."

// planCommand answers /plan [on|off].
func (a *app) planCommand(cmd string, fields []string) {
	// Switching rebuilds the agent and its tool set; wait until the run in
	// flight has finished so a tool is never pulled out from under it.
	if a.busy.Peek() {
		a.notice(cmd, tr("A run is in flight: wait for it to finish or stop it before changing plan mode.", "有任务正在进行：请等待完成或先停止，再切换规划模式。"))
		return
	}
	on := !a.planOn()
	if len(fields) > 1 {
		switch strings.ToLower(fields[1]) {
		case "on":
			on = true
		case "off":
			on = false
		default:
			a.notice(cmd, tr("Usage: /plan [on|off] — read-only planning mode: only read tools are mounted until it is turned off.", "用法：/plan [on|off] — 只读规划模式：在关闭前只挂载只读工具。"))
			return
		}
	}
	if a.planMode.Peek() == on {
		if on {
			a.notice(cmd, tr("Plan mode is already on: only read tools are mounted.", "规划模式已经开启：当前只挂载只读工具。"))
		} else {
			a.notice(cmd, tr("Plan mode is already off.", "规划模式已经关闭。"))
		}
		return
	}
	a.planMode.Set(on)
	grillOff := false
	if on && a.grillOn() {
		a.grillMode.Set(false)
		grillOff = true
	}
	// Rebuild the agent with the new tool set, keeping the chats' sessions.
	a.rebuildChatModels()
	if on {
		msg := tr("Plan mode is on for this session: only read-only tools are mounted and the model is asked to return a plan. Nothing can be edited or run until you turn it off with /plan off.", "本次会话已开启规划模式：只挂载只读工具，模型会给出计划，在 /plan off 之前不能改文件或运行命令。")
		if grillOff {
			msg += tr(" Grill mode is off: the two modes are mutually exclusive.", " 追问模式已关闭：两个模式互斥。")
		}
		a.notice(cmd, msg)
		return
	}
	a.notice(cmd, tr("Plan mode is off: the normal tools are back.", "规划模式已关闭：恢复正常工具集。"))
}
