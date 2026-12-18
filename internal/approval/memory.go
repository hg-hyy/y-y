package approval

import "strings"

// memoryLabel is the one-line call of a memory tool: the tool, its scope
// ("project" when the call left it out) and the note name or query.
func memoryLabel(name string, args map[string]string) string {
	scope := strings.TrimSpace(args["scope"])
	if scope == "" {
		scope = "project"
	}
	switch name {
	case "memory_search":
		if q := oneLine(args["query"], 80); q != "" {
			return "memory_search " + scope + " " + q
		}
		return "memory_search " + scope
	case "memory_list":
		return "memory_list " + scope
	}
	if n := oneLine(args["name"], 60); n != "" {
		return name + " " + scope + " " + n
	}
	return name + " " + scope
}

// memoryDetail is the sentence under a memory call in the approval dialog.
func memoryDetail(args map[string]string) string {
	scope := strings.ToLower(strings.TrimSpace(args["scope"]))
	if scope == "" {
		scope = "project"
	}
	if scope == "global" {
		return "Reads or writes the global long-term memory shared by every project."
	}
	return "Reads or writes the project's long-term memory kept between chats."
}

// worklogLabel is the one-line call of a work-log tool: the task being
// logged, the query being searched or the day being read.
func worklogLabel(name string, args map[string]string) string {
	switch name {
	case "worklog_search":
		if q := oneLine(args["query"], 80); q != "" {
			return "worklog_search " + q
		}
		return "worklog_search"
	case "worklog_read":
		if d := oneLine(args["day"], 40); d != "" {
			return "worklog_read " + d
		}
		return "worklog_read"
	}
	if t := oneLine(args["task"], 80); t != "" {
		return "worklog_write " + t
	}
	return "worklog_write"
}

// worklogDetail is the sentence under a work-log call in the approval dialog.
func worklogDetail(name string) string {
	switch name {
	case "worklog_search", "worklog_read":
		return "Reads the task work log kept between chats; nothing changes."
	}
	return "Appends one short entry to the task work log kept between chats."
}
