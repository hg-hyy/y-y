package charset

import (
	"bytes"
	"math/rand"
	"testing"
	"unicode/utf8"

	"golang.org/x/text/encoding/simplifiedchinese"
)

// TestGB18030MatchesXText checks the table-free encoder against x/text's
// GB18030 encoder on every rune and on the malformed and edge inputs a file
// write can carry.
func TestGB18030MatchesXText(t *testing.T) {
	enc := simplifiedchinese.GB18030.NewEncoder()
	check := func(name, s string) {
		t.Helper()
		want, err := enc.Bytes([]byte(s))
		if err != nil {
			t.Fatalf("%s: x/text encode %q: %v", name, s, err)
		}
		got := GB18030Encode(s)
		if !bytes.Equal(got, want) {
			t.Fatalf("%s: encode %q = % x, want % x", name, s, got, want)
		}
	}
	for r := rune(0); r <= utf8.MaxRune; r++ {
		if r >= 0xD800 && r <= 0xDFFF {
			continue
		}
		check("rune", string(r))
	}
	for _, s := range []string{
		"", "hello", "中文，标点。€", "\u0080\u00a3\u00a5", "abc\xffdef", "\xc3", "中\x80文",
		"\uE000\uF8FF", "\U00020000\U0002A6D6", "\U0010FFFF", "\uFFFD", "a\uFFFD中",
	} {
		check("edge", s)
	}
}

// TestGB18030DecodeMatchesXText checks the decoder against x/text's on every
// two-byte pair, every four-byte combination, truncations and random noise.
func TestGB18030DecodeMatchesXText(t *testing.T) {
	dec := simplifiedchinese.GB18030.NewDecoder()
	check := func(b []byte) {
		t.Helper()
		want, err := dec.Bytes(b)
		if err != nil {
			t.Fatalf("x/text decode % x: %v", b, err)
		}
		got, err := GB18030Decode(b)
		if err != nil {
			t.Fatalf("decode % x: %v", b, err)
		}
		if !bytes.Equal(got, want) {
			t.Fatalf("decode % x = % x, want % x", b, got, want)
		}
	}
	for b := 0; b < 256; b++ {
		check([]byte{byte(b)})
	}
	for b1 := 0x81; b1 <= 0xFE; b1++ {
		for b2 := 0; b2 < 256; b2++ {
			check([]byte{byte(b1), byte(b2)})
		}
	}
	var all []byte
	for b1 := 0x81; b1 <= 0xFE; b1++ {
		for b2 := 0x30; b2 <= 0x39; b2++ {
			for b3 := 0x81; b3 <= 0xFE; b3++ {
				for b4 := 0x30; b4 <= 0x39; b4++ {
					all = append(all, byte(b1), byte(b2), byte(b3), byte(b4))
				}
			}
		}
	}
	check(all)
	for _, p := range [][]byte{
		{0x81}, {0x81, 0x30}, {0x81, 0x30, 0x81}, {0x81, 0x30, 0x81, 0x30},
		{0x81, 0x30, 0x80, 0x30}, {0x81, 0x30, 0x81, 0x2F}, {0x81, 0x30, 0xFF, 0x30},
		{0xFE, 0xFE, 0xFE, 0xFE}, {0xFF}, {0x80}, {0x81, 0x7F}, {0x81, 0xFF},
		{0x81, 0x30, 0x81, 0x30, 0x81}, {0x90, 0x30, 0x81, 0x30}, {0xE3, 0x32, 0x9A, 0x35},
	} {
		check(p)
	}
	rng := rand.New(rand.NewSource(1))
	for n := 0; n < 20000; n++ {
		b := make([]byte, rng.Intn(9))
		rng.Read(b)
		check(b)
	}
}
