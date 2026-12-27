// Moving between chats from the keyboard: the previous and next chat in
// the order of the sidebar, and locating the chat on show.
package app

// chatOrder is every open chat in the order the sidebar lists them: the
// chats outside projects first, then each visible project's chats.
func (a *app) chatOrder() []*conversation {
	chats := a.chats.Peek()
	out := make([]*conversation, 0, len(chats))
	out = append(out, chats...)
	for _, p := range a.visibleProjects(a.projects.Get()) {
		out = append(out, a.chatsIn(p.id)...)
	}
	return out
}

// stepChat opens the chat delta places from the one on show, wrapping at
// the ends.
func (a *app) stepChat(delta int) {
	list := a.chatOrder()
	if len(list) == 0 {
		return
	}
	at := 0
	for i, c := range list {
		if c == a.cur {
			at = i
			break
		}
	}
	next := list[((at+delta)%len(list)+len(list))%len(list)]
	if next != nil && next != a.cur {
		a.openConversation(next)
	}
}

// prevChat opens the chat before the one on show.
func (a *app) prevChat() { a.stepChat(-1) }

// nextChat opens the chat after the one on show.
func (a *app) nextChat() { a.stepChat(1) }

// locateCurrentChat brings the chat on show back into view: the sidebar
// opens if it was hidden, a filter that hides the chat is cleared, and the
// thread scrolls to its latest turn.
func (a *app) locateCurrentChat() {
	if !a.sidebar.Peek() {
		a.sidebar.Set(true)
	}
	if a.chatFilter.Peek() != "" {
		a.chatFilter.Set("")
		a.cancelSidebarSearch()
	}
	turns := a.turns.Peek()
	if len(turns) > 0 {
		a.jumpTo(turns[len(turns)-1])
	}
}
