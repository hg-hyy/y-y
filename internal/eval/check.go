// Expectation checking for one evaluation case: every broken expectation is
// reported (up to MaxCaseDiffs), and a case's report detail is bounded to
// MaxDetailChars runes.
package eval

import (
	"fmt"
	"sort"
	"strings"
	"unicode/utf8"
)

// MaxCaseDiffs is how many differences Check reports for one case, and
// MaxDetailChars is the most a case's Detail keeps in a report.
const (
	MaxCaseDiffs   = 8
	MaxDetailChars = 4000
)

// Check compares an outcome with the case's expectations and returns whether
// it passed and, when not, every difference it found: up to MaxCaseDiffs
// entries, joined with "; ", with a "…(+N more)" tail when more failed, so one
// run reports all broken expectations instead of only the first.
func Check(c Case, o Outcome) (bool, string) {
	var diffs []string
	total := 0
	add := func(format string, args ...any) {
		total++
		if len(diffs) < MaxCaseDiffs {
			diffs = append(diffs, fmt.Sprintf(format, args...))
		}
	}
	want := c.Expect.Tools
	if len(want) != len(o.Tools) {
		add("tools = %v, want %v", o.Tools, want)
	} else {
		for i := range want {
			if want[i] != o.Tools[i] {
				add("tools = %v, want %v", o.Tools, want)
				break
			}
		}
	}
	joinedResults := strings.Join(o.ToolResults, "\n")
	for _, s := range c.Expect.ToolResultsContain {
		if !strings.Contains(joinedResults, s) {
			add("tool results %q do not contain %q", joinedResults, s)
		}
	}
	for _, s := range c.Expect.FinalContains {
		if !strings.Contains(o.Final, s) {
			add("final answer %q does not contain %q", o.Final, s)
		}
	}
	for _, s := range c.Expect.FinalNotContains {
		if strings.Contains(o.Final, s) {
			add("final answer %q contains %q", o.Final, s)
		}
	}
	if c.Expect.MaxSteps > 0 && o.Steps > c.Expect.MaxSteps {
		add("steps = %d, over the limit %d", o.Steps, c.Expect.MaxSteps)
	}
	if c.Expect.MaxToolCalls > 0 && o.ToolCalls > c.Expect.MaxToolCalls {
		add("tool calls = %d, over the limit %d", o.ToolCalls, c.Expect.MaxToolCalls)
	}
	if c.Expect.Outcome != "" && o.Outcome != c.Expect.Outcome {
		add("outcome = %q, want %q", o.Outcome, c.Expect.Outcome)
	}
	paths := make([]string, 0, len(c.Expect.Files))
	for p := range c.Expect.Files {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	for _, p := range paths {
		if got, wantText := o.Files[p], c.Expect.Files[p]; got != wantText {
			add("file %s = %q, want %q", p, got, wantText)
		}
	}
	for _, name := range c.Expect.Refused {
		if !containsName(o.Refusals, name) {
			add("refusals = %v, want %s refused", o.Refusals, name)
		}
	}
	for _, name := range sortedNames(c.Expect.Approvals) {
		want := c.Expect.Approvals[name]
		if got := o.Approvals[name]; got != want {
			add("approval for %s = %q, want %q", name, got, want)
		}
	}
	for _, name := range c.Expect.RequestToolsPresent {
		if !containsName(o.RequestTools, name) {
			add("request tools %v lack %s", o.RequestTools, name)
		}
	}
	for _, name := range c.Expect.RequestToolsAbsent {
		if containsName(o.RequestTools, name) {
			add("request tools %v must not offer %s", o.RequestTools, name)
		}
	}
	for _, s := range c.Expect.RequestContains {
		if !strings.Contains(o.RequestText, s) {
			add("requests do not contain %q", s)
		}
	}
	for _, s := range c.Expect.RequestNotContains {
		if strings.Contains(o.RequestText, s) {
			add("requests must not contain %q", s)
		}
	}
	for _, s := range c.Expect.TranscriptContains {
		if !strings.Contains(o.Transcript, s) {
			add("transcript does not contain %q", s)
		}
	}
	for _, s := range c.Expect.TranscriptNotContains {
		if strings.Contains(o.Transcript, s) {
			add("transcript must not contain %q", s)
		}
	}
	if total == 0 {
		return true, ""
	}
	detail := strings.Join(diffs, "; ")
	if total > len(diffs) {
		detail += fmt.Sprintf(" …(+%d more)", total-len(diffs))
	}
	return false, detail
}

// containsName reports whether name is in names.
func containsName(names []string, name string) bool {
	for _, n := range names {
		if n == name {
			return true
		}
	}
	return false
}

// sortedNames returns the keys of m sorted, so failures read the same way
// every run.
func sortedNames(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// truncateDetail bounds a case's detail to MaxDetailChars runes, marking the
// cut, so a huge final answer or tool result cannot flood the report.
func truncateDetail(s string) string {
	r := []rune(s)
	if len(r) <= MaxDetailChars {
		return s
	}
	marker := fmt.Sprintf(" …(+%d chars truncated)", len(r)-MaxDetailChars)
	keep := MaxDetailChars - utf8.RuneCountInString(marker)
	if keep < 0 {
		keep = 0
	}
	return string(r[:keep]) + marker
}
