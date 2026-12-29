// PowerShell recursive pipeline deletes: a recursive listing of a protected
// or unbounded folder fed into a delete or truncate command, directly or
// through ForEach-Object / % / & script blocks, the .ForEach() method or a
// foreach statement, whichever way the delete is wrapped.
package policy

import (
	"regexp"
	"strings"
)

// pipelineDeleteIsIrreversible reports whether text lists an unbounded tree
// recursively and feeds it into a delete or truncate command:
// Get-ChildItem C:\Users\Alice -Recurse | Remove-Item -Force,
// (Get-ChildItem C:\Users\Alice -Recurse).ForEach({ Remove-Item $_ }) and
// foreach ($f in (gci C:\Users\Alice -Recurse)) { ri $f.FullName } delete the
// whole profile without any delete command naming -Recurse.
func pipelineDeleteIsIrreversible(text string) bool {
	return psDeleteIn(text, 0)
}

// psDeleteIn judges text and each script block or parenthesized subexpression
// inside it (`& { gci ... | ri }`, `$(gci ... | ri)`) as commands of their own.
func psDeleteIn(text string, depth int) bool {
	for _, stages := range pipeStages(text) {
		listed := false
		for _, stage := range stages {
			if psStageListsProtected(stage) {
				listed = true
			}
			if listed && psStageDeletes(stage) {
				return true
			}
		}
	}
	if psForEachStatementDeletes(text) || psMethodForEachDeletes(text) {
		return true
	}
	if depth >= 5 {
		return false
	}
	for _, open := range []byte{'{', '('} {
		for _, body := range psGroups(text, open) {
			if strings.TrimSpace(body) != "" && psDeleteIn(body, depth+1) {
				return true
			}
		}
	}
	return false
}

// psStageListsProtected reports whether one pipeline stage runs a recursive
// listing of a protected folder, directly or wrapped in parentheses or a
// subexpression.
func psStageListsProtected(stage string) bool {
	s := strings.TrimSpace(stage)
	for {
		t := strings.TrimLeft(s, "$@")
		t = strings.TrimSpace(t)
		if !psWholeParens(t) {
			return psContainsProtectedListing(s)
		}
		s = strings.TrimSpace(t[1 : len(t)-1])
	}
}

// psContainsProtectedListing reports whether s contains a listing command
// (Get-ChildItem, gci, dir, ls, Get-Item, gi) with -Recurse aimed at a
// protected or unbounded folder at a command position.
func psContainsProtectedListing(s string) bool {
	for i := 0; i < len(s); {
		c := s[i]
		if c == '\'' || c == '"' {
			i = psSkipString(s, i)
			continue
		}
		if isPSDelim(c) {
			i++
			continue
		}
		start := i
		for i < len(s) && !isPSDelim(s[i]) {
			i++
		}
		if !psAtCommandStart(s, start) {
			continue
		}
		base := shellBase(strings.TrimLeft(s[start:i], "$@"))
		if !listRecurseWords[base] {
			continue
		}
		rec, targets := parsePSRemove(strings.TrimSpace(psListingArgs(s, i)))
		if !rec {
			continue
		}
		for _, token := range targets {
			if protectedDataTarget(token) || isWholeDirTarget(token) {
				return true
			}
		}
	}
	return false
}

// psListingArgs returns the text after a listing command up to the next
// pipeline or statement boundary at its own parenthesis depth.
func psListingArgs(s string, i int) string {
	depth := 0
	for j := i; j < len(s); j++ {
		c := s[j]
		if c == '\'' || c == '"' {
			j = psSkipString(s, j) - 1
			continue
		}
		switch c {
		case '(':
			depth++
		case ')':
			if depth == 0 {
				return s[i:j]
			}
			depth--
		case '|', ';', '\n', '\r', '}':
			if depth == 0 {
				return s[i:j]
			}
		case '&':
			if depth == 0 && j+1 < len(s) && s[j+1] == '&' {
				return s[i:j]
			}
		}
	}
	return s[i:]
}

// psStageDeletes reports whether one pipeline stage deletes or truncates the
// items it receives: a delete program, Clear-Content, or a script block run
// per pipeline item by ForEach-Object / % / foreach / the call operator &.
func psStageDeletes(stage string) bool {
	s := strings.TrimSpace(stage)
	for psWholeParens(s) {
		s = strings.TrimSpace(s[1 : len(s)-1])
	}
	clean := strings.TrimSpace(stripPSQuoted(s))
	if clean == "" {
		return false
	}
	words := strings.Fields(clean)
	base := shellBase(strings.TrimLeft(words[0], "$@"))
	switch {
	case deletePrograms[base] || base == "clear-content":
		return true
	case base == "&" || forEachWords[base]:
		blocks := psGroups(s, '{')
		if len(blocks) > 0 {
			for _, body := range blocks {
				if psContainsDelete(body) {
					return true
				}
			}
			return false
		}
		if base == "&" {
			return psStageDeletes(strings.TrimSpace(clean[strings.Index(clean, "&")+1:]))
		}
	}
	return false
}

