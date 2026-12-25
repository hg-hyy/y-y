package app

// tip is one thing worth trying in a chat: the text a click puts in the
// composer, and what it does, shown on hover. The desc carries no command
// name of its own: the text already is the command.
type tip struct {
	text string
	desc string
}

// tipCards are the commands the empty chat offers under the suggestion
// cards, in the interface language. They are yy's own commands that people
// rarely find on their own; the text is exactly what the composer takes, so
// a click never sends anything the person did not read.
func tipCards() []tip {
	return []tip{
		{
			text: "/grill-me",
			desc: tr("Be interviewed about the plan before yy starts", "动手前先被逐题追问，把需求问清楚"),
		},
		{
			text: "/plan",
			desc: tr("Plan read-only first, with how each step is checked", "先出只读方案，每一步写明如何验证"),
		},
		{
			text: "/handover",
			desc: tr("Write handover.md so another chat or person can take over", "生成交接文档 handover.md，交给另一个会话或人接手"),
		},
	}
}

// composerTips are the lines the empty composer can show: the plain prompt
// first, then one short tip per entry.
func composerTips() []string {
	return []string{
		tr("Ask a follow up", "继续提问"),
		tr("Try /plan for a read-only plan", "试试 /plan 先出方案"),
		tr("Try /grill-me to be interviewed first", "试试 /grill-me 先被追问"),
		tr("Type / to see the commands", "输入 / 查看全部命令"),
	}
}

// composerPlaceholder is the hint the empty composer shows. The first chat
// and any chat without an id get the plain prompt; the others get a tip
// chosen by the chat's id, so it stays the same while the chat is open and
// differs between chats. The composer's accessible name does not follow it:
// the field keeps its Label, so focusing the composer never depends on which
// tip is showing.
func (a *app) composerPlaceholder() string {
	tips := composerTips()
	if a.cur == nil || a.cur.id <= 0 {
		return tips[0]
	}
	return tips[a.cur.id%len(tips)]
}
