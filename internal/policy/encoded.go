// Encoded command expansion: PowerShell's -EncodedCommand and the
// abbreviations it accepts carry base64 UTF-16LE text that raw patterns never
// see, and iex ... FromBase64String decodes the same way from a script block.
// Decode the literal payload so the red lines judge what would actually run.
package policy

import (
	"encoding/base64"
	"regexp"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// encodedFlagRe matches PowerShell's -EncodedCommand flag and the
// abbreviations PowerShell resolves for it (-e, -ec, -en, -enc, -enco...),
// with the base64 payload after a space or a colon. sed -e and bash -e also
// match here; their payloads are not valid base64 of a command and decode to
// text that matches no rule.
var encodedFlagRe = regexp.MustCompile(`(?i)\s-(?:e|ec|en|enc|enco|encod|encode|encoded|encodedcommand)(?::|\s+)(?:"([^"]*)"|'([^']*)'|([^\s;|&]+))`)

// fromBase64Re finds a literal base64 argument passed to .NET's
// FromBase64String, the payload spelling of iex ([Text.Encoding]...).
var fromBase64Re = regexp.MustCompile(`(?i)frombase64string\s*\(\s*['"]([a-z0-9+/=_-]+)['"]\s*\)`)

// decodedPayloads returns the texts encoded by the -EncodedCommand flags and
// FromBase64String literals in text. Malformed or non-base64 payloads yield
// nothing rather than an error.
func decodedPayloads(text string) []string {
	var out []string
	for _, m := range encodedFlagRe.FindAllStringSubmatch(text, -1) {
		payload := ""
		for _, g := range m[1:] {
			if g != "" {
				payload = g
				break
			}
		}
		out = append(out, decodeBase64Texts(payload)...)
	}
	for _, m := range fromBase64Re.FindAllStringSubmatch(text, -1) {
		out = append(out, decodeBase64Texts(m[1])...)
	}
	return out
}

// decodeBase64Texts decodes one base64 payload in the encodings PowerShell
// and .NET use: UTF-16LE with or without a BOM (the -EncodedCommand default),
// UTF-16BE with a BOM, and UTF-8. Every plausible decoding is returned so a
// payload written in the "wrong" spelling is still judged.
func decodeBase64Texts(payload string) []string {
	payload = strings.TrimSpace(payload)
	if payload == "" {
		return nil
	}
	var raw []byte
	for _, enc := range []*base64.Encoding{base64.StdEncoding, base64.RawStdEncoding, base64.URLEncoding, base64.RawURLEncoding} {
		if b, err := enc.DecodeString(payload); err == nil && len(b) > 0 {
			raw = b
			break
		}
	}
	if len(raw) == 0 {
		return nil
	}
	var out []string
	add := func(s string) {
		if s == "" {
			return
		}
		for _, prev := range out {
			if prev == s {
				return
			}
		}
		out = append(out, s)
	}
	if len(raw) >= 2 && raw[0] == 0xff && raw[1] == 0xfe {
		add(decodeUTF16(raw[2:], false))
	}
	if len(raw) >= 2 && raw[0] == 0xfe && raw[1] == 0xff {
		add(decodeUTF16(raw[2:], true))
	}
	if len(raw) >= 2 && len(raw)%2 == 0 && (looksUTF16(raw) || !utf8.Valid(raw)) {
		add(decodeUTF16(raw, false))
	}
	if utf8.Valid(raw) {
		add(string(raw))
	}
	if len(out) == 0 {
		add(string(raw))
	}
	return out
}

// looksUTF16 reports whether b looks like BOM-less UTF-16: every other byte
// is zero for most of the text, as in UTF-16LE ASCII.
func looksUTF16(b []byte) bool {
	if len(b) < 4 || len(b)%2 != 0 {
		return false
	}
	zerosEven, zerosOdd := 0, 0
	pairs := len(b) / 2
	for i := 0; i+1 < len(b); i += 2 {
		if b[i] == 0 {
			zerosEven++
		}
		if b[i+1] == 0 {
			zerosOdd++
		}
	}
	return zerosOdd*3 >= pairs || zerosEven*3 >= pairs
}

// decodeUTF16 decodes b as UTF-16 in either byte order. An odd trailing byte
// is dropped instead of panicking.
func decodeUTF16(b []byte, bigEndian bool) string {
	n := len(b) / 2
	units := make([]uint16, n)
	for i := 0; i < n; i++ {
		hi, lo := b[2*i], b[2*i+1]
		if bigEndian {
			units[i] = uint16(hi)<<8 | uint16(lo)
		} else {
			units[i] = uint16(lo)<<8 | uint16(hi)
		}
	}
	return string(utf16.Decode(units))
}
