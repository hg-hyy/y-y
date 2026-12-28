// Fast decoding of a transcript's message list.
//
// The framework's message types decode their contents through a
// discriminated union that copies every content object and scans it three
// times, which on a long transcript is most of what Open spends after the
// file is read. transcript.json is written with a small, fixed set of shapes
// (text, functionCall and functionResult contents and the plain message
// fields), so those are decoded here directly. Any other shape - another
// content kind, an extra field, a different spelling - is handed to
// encoding/json for that one message, so the result is always the one the
// general decoder gives.
package transcript

import (
	"encoding/json"
	"time"

	"github.com/microsoft/agent-framework-go/message"
)

// fastItems decodes a bare JSON array of messages, reporting false when the
// array holds something fastMessage does not cover; the caller then decodes
// the whole list with encoding/json.
func fastItems(list []byte) ([]*message.Message, bool) {
	s := jscan{b: list}
	if !s.eat('[') {
		return nil, false
	}
	items := make([]*message.Message, 0, 16)
	s.space()
	if s.i < len(s.b) && s.b[s.i] == ']' {
		s.i++
		s.space()
		return items, s.i == len(s.b)
	}
	for {
		s.space()
		start := s.i
		if start >= len(s.b) || s.b[start] != '{' {
			return nil, false
		}
		end, ok := containerEnd(s.b, start, '}')
		if !ok {
			return nil, false
		}
		span := s.b[start : end+1]
		m, ok := fastMessage(span)
		if !ok {
			var decoded *message.Message
			if err := json.Unmarshal(span, &decoded); err != nil || decoded == nil {
				return nil, false
			}
			m = decoded
		}
		items = append(items, m)
		s.i = end + 1
		s.space()
		if s.i >= len(s.b) {
			return nil, false
		}
		switch s.b[s.i] {
		case ',':
			s.i++
		case ']':
			s.i++
			s.space()
			return items, s.i == len(s.b)
		default:
			return nil, false
		}
	}
}

// jscan walks JSON bytes.
type jscan struct {
	b []byte
	i int
}

func (s *jscan) space() {
	for s.i < len(s.b) && (s.b[s.i] == ' ' || s.b[s.i] == '\t' || s.b[s.i] == '\n' || s.b[s.i] == '\r') {
		s.i++
	}
}

// eat skips whitespace and consumes c when it is next.
func (s *jscan) eat(c byte) bool {
	s.space()
	if s.i < len(s.b) && s.b[s.i] == c {
		s.i++
		return true
	}
	return false
}

// containerEnd returns the index of the bracket that closes the object or
// array starting at start, skipping brackets inside strings.
func containerEnd(b []byte, start int, close byte) (int, bool) {
	depth := 0
	inStr, esc := false, false
	for i := start; i < len(b); i++ {
		c := b[i]
		if inStr {
			switch {
			case esc:
				esc = false
			case c == '\\':
				esc = true
			case c == '"':
				inStr = false
			}
			continue
		}
		switch c {
		case '"':
			inStr = true
		case '{', '[':
			depth++
		case '}', ']':
			depth--
			if depth == 0 {
				if c != close {
					return 0, false
				}
				return i, true
			}
			if depth < 0 {
				return 0, false
			}
		}
	}
	return 0, false
}

// fastMessage decodes one message object written with the framework's field
// names. It reports false for any field, value or content kind it does not
// handle, leaving that message to encoding/json.
func fastMessage(span []byte) (*message.Message, bool) {
	s := jscan{b: span}
	if !s.eat('{') {
		return nil, false
	}
	m := &message.Message{}
	var seen uint8
	s.space()
	if s.i < len(s.b) && s.b[s.i] == '}' {
		s.i++
		return m, s.i == len(s.b)
	}
	for {
		key, ok := s.str()
		if !ok || !s.eat(':') {
			return nil, false
		}
		var bit uint8
		switch key {
		case "Contents":
			bit = 1
			cs, ok := s.contents()
			if !ok {
				return nil, false
			}
			m.Contents = cs
		case "Role":
			bit = 2
			v, ok := s.str()
			if !ok {
				return nil, false
			}
			m.Role = message.Role(v)
		case "ID":
			bit = 4
			v, ok := s.str()
			if !ok {
				return nil, false
			}
			m.ID = v
		case "AuthorName":
			bit = 8
			v, ok := s.str()
			if !ok {
				return nil, false
			}
			m.AuthorName = v
		case "Source":
			bit = 16
			src, ok := s.source()
			if !ok {
				return nil, false
			}
			m.Source = src
		case "CreatedAt":
			bit = 32
			v, ok := s.str()
			if !ok {
				return nil, false
			}
			t, err := time.Parse(time.RFC3339Nano, v)
			if err != nil {
				return nil, false
			}
			m.CreatedAt = t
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
			return m, s.i == len(s.b)
		default:
			return nil, false
		}
	}
}

// source decodes a message's Source object.
func (s *jscan) source() (message.Source, bool) {
	var src message.Source
	if !s.eat('{') {
		return src, false
	}
	s.space()
	if s.i < len(s.b) && s.b[s.i] == '}' {
		s.i++
		return src, true
	}
	var seen uint8
	for {
		key, ok := s.str()
		if !ok || !s.eat(':') {
			return src, false
		}
		v, ok := s.str()
		if !ok {
			return src, false
		}
		var bit uint8
		switch key {
		case "ID":
			bit = 1
			src.ID = v
		case "Type":
			bit = 2
			src.Type = message.SourceType(v)
		default:
			return src, false
		}
		if seen&bit != 0 {
			return src, false
		}
		seen |= bit
		s.space()
		if s.i >= len(s.b) {
			return src, false
		}
		switch s.b[s.i] {
		case ',':
			s.i++
		case '}':
			s.i++
			return src, true
		default:
			return src, false
		}
	}
}

// contents decodes a message's Contents array. An element fastContent does
// not cover is decoded through the framework's own content decoder.
func (s *jscan) contents() (message.Contents, bool) {
	if !s.eat('[') {
		return nil, false
	}
	out := message.Contents{}
	s.space()
	if s.i < len(s.b) && s.b[s.i] == ']' {
		s.i++
		return out, true
	}
	for {
		s.space()
		start := s.i
		if start >= len(s.b) || s.b[start] != '{' {
			return nil, false
		}
		end, ok := containerEnd(s.b, start, '}')
		if !ok {
			return nil, false
		}
		span := s.b[start : end+1]
		c, ok := fastContent(span)
		if !ok {
			one := make([]byte, 0, len(span)+2)
			one = append(one, '[')
			one = append(one, span...)
			one = append(one, ']')
			var cs message.Contents
			if err := json.Unmarshal(one, &cs); err != nil || len(cs) != 1 || cs[0] == nil {
				return nil, false
			}
			c = cs[0]
		}
		out = append(out, c)
		s.i = end + 1
		s.space()
		if s.i >= len(s.b) {
			return nil, false
		}
		switch s.b[s.i] {
		case ',':
			s.i++
		case ']':
			s.i++
			return out, true
		default:
			return nil, false
		}
	}
}

// fastContent decodes a text, functionCall or functionResult content object.
