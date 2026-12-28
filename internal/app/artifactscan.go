// Reading the fields an artifact card needs out of a tool call's JSON
// arguments, and the head of a file for its preview.
package app

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
)

// previewReadBytes is how much of an edited file an artifact card reads for
// its preview: the first non-empty lines, each cut to fit the card.
const previewReadBytes = 16 << 10

// readHead reads at most max bytes from the start of path.
func readHead(path string, max int) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	buf := make([]byte, max)
	n, _ := io.ReadFull(f, buf)
	return string(buf[:n])
}

// jsonStringField returns the string value of key in a JSON object,
// skipping every other member without decoding it: a write_file call's
// content or an edit's old text can be large, and a card rebuilt from a
// transcript needs only the path until it is drawn.
func jsonStringField(args, key string) (string, bool) {
	b := []byte(args)
	i := skipJSONSpace(b, 0)
	if i >= len(b) || b[i] != '{' {
		return "", false
	}
	i++
	for {
		i = skipJSONSpace(b, i)
		if i >= len(b) || b[i] != '"' {
			return "", false
		}
		k, end, ok := scanJSONString(b, i)
		if !ok {
			return "", false
		}
		i = skipJSONSpace(b, end)
		if i >= len(b) || b[i] != ':' {
			return "", false
		}
		i = skipJSONSpace(b, i+1)
		if k == key {
			if i >= len(b) || b[i] != '"' {
				return "", false
			}
			s, _, ok := scanJSONString(b, i)
			if !ok {
				return "", false
			}
			return s, true
		}
		j, ok := skipJSONValue(b, i)
		if !ok {
			return "", false
		}
		i = skipJSONSpace(b, j)
		if i >= len(b) {
			return "", false
		}
		if b[i] == ',' {
			i++
			continue
		}
		return "", false
	}
}

// jsonStringFields returns the string values of the named keys of a JSON
// object in one pass, in the order asked for: each wanted value is
// unquoted, every other member is skipped without decoding. A key that is
// missing or not a string reads as "".
func jsonStringFields(args string, keys ...string) []string {
	out := make([]string, len(keys))
	b := []byte(args)
	i := skipJSONSpace(b, 0)
	if i >= len(b) || b[i] != '{' {
		return out
	}
	i++
	for {
		i = skipJSONSpace(b, i)
		if i >= len(b) || b[i] != '"' {
			return out
		}
		k, end, ok := scanJSONString(b, i)
		if !ok {
			return out
		}
		i = skipJSONSpace(b, end)
		if i >= len(b) || b[i] != ':' {
			return out
		}
		i = skipJSONSpace(b, i+1)
		matched := -1
		for n, key := range keys {
			if key == k {
				matched = n
				break
			}
		}
		if matched >= 0 && i < len(b) && b[i] == '"' {
			s, next, ok := scanJSONString(b, i)
			if !ok {
				return out
			}
			out[matched] = s
			i = next
		} else {
			j, ok := skipJSONValue(b, i)
			if !ok {
				return out
			}
			i = j
		}
		i = skipJSONSpace(b, i)
		if i >= len(b) {
			return out
		}
		if b[i] == ',' {
			i++
			continue
		}
		return out
	}
}

// skipJSONSpace advances past JSON whitespace.
func skipJSONSpace(b []byte, i int) int {
	for i < len(b) && (b[i] == ' ' || b[i] == '\t' || b[i] == '\n' || b[i] == '\r') {
		i++
	}
	return i
}

// scanJSONString reads the JSON string starting at b[i], returning its
// decoded value and the index after its closing quote.
func scanJSONString(b []byte, i int) (string, int, bool) {
	if i >= len(b) || b[i] != '"' {
		return "", 0, false
	}
	for j := i + 1; j < len(b); j++ {
		switch b[j] {
		case '\\':
			j++
		case '"':
			s, ok := unquoteJSONString(b[i : j+1])
			if !ok {
				return "", 0, false
			}
			return s, j + 1, true
		}
	}
	return "", 0, false
}

// unquoteJSONString decodes one JSON string, quotes included, without the
// reflection and bookkeeping of encoding/json: tool arguments are mostly
// Windows paths and code full of backslashes, and decoding them is the hot
// part of reading a transcript's calls. A \u escape falls back to the
// standard decoder, which also handles surrogate pairs.
func unquoteJSONString(raw []byte) (string, bool) {
	if len(raw) < 2 || raw[0] != '"' || raw[len(raw)-1] != '"' {
		return "", false
	}
	body := raw[1 : len(raw)-1]
	first := bytes.IndexByte(body, '\\')
	if first < 0 {
		return string(body), true
	}
	out := make([]byte, 0, len(body))
	out = append(out, body[:first]...)
	for i := first; i < len(body); i++ {
		c := body[i]
		if c != '\\' {
			out = append(out, c)
			continue
		}
		i++
		if i >= len(body) {
			return "", false
		}
		switch body[i] {
		case '"', '\\', '/':
			out = append(out, body[i])
		case 'b':
			out = append(out, '\b')
		case 'f':
			out = append(out, '\f')
		case 'n':
			out = append(out, '\n')
		case 'r':
			out = append(out, '\r')
		case 't':
			out = append(out, '\t')
		case 'u':
			var s string
			if err := json.Unmarshal(raw, &s); err != nil {
				return "", false
			}
			return s, true
		default:
			return "", false
		}
	}
	return string(out), true
}

// skipJSONString returns the index after the JSON string starting at b[i]
// without decoding it: skipping a large write_file content costs one scan
// of its bytes, not a decoded copy of the text.
func skipJSONString(b []byte, i int) (int, bool) {
	if i >= len(b) || b[i] != '"' {
		return 0, false
	}
	for i++; i < len(b); i++ {
		switch b[i] {
		case '\\':
			i++
		case '"':
			return i + 1, true
		}
	}
	return 0, false
}

// skipJSONValue returns the index after the JSON value starting at b[i].
func skipJSONValue(b []byte, i int) (int, bool) {
	if i >= len(b) {
		return 0, false
	}
	switch b[i] {
	case '"':
		return skipJSONString(b, i)
	case '{', '[':
		depth := 0
		for ; i < len(b); i++ {
			switch b[i] {
			case '"':
				end, ok := skipJSONString(b, i)
				if !ok {
					return 0, false
				}
				i = end - 1
			case '{', '[':
				depth++
			case '}', ']':
				depth--
				if depth == 0 {
					return i + 1, true
				}
			}
		}
		return 0, false
	default:
		start := i
		for i < len(b) && b[i] != ',' && b[i] != '}' && b[i] != ']' &&
			b[i] != ' ' && b[i] != '\t' && b[i] != '\n' && b[i] != '\r' {
			i++
		}
		return i, i > start
	}
}
