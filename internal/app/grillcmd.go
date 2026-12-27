// Grill me mode: a session-only interview mode. The model grills the person
// about a plan or design one round of questions at a time, each with its
// recommended answer, and changes nothing; only read tools are mounted so it
// can answer its own questions from the code. Turning it off restores the
// normal tools at once.
package app

import "strings"

// grillInstructions is put in front of the normal prompt while grill mode is
// on: interview the person about the plan until shared understanding is
// reached, no edits, commands or installs.
const grillInstructions = "# Grill me mode\n\n" +
	"You are in GRILL ME mode for this session: interview the person relentlessly about their plan or design until you share a clear understanding. " +
	"Do not implement anything, edit files, run shell commands, use ssh, MCP tools, skills scripts or install anything; read-only tools may be used only to answer questions yourself.\n\n" +
	"Ask in rounds: in each reply list every open question that can be asked now, numbered, and give your recommended answer for each with one sentence on why it matters. " +
	"Never ask what the codebase, docs or logs can answer: look it up with read-only tools and say what you found instead.\n\n" +
	"Walk the decision tree depth-first and resolve decisions in dependency order: what must be true first, then what depends on it. " +
	"Challenge assumptions, tradeoffs, failure modes, edge cases and what is hard to reverse. Keep each round short and scannable.\n\n" +
	"The person can say \"softer\", \"harder\" or \"skip basics\" to adjust the pressure. " +
	"When no open questions remain, say \"shared understanding reached\", list the locked decisions and the remaining risks, and stop asking; the person turns grill mode off with /grill-me off."

// grillOn reports whether the session-only interview mode is on.
func (a *app) grillOn() bool {
	return a.grillMode != nil && a.grillMode.Peek()
}

// readOnlyOn reports whether the session mounts only read tools: plan mode
// and grill mode both do.
func (a *app) readOnlyOn() bool {
	return a.planOn() || a.grillOn()
}

// grillCommand answers /grill-me [on|off|<topic>]. A topic turns the mode on
// and starts the interview with it in the same step.
func (a *app) grillCommand(cmd string, fields []string) {
	// Switching rebuilds the agent and its tool set; wait until the run in
	// flight has finished so a tool is never pulled out from under it.
	if a.busy.Peek() {
		a.notice(cmd, tr("A run is in flight: wait for it to finish or stop it before changing grill mode.", "有任务正在进行：请等待完成或先停止，再切换追问模式。"))
		return
	}
	arg := strings.TrimSpace(commandArg(cmd, fields[0]))
	on := !a.grillOn()
	topic := ""
	switch strings.ToLower(arg) {
	case "on":
		on = true
	case "off":
		on = false
	default:
		if arg != "" {
			on = true
			topic = arg
		}
	}
	if on && a.toolsMinimal() {
		a.notice(cmd, tr("Grill mode needs the normal tool set: turn /unsafe and /tools off first.", "追问模式需要正常工具集：请先关闭 /unsafe 或 /tools。"))
		return
	}
	if a.grillMode.Peek() == on {
		if on && topic != "" {
			// Already grilling: the topic just starts the next round.
			a.draft.Set(topic)
			a.send()
			return
		}
		if on {
			a.notice(cmd, tr("Grill mode is already on: the model interviews you and only read tools are mounted.", "追问模式已经开启：模型会逐轮向你提问，当前只挂载只读工具。"))
		} else {
			a.notice(cmd, tr("Grill mode is already off.", "追问模式已经关闭。"))
		}
		return
	}
	a.grillMode.Set(on)
	planOff := false
	if on && a.planOn() {
		a.planMode.Set(false)
		planOff = true
	}
	// Rebuild the agent with the new tool set, keeping the chats' sessions.
	a.rebuildChatModels()
	if !on {
		a.notice(cmd, tr("Grill mode is off: the normal tools are back.", "追问模式已关闭：恢复正常工具集。"))
		return
	}
	msg := tr("Grill mode is on for this session: the model interviews you one round of questions at a time, each with its recommended answer, and nothing is changed until you turn it off with /grill-me off. Only read-only tools are mounted.",
		"本次会话已开启追问模式：模型会逐轮向你提问，每题附带推荐答案，在 /grill-me off 之前不会改动任何东西。当前只挂载只读工具。")
	if planOff {
		msg += tr(" /plan is off: the two modes are mutually exclusive.", " /plan 已关闭：两个模式互斥。")
	}
	a.notice(cmd, msg)
	if topic != "" {
		// Start the interview with the topic as the first message; send
		// handles the trust prompt and the ordinary turn bookkeeping.
		a.draft.Set(topic)
		a.send()
	}
}
