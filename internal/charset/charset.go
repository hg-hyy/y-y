// Package charset decodes web page bytes into UTF-8 using the encoding the
// response names: a BOM first (UTF-16 LE/BE or UTF-8), then the Content-Type
// charset, then a <meta charset> or http-equiv in the first 2 KB, then UTF-8.
// UTF-16, GB2312, GBK and GB18030 are decoded; any other charset is read as
// UTF-8. Truncated multi-byte sequences never panic: an odd UTF-16 byte is
// dropped and undecodable GBK bytes fall back to the raw bytes.
package charset

import (
	"regexp"
	"strings"
	"unicode/utf16"
)

var (
	paramRe    = regexp.MustCompile(`(?i)charset\s*=\s*["']?\s*([a-z0-9_\-]+)`)
	metaRe     = regexp.MustCompile(`(?is)<meta\b[^>]*\bcharset\s*=\s*["']?\s*([a-z0-9_\-]+)`)
	metaHTTPRe = regexp.MustCompile(`(?is)<meta\b[^>]*content\s*=\s*["'][^"']*charset\s*=\s*([a-z0-9_\-]+)`)
)

// Decode turns page bytes into a UTF-8 string.
func Decode(body []byte, contentType string) string {
	if s, ok := decodeBOM(body); ok {
		return s
	}
	cs := ""
	if m := paramRe.FindStringSubmatch(contentType); len(m) == 2 {
		cs = strings.ToLower(m[1])
	}
	if cs == "" {
		head := body
		if len(head) > 2048 {
			head = head[:2048]
		}
		s := string(head)
		if m := metaRe.FindStringSubmatch(s); len(m) == 2 {
			cs = strings.ToLower(m[1])
		} else if m := metaHTTPRe.FindStringSubmatch(s); len(m) == 2 {
			cs = strings.ToLower(m[1])
		}
	}
	switch cs {
	case "utf-16le", "utf-16", "ucs-2", "unicode":
		return decodeUTF16(body, false)
	case "utf-16be":
		return decodeUTF16(body, true)
	case "gbk", "gb2312", "gb-2312", "gb_2312-80", "x-gbk", "gb18030":
		if out, err := GB18030Decode(body); err == nil {
			return string(out)
		}
	}
	return string(body)
}

// decodeBOM decodes a body whose byte-order mark names its encoding. The BOM
// is the strongest signal: it wins even when a misconfigured header or meta
// names GBK or UTF-8.
func decodeBOM(body []byte) (string, bool) {
	switch {
	case len(body) >= 2 && body[0] == 0xff && body[1] == 0xfe:
		return decodeUTF16(body[2:], false), true
	case len(body) >= 2 && body[0] == 0xfe && body[1] == 0xff:
		return decodeUTF16(body[2:], true), true
	case len(body) >= 3 && body[0] == 0xef && body[1] == 0xbb && body[2] == 0xbf:
		return string(body[3:]), true
	}
	return "", false
}

// decodeUTF16 decodes b as UTF-16 in either byte order. A dangling odd byte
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
