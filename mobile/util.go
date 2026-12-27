package main

import (
	"fmt"
	"strings"
)

// clipText shortens s to at most n runes, adding an ellipsis when cut.
func clipText(s string, n int) string {
	s = strings.TrimSpace(s)
	if n <= 0 {
		return ""
	}
	rs := []rune(s)
	if len(rs) <= n {
		return s
	}
	if n == 1 {
		return "…"
	}
	return string(rs[:n-1]) + "…"
}

// firstLine returns the first non-empty line of s.
func firstLine(s string) string {
	for _, ln := range strings.Split(s, "\n") {
		if t := strings.TrimSpace(ln); t != "" {
			return t
		}
	}
	return ""
}

// formatSize renders a byte count in B, KB or MB.
func formatSize(n int64) string {
	switch {
	case n <= 0:
		return ""
	case n < 1024:
		return fmt.Sprintf("%d B", n)
	case n < 1024*1024:
		return fmt.Sprintf("%.1f KB", float64(n)/1024)
	default:
		return fmt.Sprintf("%.1f MB", float64(n)/(1024*1024))
	}
}

// actionLabel turns an artifact event's action into the label the phone shows.
func actionLabel(action string) string {
	switch strings.ToLower(strings.TrimSpace(action)) {
	case "created", "create", "wrote", "write":
		return "新建"
	case "updated", "update":
		return "更新"
	case "edited", "edit", "changed", "modified":
		return "编辑"
	case "deleted", "delete", "removed":
		return "删除"
	}
	return strings.TrimSpace(action)
}
