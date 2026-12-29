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

// stripANSI removes terminal escape sequences (CSI colors and cursor codes,
// OSC titles and links, and other ESC-prefixed sequences) from s. The phone
// has no terminal to interpret them, so colored tool output would otherwise
// show the escapes as stray boxes. An escape cut off at the end of s (the
// desktop clips long results) is dropped with the rest of its sequence.
func stripANSI(s string) string {
	if !strings.ContainsRune(s, 0x1b) {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); {
		if s[i] != 0x1b {
			b.WriteByte(s[i])
			i++
			continue
		}
		j := i + 1
		if j >= len(s) {
			break
		}
		switch s[j] {
		case '[': // CSI: parameter bytes, intermediate bytes, one final byte
			j++
			for j < len(s) && s[j] >= 0x30 && s[j] <= 0x3f {
				j++
			}
			for j < len(s) && s[j] >= 0x20 && s[j] <= 0x2f {
				j++
			}
			if j < len(s) && s[j] >= 0x40 && s[j] <= 0x7e {
				j++
			}
			i = j
		case ']': // OSC: text up to BEL or ST (ESC \)
			j++
			for j < len(s) {
				if s[j] == 0x07 {
					j++
					break
				}
				if s[j] == 0x1b && j+1 < len(s) && s[j+1] == '\\' {
					j += 2
					break
				}
				j++
			}
			i = j
		default: // other escapes: optional intermediates and one final byte
			j++
			for j < len(s) && s[j] >= 0x20 && s[j] <= 0x2f {
				j++
			}
			if j < len(s) {
				j++
			}
			i = j
		}
	}
	return b.String()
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
