// Dynamic PowerShell invocations: & $cmd, & ('re'+'move-item'), iex $text run
// a command whose name is built at run time, so literal patterns never see it.
// Constant command names (string literals, concatenation and simple variable
// assignments) are folded into plain commands so the red lines, the dangerous
// tier and the shell write gates judge what would actually run; an invocation
// whose name cannot be folded is reported so the call asks for approval
// instead of running unseen.
package policy

import "strings"

// psDynamicEvent is one assignment, call-operator invocation or
// Invoke-Expression site in a command text. pos and end are byte offsets.
type psDynamicEvent struct {
	pos    int
	end    int
	assign bool
	eval   bool
	name   string
	rhs    string
	expr   string
}

// resolvePSDynamic folds constant PowerShell dynamic invocations in text and
// reports whether one remains whose command name cannot be seen. Wrapped
// commands (powershell -Command ..., bash -c ...) are resolved as well.
func resolvePSDynamic(text string) (string, bool) {
	return resolvePSDynamicDepth(text, 0)
}

func resolvePSDynamicDepth(text string, depth int) (string, bool) {
	unresolved := false
	if depth < 3 {
		var inner strings.Builder
		for _, cmd := range psWrapperCommands(text) {
			resolved, un := resolvePSDynamicDepth(cmd, depth+1)
			unresolved = unresolved || un
			inner.WriteString("; ")
			inner.WriteString(resolved)
		}
		if inner.Len() > 0 {
			text += inner.String()
		}
	}
	for pass := 0; pass < 4; pass++ {
		next, un := psResolveOnce(text)
		unresolved = unresolved || un
		if next == text {
			return text, unresolved
		}
		text = next
	}
	_, un := psResolveOnce(text)
	return text, unresolved || un
}

// psResolveOnce folds one pass over the assignments and dynamic sites of text.
func psResolveOnce(text string) (string, bool) {
	code := psCodeMask(text)
	masked := stripPSQuoted(text)
	events := psDynamicEvents(text, code, masked)
	if len(events) == 0 {
		return text, false
	}
	env := map[string]string{}
	unresolved := false
	var out strings.Builder
	cursor := 0
	for _, ev := range events {
		if ev.pos < cursor {
			continue
		}
		if ev.assign {
			delete(env, ev.name)
			if val, ok := psConstString(ev.rhs, env); ok {
				env[ev.name] = val
			}
			continue
		}
		out.WriteString(text[cursor:ev.pos])
		val, ok := "", false
		if ev.expr != "" {
			val, ok = psConstString(ev.expr, env)
		}
		switch {
		case ok && ev.eval:
			out.WriteString(val)
		case ok:
			out.WriteString(psCommandText(val))
		default:
			out.WriteString(text[ev.pos:ev.end])
			if ev.eval || !psLooksLikePathTarget(ev.expr) {
				unresolved = true
			}
		}
		cursor = ev.end
	}
	out.WriteString(text[cursor:])
	return out.String(), unresolved
}

// psDynamicEvents finds the simple variable assignments, call-operator
// invocations and Invoke-Expression sites of text in source order.
func psDynamicEvents(text string, code []bool, masked string) []psDynamicEvent {
	var events []psDynamicEvent
	for i := 0; i < len(text); i++ {
		if !code[i] {
			continue
		}
		switch text[i] {
		case '$':
			if psAtStatementStart(text, code, i) {
				if ev, ok := psAssignmentAt(text, code, i); ok {
					events = append(events, ev)
				}
			}
		case '&', '.':
			if ev, ok := psInvocationAt(text, code, masked, i); ok {
				events = append(events, ev)
			}
		case 'i', 'I':
			if ev, ok := psIexAt(text, code, masked, i); ok {
				events = append(events, ev)
			}
		}
	}
	return events
}

// psAssignmentAt reads a simple $name = constant assignment starting at i.
func psAssignmentAt(text string, code []bool, i int) (psDynamicEvent, bool) {
	name, after, ok := psVarName(text, code, i)
	if !ok {
		return psDynamicEvent{}, false
	}
	j := psSkipSpaces(text, code, after)
	if j >= len(text) || !code[j] || text[j] != '=' {
		return psDynamicEvent{}, false
	}
	if j+1 < len(text) && text[j+1] == '=' {
		return psDynamicEvent{}, false
	}
	start := psSkipSpaces(text, code, j+1)
	end := psAssignmentEnd(text, code, start)
	return psDynamicEvent{pos: i, end: end, assign: true, name: name, rhs: strings.TrimSpace(text[start:end])}, true
}

// psAssignmentEnd returns the byte offset where an assignment value ends at
// its own bracket depth.
func psAssignmentEnd(text string, code []bool, start int) int {
	depth := 0
	for k := start; k < len(text); k++ {
		if !code[k] {
			if text[k] == '\'' || text[k] == '"' {
				k = psSkipString(text, k) - 1
			}
			continue
		}
		switch text[k] {
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			if depth == 0 {
				return k
			}
			depth--
		case ';', '\n', '\r', '|':
			if depth == 0 {
				return k
			}
		}
	}
	return len(text)
}

