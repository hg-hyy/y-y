package charset

import (
	"strings"
	"testing"
	"unicode/utf16"
)

// utf16Page builds a UTF-16 page with an optional BOM.
func utf16Page(s string, bigEndian, bom bool) []byte {
	units := utf16.Encode([]rune(s))
	var out []byte
	if bom {
		if bigEndian {
			out = append(out, 0xfe, 0xff)
		} else {
			out = append(out, 0xff, 0xfe)
		}
	}
	for _, u := range units {
		if bigEndian {
			out = append(out, byte(u>>8), byte(u))
		} else {
			out = append(out, byte(u), byte(u>>8))
		}
	}
	return out
}

// TestDecodeUTF16BOMAndHeader covers the UTF-16 corpus: LE/BE with a BOM
// (which wins over a wrong header or meta), without a BOM but declared by the
// header, and the UTF-8 BOM.
func TestDecodeUTF16BOMAndHeader(t *testing.T) {
	text := "调度器 scheduler"
	cases := []struct {
		name string
		body []byte
		ct   string
	}{
		{"le bom no header", utf16Page(text, false, true), "text/html"},
		{"be bom no header", utf16Page(text, true, true), "text/html"},
		{"le bom wrong header", utf16Page(text, false, true), "text/html; charset=gbk"},
		{"be bom wrong header", utf16Page(text, true, true), "text/html; charset=gbk"},
		{"le no bom header", utf16Page(text, false, false), "text/html; charset=utf-16le"},
		{"be no bom header", utf16Page(text, true, false), "text/html; charset=utf-16be"},
		{"generic utf-16 no bom", utf16Page(text, false, false), "text/html; charset=utf-16"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := Decode(tc.body, tc.ct)
			if got != text {
				t.Fatalf("Decode(%s) = %q, want %q", tc.name, got, text)
			}
			if strings.ContainsRune(got, '\x00') {
				t.Fatalf("Decode(%s) kept NUL bytes: %q", tc.name, got)
			}
		})
	}
	utf8BOM := append([]byte{0xef, 0xbb, 0xbf}, []byte(text)...)
	if got := Decode(utf8BOM, "text/html; charset=utf-8"); got != text {
		t.Errorf("UTF-8 BOM not stripped: %q", got)
	}
}

// TestDecodeTruncatedAndMixed keeps truncated UTF-16/GBK input and mixed
// header/meta declarations from panicking or changing the wrong bytes.
func TestDecodeTruncatedAndMixed(t *testing.T) {
	le := append(utf16Page("shutdown", false, true), 0x41)
	if got := Decode(le, "text/html"); got != "shutdown" {
		t.Errorf("truncated UTF-16LE = %q, want shutdown", got)
	}
	be := append(utf16Page("shutdown", true, true), 0x00)
	if got := Decode(be, "text/html"); got != "shutdown" {
		t.Errorf("truncated UTF-16BE = %q, want shutdown", got)
	}
	// A truncated GBK lead byte and a lone byte with a GBK meta must not panic.
	_ = Decode([]byte{0xd6}, "text/html; charset=gbk")
	_ = Decode([]byte("<meta charset=gbk>\xd6"), "")
	// The header charset wins over a conflicting meta: UTF-8 header leaves
	// GBK bytes untouched.
	gbkBody := gbk(t, "中文")
	if got := Decode(gbkBody, "text/html; charset=utf-8"); got != string(gbkBody) {
		t.Errorf("utf-8 header changed GBK bytes: %q", got)
	}
}
