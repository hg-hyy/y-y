// Token estimates for a transcript's text and messages.
package transcript

import (
	"math"
	"unicode/utf8"

	"github.com/microsoft/agent-framework-go/message"
)

// EstimateTextTokens estimates how many tokens a piece of text costs: ASCII
// text about four characters to a token, CJK characters about one token
// each. A Chinese sentence is not four times cheaper than an English one,
// so counting every rune as a quarter token would undercount a Chinese chat
// several times over.
func EstimateTextTokens(s string) int64 {
	if s == "" {
		return 0
	}
	// Fast path for ASCII text, which is most of a transcript: count bytes
	// instead of decoding every rune. The result is the same as the loop
	// below, rounded up to a whole token with at least one.
	asciiOnly := true
	for i := 0; i < len(s); i++ {
		if s[i] >= utf8.RuneSelf {
			asciiOnly = false
			break
		}
	}
	if asciiOnly {
		return int64((len(s) + 3) / 4)
	}
	ascii := 0
	tokens := 0.0
	for i := 0; i < len(s); {
		c := s[i]
		if c < utf8.RuneSelf {
			// Count a run of ASCII bytes in one go.
			j := i + 1
			for j < len(s) && s[j] < utf8.RuneSelf {
				j++
			}
			ascii += j - i
			i = j
			continue
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		i += size
		if isCJK(r) {
			if ascii > 0 {
				tokens += float64(ascii) / 4
				ascii = 0
			}
			tokens++
			continue
		}
		ascii++
	}
	if ascii > 0 {
		tokens += float64(ascii) / 4
	}
	if tokens < 1 {
		return 1
	}
	return int64(math.Ceil(tokens))
}

// isCJK reports whether r is a CJK character (Han, kana, Hangul, CJK
// punctuation or fullwidth forms) that costs about one token each.
func isCJK(r rune) bool {
	switch {
	case r >= 0x2E80 && r <= 0x9FFF:
		return true
	case r >= 0xAC00 && r <= 0xD7AF:
		return true
	case r >= 0xF900 && r <= 0xFAFF:
		return true
	case r >= 0xFE30 && r <= 0xFE4F:
		return true
	case r >= 0xFF00 && r <= 0xFFEF:
		return true
	case r >= 0x20000 && r <= 0x2FA1F:
		return true
	}
	return false
}

// EstimateTokens is a rough size for a list of messages: CJK characters count
// about one token each, other text about four characters to a token, plus a
// little per message.
func EstimateTokens(items []*message.Message) int64 { return estimateTokens(items) }

// EstimateTokens is EstimateTokens over the store's current items, kept
// until the items change: a context meter asks on every chat switch and
// streaming update, and rescanning a long transcript's text each time is
// wasted work.
func (s *Store) EstimateTokens() int64 {
	if s == nil {
		return 0
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.loadIfEditedLocked()
	if s.estValid && len(s.estItems) == len(s.Items) {
		same := true
		for i, m := range s.Items {
			if s.estItems[i] != m {
				same = false
				break
			}
		}
		if same {
			return s.estTokens
		}
	}
	n := estimateTokens(s.Items)
	s.estItems = append(s.estItems[:0], s.Items...)
	s.estTokens = n
	s.estValid = true
	return n
}

// estimateTokens is a rough size for the context when the service reported no
// usage: weighted text tokens plus a little per message.
func estimateTokens(items []*message.Message) int64 {
	var tokens int64
	for _, m := range items {
		if m == nil {
			continue
		}
		for _, c := range m.Contents {
			switch v := c.(type) {
			case *message.TextContent:
				if v != nil {
					tokens += EstimateTextTokens(v.Text)
				}
			case *message.FunctionCallContent:
				if v != nil {
					tokens += EstimateTextTokens(v.Name) + EstimateTextTokens(v.Arguments)
				}
			case *message.FunctionResultContent:
				if v != nil {
					if s, ok := v.Result.(string); ok {
						tokens += EstimateTextTokens(s)
					}
				}
			}
		}
		tokens += 4
	}
	if tokens == 0 && len(items) > 0 {
		tokens = 1
	}
	return tokens
}