var psAnyDeleteRe = regexp.MustCompile(`(?i)\b(?:remove-item|clear-content|rmdir|unlink|erase|shred|del|rd|ri|rm)\b`)

var psForeachWord = regexp.MustCompile(`(?i)\bforeach\b`)
var psInWord = regexp.MustCompile(`(?i)\bin\b`)
var psMethodForEachRe = regexp.MustCompile(`(?i)\.\s*foreach\s*\(`)

// psContainsDelete reports whether s runs a delete or truncate command at any
// nesting of statements or blocks, ignoring quoted text and comments.
func psContainsDelete(s string) bool {
	clean := stripPSQuoted(s)
	for _, loc := range psAnyDeleteRe.FindAllStringIndex(clean, -1) {
		if loc[0] == 0 {
			return true
		}
		if prev := clean[loc[0]-1]; !isWordByte(prev) && prev != '-' && prev != '.' && prev != '$' && prev != ':' {
			return true
		}
	}
	return false
}

// psForEachStatementDeletes reports whether a PowerShell foreach statement
// iterates over a recursive listing of a protected folder and deletes in its
// body: foreach ($f in (Get-ChildItem C:\Users\Alice -Recurse)) { ... }.
func psForEachStatementDeletes(s string) bool {
	clean := stripPSQuoted(s)
	for _, loc := range psForeachWord.FindAllStringIndex(clean, -1) {
		if loc[0] > 0 {
			if prev := clean[loc[0]-1]; isWordByte(prev) || prev == '.' || prev == '-' {
				continue
			}
		}
		i := loc[1]
		if i < len(clean) && clean[i] == '-' {
			continue // ForEach-Object
		}
		for i < len(clean) && (clean[i] == ' ' || clean[i] == '\t') {
			i++
		}
		if i >= len(clean) || clean[i] != '(' {
			continue
		}
		closeIdx := psMatch(clean, i, '(', ')')
		if closeIdx < 0 {
			continue
		}
		inLoc := psInWord.FindStringIndex(clean[i+1 : closeIdx])
		if inLoc == nil || !psStageListsProtected(s[i+1+inLoc[1]:closeIdx]) {
			continue
		}
		j := closeIdx + 1
		for j < len(clean) && strings.ContainsRune(" \t\r\n", rune(clean[j])) {
			j++
		}
		if j >= len(clean) || clean[j] != '{' {
			continue
		}
		end := psMatch(clean, j, '{', '}')
		if end < 0 {
			continue
		}
		if psContainsDelete(s[j+1 : end]) {
			return true
		}
	}
	return false
}

// psMethodForEachDeletes reports whether a method call runs a delete over the
// items of a recursive listing of a protected folder:
// (Get-ChildItem C:\Users\Alice -Recurse).ForEach({ Remove-Item $_ }).
func psMethodForEachDeletes(s string) bool {
	clean := stripPSQuoted(s)
	for _, loc := range psMethodForEachRe.FindAllStringIndex(clean, -1) {
		openIdx := loc[1] - 1
		j := loc[0] - 1
		for j >= 0 && (clean[j] == ' ' || clean[j] == '\t') {
			j--
		}
		if j < 0 || clean[j] != ')' {
			continue
		}
		recvOpen := psMatchBack(clean, j, '(', ')')
		if recvOpen < 0 || !psStageListsProtected(s[recvOpen+1:j]) {
			continue
		}
		closeIdx := psMatch(clean, openIdx, '(', ')')
		if closeIdx >= 0 && psContainsDelete(s[openIdx+1:closeIdx]) {
			return true
		}
	}
	return false
}

// stripPSQuoted blanks the content of quoted strings and comments while
// keeping every other byte at the same index, so structure and offsets stay
// valid and s can be sliced by them.
func stripPSQuoted(s string) string {
	out := []byte(s)
	quote := byte(0)
	blank := func(i int) {
		if s[i] == '\n' {
			out[i] = '\n'
		} else {
			out[i] = ' '
		}
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if quote != 0 {
			blank(i)
			if quote == '"' && c == '`' && i+1 < len(s) {
				i++
				blank(i)
				continue
			}
			if c == quote {
				if quote == '\'' && i+1 < len(s) && s[i+1] == '\'' {
					i++
					blank(i)
					continue
				}
				quote = 0
			}
			continue
		}
		switch c {
		case '\'', '"':
			quote = c
			out[i] = ' '
		case '#':
			if i == 0 || psCommentStart(s, i) {
				for ; i < len(s) && s[i] != '\n'; i++ {
					out[i] = ' '
				}
				if i < len(s) {
					out[i] = '\n'
				}
			}
		}
	}
	return string(out)
}

