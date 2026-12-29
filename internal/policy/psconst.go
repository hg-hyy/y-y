// Constant folding helpers for dynamic PowerShell invocations: variable
// names, string literals, + concatenation and the code/quote mask they share.
package policy

import "strings"

// psConstString evaluates a constant PowerShell string expression: literals,
// variables that hold a constant, + concatenation and parentheses. It reports
// whether the whole expression folded to one string.
func psConstString(expr string, env map[string]string) (string, bool) {
	expr = strings.TrimSpace(expr)
	for len(expr) >= 2 && expr[0] == '(' && expr[len(expr)-1] == ')' && psWholeParens(expr) {
		expr = strings.TrimSpace(expr[1 : len(expr)-1])
	}
	if expr == "" {
		return "", false
	}
	parts, ok := psSplitPlus(expr)
	if !ok {
		return "", false
	}
	var b strings.Builder
	for _, part := range parts {
		val, ok := psTermValue(part, env)
		if !ok {
			return "", false
		}
		b.WriteString(val)
	}
	return b.String(), true
}

// psSplitPlus splits expr at its top-level + signs, outside quotes and
// brackets. Unbalanced brackets make the expression non-constant.
func psSplitPlus(expr string) ([]string, bool) {
	code := psCodeMask(expr)
	var parts []string
	depth, start := 0, 0
	for i := 0; i < len(expr); i++ {
		if !code[i] {
			if expr[i] == '\'' || expr[i] == '"' {
				i = psSkipString(expr, i) - 1
			}
			continue
		}
		switch expr[i] {
		case '(':
			depth++
		case ')':
			if depth == 0 {
				return nil, false
			}
			depth--
		case '+':
			if depth == 0 {
				parts = append(parts, expr[start:i])
				start = i + 1
			}
		}
	}
	if depth != 0 {
		return nil, false
	}
	return append(parts, expr[start:]), true
}

// psTermValue folds one + term: a quoted string, a constant variable or a
// parenthesized expression.
func psTermValue(term string, env map[string]string) (string, bool) {
	term = strings.TrimSpace(term)
	if term == "" {
		return "", false
	}
	if term[0] == '(' && len(term) >= 2 && term[len(term)-1] == ')' && psWholeParens(term) {
		return psConstString(term[1:len(term)-1], env)
	}
	switch term[0] {
	case '\'':
		if len(term) < 2 || term[len(term)-1] != '\'' || psSkipString(term, 0) != len(term) {
			return "", false
		}
		return strings.ReplaceAll(term[1:len(term)-1], "''", "'"), true
	case '"':
		if len(term) < 2 || term[len(term)-1] != '"' || psSkipString(term, 0) != len(term) {
			return "", false
		}
		return psExpandDoubleQuoted(term[1:len(term)-1], env)
	case '$':
		code := psCodeMask(term)
		name, after, ok := psVarName(term, code, 0)
		if !ok || after != len(term) {
			return "", false
		}
		val, ok := env[name]
		return val, ok
	}
	return "", false
}

// psExpandDoubleQuoted expands backtick escapes and $name/${name}
// references whose values are known constants; any other interpolation makes
// the string non-constant.
func psExpandDoubleQuoted(body string, env map[string]string) (string, bool) {
	code := make([]bool, len(body))
	for i := range code {
		code[i] = true
	}
	var b strings.Builder
	for i := 0; i < len(body); i++ {
		c := body[i]
		if c == '`' && i+1 < len(body) {
			i++
			b.WriteByte(body[i])
			continue
		}
		if c == '$' {
			name, next, ok := psVarName(body, code, i)
			if !ok {
				return "", false
			}
			val, ok := env[name]
			if !ok {
				return "", false
			}
			b.WriteString(val)
			i = next - 1
			continue
		}
		b.WriteByte(c)
	}
	return b.String(), true
}

// psVarName reads a PowerShell variable reference at i ($name or ${name}) and
// returns its lowercased name and the byte offset after it.
func psVarName(text string, code []bool, i int) (name string, next int, ok bool) {
	if i >= len(text) || text[i] != '$' {
		return "", i, false
	}
	j := i + 1
	if j < len(text) && text[j] == '{' {
		end := j + 1
		for end < len(text) && text[end] != '}' {
			if !code[end] {
				return "", i, false
			}
			end++
		}
		if end >= len(text) {
			return "", i, false
		}
		name = strings.ToLower(strings.TrimSpace(text[j+1 : end]))
		if !psIdent(name) {
			return "", i, false
		}
		return name, end + 1, true
	}
	if j >= len(text) || !psIdentStart(text[j]) {
		return "", i, false
	}
	for j < len(text) && psIdentChar(text[j]) {
		j++
	}
	return strings.ToLower(text[i+1 : j]), j, true
}

func psIdentStart(c byte) bool {
	return c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

func psIdentChar(c byte) bool {
	return psIdentStart(c) || c >= '0' && c <= '9'
}

func psIdent(s string) bool {
	if s == "" || !psIdentStart(s[0]) {
		return false
	}
	for i := 1; i < len(s); i++ {
		if !psIdentChar(s[i]) {
			return false
		}
	}
	return true
}

// psSkipSpaces skips spaces and tabs in code positions.
func psSkipSpaces(text string, code []bool, i int) int {
	for i < len(text) && code[i] && (text[i] == ' ' || text[i] == '\t') {
		i++
	}
	return i
}

// psLooksLikePathTarget reports whether a dynamic target is a program or
// script path being invoked, whose name does not hide a cmdlet behind an
// expression. Path invocations are already allowed by the normal rules;
// unresolved bare variables or expressions still need approval.
func psLooksLikePathTarget(expr string) bool {
	r := strings.TrimSpace(expr)
	for len(r) >= 2 && r[0] == '(' && r[len(r)-1] == ')' && psWholeParens(r) {
		r = strings.TrimSpace(r[1 : len(r)-1])
	}
	if strings.ContainsAny(r, `/\`) {
		return true
	}
	lower := strings.ToLower(r)
	for _, ext := range []string{".ps1", ".psm1", ".exe", ".cmd", ".bat", ".com", ".msi", ".dll"} {
		if strings.Contains(lower, ext) {
			return true
		}
	}
	return false
}

// psCommandText spells a resolved command name so that it is still one
// command word: plain when all its bytes are command-name characters, quoted
// otherwise.
func psCommandText(v string) string {
	if v == "" {
		return "''"
	}
	for i := 0; i < len(v); i++ {
		c := v[i]
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.IndexByte("-_./\\:", c) >= 0 {
			continue
		}
		return "'" + strings.ReplaceAll(v, "'", "''") + "'"
	}
	return v
}

// psCodeMask marks the bytes of s that are code rather than quoted string
// content or a comment, keeping the byte offsets of s.
func psCodeMask(s string) []bool {
	code := make([]bool, len(s))
	for i := range code {
		code[i] = true
	}
	quote := byte(0)
	for i := 0; i < len(s); i++ {
		c := s[i]
		if quote != 0 {
			code[i] = false
			if quote == '"' && c == '`' && i+1 < len(s) {
				i++
				code[i] = false
				continue
			}
			if c == quote {
				if quote == '\'' && i+1 < len(s) && s[i+1] == '\'' {
					i++
					code[i] = false
					continue
				}
				quote = 0
			}
			continue
		}
		switch c {
		case '\'', '"':
			quote = c
			code[i] = false
		case '#':
			if i == 0 || psCommentStart(s, i) {
				for ; i < len(s) && s[i] != '\n'; i++ {
					code[i] = false
				}
				if i < len(s) {
					code[i] = true
				}
			}
		}
	}
	return code
}
