package app

import "yy/internal/toolsurface"

// toolNames lists the tools the model gets in this session, in the order
// they are mounted: the basic four when only they are mounted, the read-only
// subset in plan and grill mode, and otherwise the enabled tool surface from
// the group table.
func (a *app) toolNames() []string {
	if a.toolsMinimal() {
		return toolsurface.BasicNames()
	}
	if a.readOnlyOn() {
		names := []string{"read_file", "open_artifact", "calculate", "rg", "search_chats"}
		if a.toolsOn("fetch_url") {
			names = append(names, "fetch_url", "web_search")
		}
		names = append(names, "now", "ask_user")
		if a.toolsOn("memory_read") {
			names = append(names, "memory_read", "memory_search", "memory_list", "worklog_search", "worklog_read")
		}
		return names
	}
	return toolsurface.Enabled(a.surfaceOptions())
}
