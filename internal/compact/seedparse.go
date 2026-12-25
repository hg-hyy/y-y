// Parsing helpers for Seed: the seven-section summary, the turns and tool
// calls of the history, the file list and the token-budget trimming.
package compact

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/microsoft/agent-framework-go/agent/compaction"
	"github.com/microsoft/agent-framework-go/message"

	"yy/internal/transcript"
)

// seedSummary is the parts of a [Summary] body the brief uses.
type seedSummary struct {
	goal, constraints string
	progress          string
	open              string
	next              string
	files             string
	body              string
}

// parseSeedSummary splits a [Summary] body into its seven sections; the body
// is kept whole too so a summary without the usual headings still yields a
// goal.
func parseSeedSummary(body string) *seedSummary {
	s := &seedSummary{body: strings.TrimSpace(body)}
	sections := map[string]*strings.Builder{}
	cur := ""
	for _, line := range strings.Split(s.body, "\n") {
		trim := strings.TrimSpace(line)
		if strings.HasPrefix(trim, "#") {
			name := strings.ToLower(strings.TrimSpace(strings.TrimRight(strings.TrimLeft(trim, "#"), ":：")))
			if _, ok := sections[name]; !ok {
				sections[name] = &strings.Builder{}
			}
			cur = name
			continue
		}
		if cur != "" {
			sections[cur].WriteString(line)
			sections[cur].WriteString("\n")
		}
	}
	get := func(name string) string {
		if b := sections[name]; b != nil {
			return strings.TrimSpace(b.String())
		}
		return ""
	}
	s.goal = get("goal")
	s.constraints = get("constraints")
	s.progress = get("progress")
	s.files = get("files")
	s.open = get("open questions")
	s.next = get("next steps")
	return s
}

// inspectSeed finds the newest [Summary] message in items and counts the file
// paths mentioned in tool-call arguments.
func inspectSeed(items []*message.Message) (*seedSummary, map[string]int) {
	var summary *seedSummary
	files := map[string]int{}
	for _, m := range items {
		if m == nil {
			continue
		}
		text := strings.TrimSpace(m.Contents.Text())
		if strings.HasPrefix(text, "[Summary]\n") {
			summary = parseSeedSummary(strings.TrimPrefix(text, "[Summary]\n"))
			continue
		}
		for _, c := range m.Contents {
			fc, ok := c.(*message.FunctionCallContent)
			if !ok || fc == nil {
				continue
			}
			for _, p := range seedToolPaths(fc.Name, fc.Arguments) {
				files[p]++
			}
		}
	}
	return summary, files
}

// seedGoal is the hard-anchor goal text: the summary's Goal and Constraints
// when there is a summary, else the main chat's first real user message
// (context blocks and harness notes stripped) cut to quote runes.
func seedGoal(items []*message.Message, summary *seedSummary, quote int) string {
	if summary != nil {
		var parts []string
		if summary.goal != "" {
			parts = append(parts, "### "+"Goal"+"\n"+summary.goal)
		}
		if summary.constraints != "" && !strings.EqualFold(summary.constraints, "none") {
			parts = append(parts, "### "+"Constraints"+"\n"+summary.constraints)
		}
		if len(parts) > 0 {
			return strings.Join(parts, "\n\n")
		}
		if summary.body != "" {
			return clipRunes(summary.body, quote*4)
		}
	}
	for _, m := range items {
		if m == nil || m.Role != message.RoleUser {
			continue
		}
		text := strings.TrimSpace(stripSeedContext(m.Contents.Text()))
		if text == "" || strings.HasPrefix(text, "[harness]") || strings.HasPrefix(text, "[Summary]") {
			continue
		}
		return clipRunes(text, quote)
	}
	return ""
}

// seedDone is the summary's progress, open questions, next steps and files,
// or "" when the main chat has no summary yet.
func seedDone(summary *seedSummary) string {
	if summary == nil {
		return ""
	}
	var parts []string
	add := func(title, body string) {
		if body = strings.TrimSpace(body); body != "" && !strings.EqualFold(body, "none") {
			parts = append(parts, "### "+title+"\n"+body)
		}
	}
	add("Progress", summary.progress)
	add("Still open", summary.open)
	add("Next", summary.next)
	add("Files", summary.files)
	return strings.Join(parts, "\n\n")
}

// seedRecentTurns walks the history's groups and returns its turns, oldest
// first: user text (context block and harness notes stripped), assistant
// text and one line per tool call. Tool results are dropped.
func seedRecentTurns(items []*message.Message, quote int) []seedTurn {
	index := compaction.CreateMessageIndex(items, tokenCounter{})
	var turns []seedTurn
	for _, g := range index.Groups {
		switch g.Kind {
		case compaction.GroupKindUser:
			if len(g.Messages) == 0 || g.Messages[0] == nil {
				continue
			}
			text := strings.TrimSpace(stripSeedContext(g.Messages[0].Contents.Text()))
			if text == "" || strings.HasPrefix(text, "[harness]") || strings.HasPrefix(text, "[Summary]") {
				continue
			}
			turns = append(turns, seedTurn{user: clipRunes(text, quote)})
		case compaction.GroupKindAssistantText:
			if len(turns) == 0 || len(g.Messages) == 0 || g.Messages[0] == nil {
				continue
			}
			text := strings.TrimSpace(g.Messages[0].Contents.Text())
			if text == "" {
				continue
			}
			t := &turns[len(turns)-1]
			if t.assistant != "" {
				t.assistant += " "
			}
			t.assistant += clipRunes(text, quote)
		case compaction.GroupKindToolCall:
			if len(turns) == 0 {
				continue
			}
			t := &turns[len(turns)-1]
			for _, m := range g.Messages {
				if m == nil {
					continue
				}
				for _, c := range m.Contents {
					fc, ok := c.(*message.FunctionCallContent)
					if !ok || fc == nil {
						continue
					}
					t.tools = append(t.tools, seedToolLine(fc.Name, fc.Arguments))
				}
			}
		}
	}
	return turns
}

