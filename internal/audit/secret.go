package audit

import (
	"sort"
	"strings"
)

// secretMask is what a hidden credential reads as in plain text places.
const secretMask = "••••••"

// SecretSegment is one run of a string split around credentials: Secret
// marks a run the token patterns matched.
type SecretSegment struct {
	Text   string
	Secret bool
}

// secretRanges returns the byte ranges of s that hold credentials, as
// ordered, merged [start, end) pairs. URL credentials are matched first so
// the user:password part is one range; token matches on the same string
// come after, and overlaps are merged. A token shape that starts inside a
// word (the "sk-" of "task-management") is not a credential.
func secretRanges(s string) [][2]int {
	var rs [][2]int
	for _, m := range urlCredentials.FindAllStringSubmatchIndex(s, -1) {
		// Group 1 is the scheme: mask from after "://" up to the "@".
		if start, end := m[3], m[1]-1; start < end {
			rs = append(rs, [2]int{start, end})
		}
	}
	for _, m := range secretToken.FindAllStringIndex(s, -1) {
		if m[0] > 0 && isWordByte(s[m[0]-1]) {
			continue
		}
		rs = append(rs, [2]int{m[0], m[1]})
	}
	if len(rs) == 0 {
		return nil
	}
	sort.Slice(rs, func(i, j int) bool { return rs[i][0] < rs[j][0] })
	merged := rs[:1]
	for _, r := range rs[1:] {
		last := &merged[len(merged)-1]
		if r[0] <= last[1] {
			if r[1] > last[1] {
				last[1] = r[1]
			}
			continue
		}
		merged = append(merged, r)
	}
	return merged
}

// isWordByte reports whether b can be part of a word before a token shape.
func isWordByte(b byte) bool {
	return b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b >= '0' && b <= '9' || b == '_'
}

// SecretSegments splits s around the credentials the token patterns
// found, so a view can draw each secret run as its own inline block and
// leave the text around it untouched.
func SecretSegments(s string) []SecretSegment {
	rs := secretRanges(s)
	if len(rs) == 0 {
		if s == "" {
			return nil
		}
		return []SecretSegment{{Text: s}}
	}
	out := make([]SecretSegment, 0, len(rs)*2+1)
	pos := 0
	for _, r := range rs {
		if r[0] > pos {
			out = append(out, SecretSegment{Text: s[pos:r[0]]})
		}
		out = append(out, SecretSegment{Text: s[r[0]:r[1]], Secret: true})
		pos = r[1]
	}
	if pos < len(s) {
		out = append(out, SecretSegment{Text: s[pos:]})
	}
	return out
}

// HasSecret reports whether s holds anything the token patterns call a
// credential.
func HasSecret(s string) bool { return len(secretRanges(s)) > 0 }

// MaskSecrets replaces each credential in s with a fixed block of bullets,
// for plain text places that have no room for an inline reveal (a chat
// bubble, a step label, a phone line). reveal leaves s as it is, as the
// eye toggle does. Text without credentials comes back unchanged.
func MaskSecrets(s string, reveal bool) string {
	if reveal {
		return s
	}
	rs := secretRanges(s)
	if len(rs) == 0 {
		return s
	}
	var b strings.Builder
	pos := 0
	for _, r := range rs {
		b.WriteString(s[pos:r[0]])
		b.WriteString(secretMask)
		pos = r[1]
	}
	b.WriteString(s[pos:])
	return b.String()
}
