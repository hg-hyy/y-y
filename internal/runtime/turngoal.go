package runtime

import "strings"

// turnGoal is the goal line a turn_start journal event carries: the first
// line of the user's prompt, trimmed to 200 runes. A leading <context> block
// the app puts in front of the prompt is skipped, so the goal names what the
// person asked rather than the injected context.
func turnGoal(prompt string) string {
	line := strings.TrimSpace(prompt)
	for strings.HasPrefix(line, "<context>") {
		i := strings.Index(line, "</context>")
		if i < 0 {
			break
		}
		line = strings.TrimSpace(line[i+len("</context>"):])
	}
	if i := strings.IndexByte(line, '\n'); i >= 0 {
		line = strings.TrimSpace(line[:i])
	}
	if r := []rune(line); len(r) > 200 {
		line = string(r[:200]) + "…"
	}
	return line
}
