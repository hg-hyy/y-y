package charset

import "testing"

// FuzzDecode feeds arbitrary bytes and Content-Type headers through Decode:
// it must never panic, and ASCII input must come back unchanged whatever the
// header says.
func FuzzDecode(f *testing.F) {
	f.Add([]byte("hello"), "text/html")
	f.Add([]byte{0xd6, 0xd0, 0xce, 0xc4}, "text/html; charset=gbk")
	f.Add([]byte("<meta charset=gb2312>中文"), "text/html")
	f.Add([]byte{0xff, 0xfe, 0x41, 0x00}, "text/plain; charset=unknown")
	f.Add([]byte{}, "charset=gb18030")
	f.Fuzz(func(t *testing.T, body []byte, contentType string) {
		out := Decode(body, contentType)
		ascii := true
		for _, b := range body {
			if b >= 0x80 {
				ascii = false
				break
			}
		}
		if ascii && out != string(body) {
			t.Fatalf("Decode(%q, %q) changed ASCII text", body, contentType)
		}
	})
}
