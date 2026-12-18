package app

import "yy/internal/desktop"

// toolNames lists the tools the model gets in this session, in the order
// they are mounted: the basic four first, then the optional ones.
func (a *app) toolNames() []string {
	if a.toolsMinimal() {
		return []string{"read_file", "write_file", "edit_file", "bash"}
	}
	if a.readOnlyOn() {
		names := []string{"read_file", "calculate", "rg"}
		if a.cfg.Tools.web() {
			names = append(names, "fetch_url", "web_search")
		}
		names = append(names, "now", "ask_user")
		if a.cfg.Memory.enabled() {
			names = append(names, "memory_read", "memory_search", "memory_list", "worklog_search", "worklog_read")
		}
		return names
	}
	names := []string{"read_file", "write_file", "edit_file", "bash", "calculate", "rg"}
	if a.cfg.Tools.web() {
		names = append(names, "fetch_url", "web_search",
			"browser_open", "browser_snapshot", "browser_screenshot", "browser_click", "browser_type", "browser_eval")
	}
	if desktop.Supported() {
		names = append(names, desktopToolNames()...)
	}
	names = append(names, "run_script")
	if a.cfg.Memory.enabled() {
		names = append(names, "memory_read", "memory_search", "memory_list", "memory_write", "memory_delete",
			"worklog_search", "worklog_read", "worklog_write")
	}
	return append(names, "now", "ssh", "ssh_file", "ask_user", "skill_install", "mcp_add", "research",
		"bash_async", "task_status", "task_stop")
}