// renderSeedTurn writes one turn as two or three short lines.
func renderSeedTurn(t seedTurn) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s：%s", "User", t.user)
	if t.assistant != "" {
		fmt.Fprintf(&b, "\n%s：%s", "Assistant", t.assistant)
	}
	if len(t.tools) > 0 {
		fmt.Fprintf(&b, "\n%s：%s", "Tools", strings.Join(t.tools, "；"))
	}
	return b.String()
}

// seedToolLine is the one-line form of a tool call: the tool name and its
// most telling argument (a path, a command, a pattern), at most 80 runes.
func seedToolLine(name, args string) string {
	var m map[string]any
	_ = json.Unmarshal([]byte(args), &m)
	pick := func(key string) string {
		s, _ := m[key].(string)
		return strings.TrimSpace(s)
	}
	detail := ""
	switch name {
	case "read_file", "write_file", "edit_file":
		detail = pick("path")
	case "bash":
		detail = pick("command")
	case "rg":
		detail = pick("pattern")
		if p := pick("path"); p != "" {
			detail = strings.TrimSpace(detail + " " + p)
		}
	}
	if detail == "" {
		detail = strings.TrimSpace(args)
	}
	detail = oneLineRunes(detail)
	if detail == "" {
		return name
	}
	return name + " " + detail
}

// seedToolPaths lists the file paths a tool call touched, for the file list.
func seedToolPaths(name, args string) []string {
	switch name {
	case "read_file", "write_file", "edit_file", "rg":
	default:
		return nil
	}
	var m map[string]any
	if json.Unmarshal([]byte(args), &m) != nil {
		return nil
	}
	p, _ := m["path"].(string)
	p = strings.TrimSpace(p)
	if p == "" || p == "." {
		return nil
	}
	return []string{p}
}

// seedFileLines renders the most-touched paths as list lines within quota.
func seedFileLines(files map[string]int, maxFiles, quota int) []string {
	if len(files) == 0 {
		return nil
	}
	type entry struct {
		path  string
		count int
	}
	list := make([]entry, 0, len(files))
	for p, n := range files {
		list = append(list, entry{p, n})
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].count != list[j].count {
			return list[i].count > list[j].count
		}
		return list[i].path < list[j].path
	})
	var out []string
	used := 0
	for _, e := range list {
		if len(out) >= maxFiles {
			break
		}
		line := fmt.Sprintf("- %s (×%d)", e.path, e.count)
		if e.count == 1 {
			line = fmt.Sprintf("- %s", e.path)
		}
		t := tokenLen(line)
		if used+t > quota {
			break
		}
		out = append(out, line)
		used += t
	}
	return out
}

// stripSeedContext removes leading <context>...</context> blocks the app puts
// in front of a chat's first prompt.
func stripSeedContext(text string) string {
	s := strings.TrimSpace(text)
	for strings.HasPrefix(s, "<context>") {
		i := strings.Index(s, "</context>")
		if i < 0 {
			break
		}
		s = strings.TrimSpace(s[i+len("</context>"):])
	}
	return s
}

// tokenLen estimates the tokens of a text the same way the transcript does.
func tokenLen(s string) int { return int(transcript.EstimateTextTokens(s)) }

// clipRunes cuts text to at most max runes, marking the cut.
func clipRunes(s string, max int) string {
	if max <= 0 || utf8.RuneCountInString(s) <= max {
		return s
	}
	r := []rune(s)
	return strings.TrimSpace(string(r[:max])) + "…"
}

// oneLineRunes folds whitespace runs into single spaces and cuts to 80 runes.
func oneLineRunes(s string) string {
	fields := strings.Fields(s)
	return clipRunes(strings.Join(fields, " "), 80)
}

// trimTextToTokens takes the longest prefix of text whose token estimate fits
// max tokens, ending with an ellipsis. It is used for the hard-anchor goal and
// for the newest turn when it alone overflows.
func trimTextToTokens(text string, max int) string {
	if max <= 0 {
		return ""
	}
	if tokenLen(text) <= max {
		return text
	}
	const ellipsis = "…"
	room := max - tokenLen(ellipsis)
	if room <= 0 {
		return ellipsis
	}
	r := []rune(text)
	lo, hi := 0, len(r)
	for lo < hi {
		mid := (lo + hi + 1) / 2
		if tokenLen(string(r[:mid])) <= room {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	return strings.TrimSpace(string(r[:lo])) + ellipsis
}

// trimLinesToTokens keeps the leading lines of text while they fit max
// tokens, marking the cut when a later line was dropped.
func trimLinesToTokens(text string, max int) string {
	if tokenLen(text) <= max {
		return text
	}
	lines := strings.Split(text, "\n")
	var kept []string
	for i, line := range lines {
		candidate := strings.Join(append(append([]string(nil), kept...), line), "\n")
		if tokenLen(candidate) > max {
			if i == 0 {
				return trimTextToTokens(text, max)
			}
			break
		}
		kept = append(kept, line)
	}
	if len(kept) == 0 {
		return trimTextToTokens(text, max)
	}
	return strings.Join(kept, "\n") + "\n…"
}