func psCommentStart(s string, i int) bool {
	for j := i - 1; j >= 0; j-- {
		switch s[j] {
		case ' ', '\t':
		case '\n', ';', '{', '(', '|', '}':
			return true
		default:
			return false
		}
	}
	return true
}

// psSkipString returns the index right after the quoted string starting at i.
func psSkipString(s string, i int) int {
	q := s[i]
	i++
	for i < len(s) {
		if q == '"' && s[i] == '`' && i+1 < len(s) {
			i += 2
			continue
		}
		if s[i] == q {
			if q == '\'' && i+1 < len(s) && s[i+1] == '\'' {
				i += 2
				continue
			}
			return i + 1
		}
		i++
	}
	return i
}

// psGroups returns the inner text of every balanced {...} (open '{') or
// (...) (open '(') group at the top level of s, nested groups included.
func psGroups(s string, open byte) []string {
	closeCh := byte('}')
	if open == '(' {
		closeCh = ')'
	}
	clean := stripPSQuoted(s)
	var out []string
	depth, start := 0, -1
	for i := 0; i < len(clean); i++ {
		switch clean[i] {
		case open:
			if depth == 0 {
				start = i + 1
			}
			depth++
		case closeCh:
			if depth > 0 {
				depth--
				if depth == 0 && start >= 0 {
					out = append(out, s[start:i])
					start = -1
				}
			}
		}
	}
	return out
}

// psMatch returns the index of the close byte matching the open byte at
// openIdx, or -1.
func psMatch(clean string, openIdx int, open, closeCh byte) int {
	depth := 0
	for i := openIdx; i < len(clean); i++ {
		switch clean[i] {
		case open:
			depth++
		case closeCh:
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

// psMatchBack returns the index of the open byte matching the close byte at
// closeIdx, or -1.
func psMatchBack(clean string, closeIdx int, open, closeCh byte) int {
	depth := 0
	for i := closeIdx; i >= 0; i-- {
		switch clean[i] {
		case closeCh:
			depth++
		case open:
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

// psWholeParens reports whether s is one parenthesized group from its first
// '(' to its last ')'.
func psWholeParens(s string) bool {
	return len(s) >= 2 && s[0] == '(' && s[len(s)-1] == ')' &&
		psMatch(stripPSQuoted(s), 0, '(', ')') == len(s)-1
}

// isPSDelim reports whether c ends a word in PowerShell command text.
func isPSDelim(c byte) bool {
	return strings.IndexByte(" \t\n\r(){}[];|&,", c) >= 0
}

// psAtCommandStart reports whether index i in s begins a command word: at the
// start of the text or right after an opening bracket, statement or pipeline
// separator.
func psAtCommandStart(s string, i int) bool {
	j := i - 1
	for j >= 0 && (s[j] == ' ' || s[j] == '\t') {
		j--
	}
	if j < 0 {
		return true
	}
	return strings.IndexByte("({;|&\n\r", s[j]) >= 0
}

// pipeStages splits text into pipelines, each a list of simple-command stage
// strings. Stages end at | (or ||) at top level; a pipeline ends at ; && or
// a newline at top level. Braces, parentheses and quotes keep their text
// together, so a `;` or `|` inside a script block stays part of its stage.
func pipeStages(text string) [][]string {
	var pipelines [][]string
	var stages []string
	start := 0
	endStage := func(end int) {
		if s := strings.TrimSpace(text[start:end]); s != "" {
			stages = append(stages, s)
		}
	}
	endPipe := func(end int) {
		endStage(end)
		if len(stages) > 0 {
			pipelines = append(pipelines, stages)
			stages = nil
		}
	}
	depth := 0
	for i := 0; i < len(text); i++ {
		c := text[i]
		if c == '\'' || c == '"' {
			i = psSkipString(text, i) - 1
			continue
		}
		switch c {
		case '{', '(', '[':
			depth++
		case '}', ')', ']':
			if depth > 0 {
				depth--
			}
		case '|', '&', ';', '\n', '\r':
			if depth > 0 {
				continue
			}
			if c == '|' && !(i+1 < len(text) && text[i+1] == '|') {
				endStage(i)
				start = i + 1
				continue
			}
			if c == '&' && !(i+1 < len(text) && text[i+1] == '&') {
				continue // the call operator stays in its stage
			}
			sep := i
			if i+1 < len(text) && text[i+1] == c {
				i++
			}
			endPipe(sep)
			start = i + 1
		}
	}
	endPipe(len(text))
	return pipelines
}
