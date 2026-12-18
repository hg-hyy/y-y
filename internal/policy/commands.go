package policy

import "strings"

// CommandSegments returns the simple commands a shell command tool call
// runs, each as one normalized line ("curl -s https://x"), including the
// commands nested in a shell wrapper (powershell -Command, cmd /c, bash -c).
// Command rules match against these lines, first match wins.
func CommandSegments(name, argsJSON string) []string {
	if !IsShellCommandTool(name) {
		return nil
	}
	return shellSegmentTexts(commandText(argsJSON), 0)
}

// shellSegmentTexts walks the simple commands of text and collects their
// words joined by single spaces, plus any nested wrapper command.
func shellSegmentTexts(text string, depth int) []string {
	if depth > maxProgramDepth || strings.TrimSpace(text) == "" {
		return nil
	}
	var out []string
	for _, seg := range shellSegments(text) {
		words := segmentWords(seg)
		if len(words) == 0 {
			continue
		}
		out = append(out, strings.Join(words, " "))
		if inner := wrapperInner(seg); inner != "" {
			out = append(out, shellSegmentTexts(inner, depth+1)...)
		}
	}
	return out
}

// segmentWords lists the non-operator words of one simple command.
func segmentWords(seg []shellToken) []string {
	var words []string
	for _, t := range seg {
		if !t.op {
			words = append(words, t.text)
		}
	}
	return words
}

// wrapperInner returns the command string a shell wrapper runs (-Command,
// /c, -c), or "" when seg is not a wrapper.
func wrapperInner(seg []shellToken) string {
	start := 0
	for start < len(seg) && seg[start].op {
		start++
	}
	if start >= len(seg) || !isShellWrapper(shellBase(seg[start].text)) {
		return ""
	}
	for i := start + 1; i < len(seg); i++ {
		if seg[i].op || !shellCommandFlag(seg[i].text) {
			continue
		}
		words := segmentWords(seg[i+1:])
		return strings.Join(words, " ")
	}
	return ""
}
