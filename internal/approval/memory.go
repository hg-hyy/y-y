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