// psInvocationAt reads a call-operator invocation (& target or . target) at
// the operator position i. Plain words and script blocks are left alone: only
// expressions and variables can hide a command name.
func psInvocationAt(text string, code []bool, masked string, i int) (psDynamicEvent, bool) {
	if text[i] == '&' {
		if i+1 < len(text) && text[i+1] == '&' {
			return psDynamicEvent{}, false
		}
		if i > 0 && strings.IndexByte("><&", text[i-1]) >= 0 {
			return psDynamicEvent{}, false
		}
	} else if i+1 >= len(text) || (text[i+1] != ' ' && text[i+1] != '\t') {
		return psDynamicEvent{}, false
	}
	if !psAtStatementStart(text, code, i) {
		return psDynamicEvent{}, false
	}
	j := psSkipSpaces(text, code, i+1)
	if j >= len(text) {
		return psDynamicEvent{}, false
	}
	if text[j] != '$' && text[j] != '(' && text[j] != '\'' && text[j] != '"' {
		return psDynamicEvent{}, false
	}
	end, ok := psDynamicExprEnd(text, code, masked, j)
	if !ok || end <= j {
		return psDynamicEvent{}, false
	}
	return psDynamicEvent{pos: i, end: end, expr: text[j:end]}, true
}

// psIexAt reads an Invoke-Expression / iex command at its word start i. Its
// argument is evaluated as command text; without a visible constant argument
// the site stays unresolved so the call asks.
func psIexAt(text string, code []bool, masked string, i int) (psDynamicEvent, bool) {
	if i > 0 {
		if prev := text[i-1]; psIdentChar(prev) || strings.IndexByte("-$.\\.", prev) >= 0 {
			return psDynamicEvent{}, false
		}
	}
	word := ""
	for _, w := range []string{"invoke-expression", "iex"} {
		if len(text)-i >= len(w) && strings.EqualFold(text[i:i+len(w)], w) {
			word = w
			break
		}
	}
	if word == "" || !psAtStatementStart(text, code, i) {
		return psDynamicEvent{}, false
	}
	j := i + len(word)
	if j < len(text) && (psIdentChar(text[j]) || text[j] == '-' || text[j] == '.') {
		return psDynamicEvent{}, false
	}
	k := psSkipSpaces(text, code, j)
	if len(text)-k >= 8 && strings.EqualFold(text[k:k+8], "-command") {
		k = psSkipSpaces(text, code, k+8)
	}
	if k >= len(text) || (text[k] != '$' && text[k] != '(' && text[k] != '\'' && text[k] != '"') {
		return psDynamicEvent{pos: i, end: j, eval: true}, true
	}
	end, ok := psDynamicExprEnd(text, code, masked, k)
	if !ok {
		return psDynamicEvent{pos: i, end: j, eval: true}, true
	}
	return psDynamicEvent{pos: i, end: end, eval: true, expr: text[k:end]}, true
}

// psDynamicExprEnd returns the byte offset right after the expression that
// names a dynamic command: literals, variables and parenthesized expressions
// joined with +. A variable followed directly by a path suffix
// ($dir\script.ps1) stays part of the expression so it reads as a path.
func psDynamicExprEnd(text string, code []bool, masked string, start int) (int, bool) {
	pos := start
	for {
		if pos >= len(text) {
			return pos, true
		}
		if !code[pos] {
			if text[pos] != '\'' && text[pos] != '"' {
				return pos, false
			}
			pos = psSkipString(text, pos)
		} else {
			switch text[pos] {
			case '(':
				closeIdx := psMatch(masked, pos, '(', ')')
				if closeIdx < 0 {
					return pos, false
				}
				pos = closeIdx + 1
			case '$':
				_, after, ok := psVarName(text, code, pos)
				if !ok {
					return pos, false
				}
				pos = after
				for pos < len(text) && code[pos] && psPathByte(text[pos]) {
					pos++
				}
			default:
				return pos, false
			}
		}
		k := psSkipSpaces(text, code, pos)
		if k < len(text) && code[k] && text[k] == '+' {
			k = psSkipSpaces(text, code, k+1)
			if k >= len(text) {
				return k, false
			}
			pos = k
			continue
		}
		return pos, true
	}
}

// psAtStatementStart reports whether index i begins a statement or a command
// position: the start of the text or just after a separator or opening
// bracket. Word characters reject bitwise & in arithmetic and path dots.
func psAtStatementStart(text string, code []bool, i int) bool {
	j := i - 1
	for j >= 0 && code[j] && (text[j] == ' ' || text[j] == '\t') {
		j--
	}
	if j < 0 {
		return true
	}
	return strings.IndexByte(";|\n\r({}=,&", text[j]) >= 0
}

// psWrapperCommands returns the command strings nested in shell wrappers such
// as powershell -Command "...", pwsh -c '...' and bash -c "...".
func psWrapperCommands(text string) []string {
	var out []string
	for _, seg := range shellSegments(text) {
		start := 0
		for start < len(seg) && seg[start].op {
			start++
		}
		if start >= len(seg) || !isShellWrapper(shellBase(seg[start].text)) {
			continue
		}
		for i := start + 1; i < len(seg); i++ {
			if seg[i].op || !shellCommandFlag(seg[i].text) {
				continue
			}
			var parts []string
			for _, t := range seg[i+1:] {
				if !t.op {
					parts = append(parts, t.text)
				}
			}
			if len(parts) > 0 {
				out = append(out, strings.Join(parts, " "))
			}
			break
		}
	}
	return out
}

// psPathByte reports whether c can continue a path suffix after a variable.
func psPathByte(c byte) bool {
	return psIdentChar(c) || strings.IndexByte(".-/\\:", c) >= 0
}
