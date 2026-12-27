package charset

import (
	"strings"
	"testing"
)

// declaresUTF16 reports whether a Content-Type names a UTF-16 encoding: the
// one case where ASCII bytes are legitimately read as UTF-16 code units.
func declaresUTF16(contentType string) bool {
	cs := strings.ToLower(contentType)
	return strings.Contains(cs, "utf-16") || strings.Contains(cs, "ucs-2") || strings.Contains(cs, "unicode")
}

// FuzzDecode feeds arbitrary bytes and Content-Type headers through Decode:
// it must never panic, and ASCII input must come back unchanged unless the
// header declares UTF-16 (or a BOM, which is not ASCII, names it).
func FuzzDecode(f *testing.F) {
	f.Add([]byte("hello"), "text/html")
	f.Add([]byte{0xd6, 0xd0, 0xce, 0xc4}, "text/html; charset=gbk")
	f.Add([]byte("<meta charset=gb2312>中文"), "text/html")
	f.Add([]byte{0xff, 0xfe, 0x41, 0x00}, "text/plain; charset=unknown")
	f.Add([]byte{}, "charset=gb18030")
	// P2 bypass corpus seeds: UTF-16 LE/BE with BOM, BOM-less UTF-16 declared
	// by the header, truncated UTF-16 and truncated GBK.
	f.Add([]byte{0xff, 0xfe, 'h', 0, 'i', 0}, "text/html")
	f.Add([]byte{0xfe, 0xff, 0, 'h', 0, 'i'}, "text/html")
	f.Add([]byte("hi"), "text/html; charset=utf-16le")
	f.Add([]byte{0xff, 0xfe, 'a'}, "text/html")
	f.Add([]byte{0xd6}, "text/html; charset=gbk")
	f.Add([]byte{0, 'h', 0, 'i'}, "text/html; charset=utf-16be")
	f.Fuzz(func(t *testing.T, body []byte, contentType string) {
		out := Decode(body, contentType)
		ascii := true
		for _, b := range body {
			if b >= 0x80 {
				ascii = false
				break
			}
		}
		if ascii && !declaresUTF16(contentType) && out != string(body) {
			t.Fatalf("Decode(%q, %q) changed ASCII text", body, contentType)
		}
	})
}
