// Decoding of the content objects of a fast-decoded transcript message
// (see fastparse.go).
package transcript

import (
	"encoding/json"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/microsoft/agent-framework-go/message"
)

func fastContent(span []byte) (message.Content, bool) {
	s := jscan{b: span}
	if !s.eat('{') {
		return nil, false
	}
	var (
		typ                     string
		text, args, callID, nam string
		informational           bool
		result                  any
		seen                    uint8
	)
	s.space()
	if s.i < len(s.b) && s.b[s.i] == '}' {
		return nil, false
	}
	for {
		key, ok := s.str()
		if !ok || !s.eat(':') {
			return nil, false
		}
		var bit uint8
		switch key {
		case "Type":
			bit = 1
			v, ok := s.str()
			if !ok {
				return nil, false
			}
			typ = v
		case "Text":
			bit = 2
			v, ok := s.str()
			if !ok {
				return nil, false
			}
			text = v
		case "Arguments":
			bit = 4
			v, ok := s.str()
			if !ok {
				return nil, false
			}
			args = v
		case "CallID":
			bit = 8
			v, ok := s.str()
			if !ok {
				return nil, false
			}
			callID = v
		case "Name":
			bit = 16
			v, ok := s.str()
			if !ok {
				return nil, false
			}
			nam = v
		case "InformationalOnly":
			bit = 32
			v, ok := s.bool()
			if !ok {
				return nil, false
			}
			informational = v
		case "Result":
			bit = 64
			v, ok := s.value()
			if !ok {
				return nil, false
			}
			result = v
		default:
			return nil, false
		}
		if seen&bit != 0 {
			return nil, false
		}
		seen |= bit
		s.space()
		if s.i >= len(s.b) {
			return nil, false
		}
		switch s.b[s.i] {
		case ',':
			s.i++
		case '}':
			s.i++
			if s.i != len(s.b) {
				return nil, false
			}
			switch typ {
			case "text":
				if seen&^uint8(1|2) != 0 {
					return nil, false
				}
				return &message.TextContent{Text: text}, true
			case "functionCall":
				if seen&^uint8(1|4|8|16|32) != 0 {
					return nil, false
				}
				return &message.FunctionCallContent{Arguments: args, CallID: callID, Name: nam, InformationalOnly: informational}, true
			case "functionResult":
				if seen&^uint8(1|8|64) != 0 {
					return nil, false
				}
				c := &message.FunctionResultContent{CallID: callID}
				if seen&64 != 0 {
					c.Result = result
				}
				return c, true
			default:
				return nil, false
			}
		default:
			return nil, false
		}
	}
}

// bool reads a JSON true or false.
func (s *jscan) bool() (bool, bool) {
	s.space()
	if s.i+4 <= len(s.b) && string(s.b[s.i:s.i+4]) == "true" {
		s.i += 4
		return true, true
	}
	if s.i+5 <= len(s.b) && string(s.b[s.i:s.i+5]) == "false" {
		s.i += 5
		return false, true
	}
	return false, false
}

// value reads any JSON value: a string is decoded, anything else is decoded
// by encoding/json from its own span.
func (s *jscan) value() (any, bool) {
	s.space()
	if s.i >= len(s.b) {
		return nil, false
	}
	if s.b[s.i] == '"' {
		return s.str()
	}
	start := s.i
	end := start
	switch s.b[start] {
	case '{':
		i, ok := containerEnd(s.b, start, '}')
		if !ok {
			return nil, false
		}
		end = i + 1
	case '[':
		i, ok := containerEnd(s.b, start, ']')
		if !ok {
			return nil, false
		}
		end = i + 1
	default:
		for end < len(s.b) {
			c := s.b[end]
			if c == ',' || c == '}' || c == ']' || c == ' ' || c == '\t' || c == '\n' || c == '\r' {
				break
			}
			end++
		}
		if end == start {
			return nil, false
		}
	}
	var v any
	if err := json.Unmarshal(s.b[start:end], &v); err != nil {
		return nil, false
	}
	s.i = end
	return v, true
}

// str reads a JSON string: without escapes the bytes are used as they are,
// with escapes they are decoded here, and a string this decoder does not
// accept reports false so encoding/json decides it.
func (s *jscan) str() (string, bool) {
	s.space()
	if s.i >= len(s.b) || s.b[s.i] != '"' {
		return "", false
	}
	start := s.i
	for i := start + 1; i < len(s.b); i++ {
		c := s.b[i]
		if c == '"' {
			s.i = i + 1
			return string(s.b[start+1 : i]), true
		}
		if c == '\\' {
			return s.escaped(start)
		}
		if c < 0x20 {
			return "", false
		}
	}
	return "", false
}

// escaped reads a JSON string that contains escapes.
func (s *jscan) escaped(start int) (string, bool) {
	b := s.b
	out := make([]byte, 0, 64)
	for i := start + 1; i < len(b); {
		c := b[i]
		if c == '"' {
			s.i = i + 1
			return string(out), true
		}
		if c != '\\' {
			if c < 0x20 {
				return "", false
			}
			out = append(out, c)
			i++
			continue
		}
		i++
		if i >= len(b) {
			return "", false
		}
		switch b[i] {
		case '"', '\\', '/':
			out = append(out, b[i])
			i++
		case 'b':
			out = append(out, '\b')
			i++
		case 'f':
			out = append(out, '\f')
			i++
		case 'n':
			out = append(out, '\n')
			i++
		case 'r':
			out = append(out, '\r')
			i++
		case 't':
			out = append(out, '\t')
			i++
		case 'u':
			r, next, ok := hexRune(b, i+1)
			if !ok {
				return "", false
			}
			i = next
			switch {
			case r >= 0xD800 && r < 0xDC00:
				// A high surrogate pairs with a following low surrogate;
				// alone it becomes U+FFFD, as encoding/json does.
				if i+1 < len(b) && b[i] == '\\' && b[i+1] == 'u' {
					if r2, next2, ok := hexRune(b, i+2); ok && r2 >= 0xDC00 && r2 < 0xE000 {
						out = utf8.AppendRune(out, utf16.DecodeRune(r, r2))
						i = next2
						continue
					}
				}
				out = utf8.AppendRune(out, utf8.RuneError)
			case r >= 0xDC00 && r < 0xE000:
				out = utf8.AppendRune(out, utf8.RuneError)
			default:
				out = utf8.AppendRune(out, r)
			}
		default:
			return "", false
		}
	}
	return "", false
}

// hexRune reads the four hex digits of a \u escape starting at b[i].
func hexRune(b []byte, i int) (rune, int, bool) {
	if i+4 > len(b) {
		return 0, 0, false
	}
	var r rune
	for _, c := range b[i : i+4] {
		r <<= 4
		switch {
		case c >= '0' && c <= '9':
			r |= rune(c - '0')
		case c >= 'a' && c <= 'f':
			r |= rune(c-'a') + 10
		case c >= 'A' && c <= 'F':
			r |= rune(c-'A') + 10
		default:
			return 0, 0, false
		}
	}
	return r, i + 4, true
}
