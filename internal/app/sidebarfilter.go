package app

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// sidebarFilterQuery is the text of the sidebar's search box, trimmed: an
// empty query shows every chat.
func (a *app) sidebarFilterQuery() string {
	return strings.TrimSpace(a.chatFilter.Get())
}

// filteringChats reports whether the sidebar is narrowed by the search box.
func (a *app) filteringChats() bool {
	return a.sidebarFilterQuery() != ""
}

// chatTitleMatches reports whether a chat's title holds the query, ignoring
// case; a Chinese query matches as a plain substring. It reads the title
// held in memory, never a transcript on disk.
func chatTitleMatches(c *conversation, low string) bool {
	if c == nil {
		return false
	}
	return strings.Contains(strings.ToLower(c.title.Get()), low)
}

// visibleChats narrows the chats a sidebar list shows to those whose title
// matches the search box. With the box empty the list comes back as it was.
func (a *app) visibleChats(list []*conversation) []*conversation {
	q := strings.ToLower(a.sidebarFilterQuery())
	if q == "" {
		return list
	}
	// The chat a search result opened stays visible even when its title does
	// not hold the query, so the list says which chat the result belongs to.
	loc := a.sideSearchUI().located.Get()
	out := make([]*conversation, 0, len(list))
	for _, c := range list {
		if c != nil && (c.id == loc || chatTitleMatches(c, q)) {
			out = append(out, c)
		}
	}
	return out
}

// visibleProjectChats is a project's chats the sidebar shows: all of them,
// or while filtering only those whose title matches.
func (a *app) visibleProjectChats(proj int) []*conversation {
	return a.visibleChats(a.chatsIn(proj))
}

// projectHasVisibleChats reports whether the sidebar lists any chat of proj:
// the filter visibleProjectChats applies, checked without ordering the chats
// first. The project group's empty state asks this while its list builds the
// ordered chats, so one render orders the project once instead of twice.
func (a *app) projectHasVisibleChats(proj int) bool {
	if proj == 0 {
		return false
	}
	q := strings.ToLower(a.sidebarFilterQuery())
	loc := 0
	if q != "" {
		loc = a.sideSearchUI().located.Get()
	}
	for _, c := range a.convs.Get() {
		if c == nil || c.proj != proj || c.side {
			continue
		}
		if q == "" || c.id == loc || chatTitleMatches(c, q) {
			return true
		}
	}
	return false
}

// visibleProjects is the projects the sidebar lists: all of them, or while
// filtering only those with a chat whose title matches.
func (a *app) visibleProjects(list []*project) []*project {
	if !a.filteringChats() {
		return list
	}
	out := make([]*project, 0, len(list))
	for _, p := range list {
		if len(a.visibleProjectChats(p.id)) > 0 {
			out = append(out, p)
		}
	}
	return out
}

// anyChatMatch reports whether any chat in the sidebar holds the query.
func (a *app) anyChatMatch() bool {
	q := strings.ToLower(a.sidebarFilterQuery())
	if q == "" {
		return true
	}
	for _, c := range a.convs.Get() {
		if c.side {
			continue
		}
		if chatTitleMatches(c, q) {
			return true
		}
	}
	return false
}

// chatFilterBox is the search field above the sidebar's chat lists: what is
// typed narrows the lists in memory and, after a pause, searches the chat
// text on disk (sidebarsearch.go); Escape clears it and leaves the field.
func (a *app) chatFilterBox() {
	field := ui.TextInput(a.chatFilter).
		Placeholder(tr("Search chats", "搜索聊天")).
		OnTextKey(func(k ui.TextKey) bool {
			if k.Key != ui.KeyEscape {
				return false
			}
			a.clearChatFilter()
			return true
		}).
		OnChange(a.sidebarSearchChanged).
		Label(tr("Search chats", "搜索聊天")).
		FocusBind(a.chatFilterFocus, true)
	field.Style(s.Width(s.Fill), s.Height(30), s.Padding(4, 8), s.Radius(8),
		s.Background(bgField), s.BorderWidth(1), s.BorderColor(fgBorder),
		s.FontSize(12), s.TextColor(fgText), s.CaretColor(fgAccent))
}

// clearChatFilter empties the search box, drops the chat-text matches and
// takes the focus out of it.
func (a *app) clearChatFilter() {
	a.chatFilter.Set("")
	a.cancelSidebarSearch()
	a.chatFilterFocus.Set(false)
}
