// GB18030 without x/text's tables.
//
// Reading and writing GB18030 files needs the standard's mapping. x/text
// carries 167 KB of encoder tables plus a 47 KB decoder table in one struct, so
// the linker cannot keep the decoder without the encoder. The decoder table
// below (the GB18030 index, 23,845 uint16 values) is embedded once and serves
// both directions: decoding looks a two-byte code up directly, and encoding
// builds its inverse map from it on first use. The four-byte ranges (206
// entries) turn the rest of the BMP into its linear code.

package charset

import (
	_ "embed"
	"encoding/binary"
	"sync"
	"unicode/utf8"
)

//go:embed gb18030_table.bin
var gb18030TableBytes []byte

var (
	gb18030Once       sync.Once
	gb18030TwoByteMap map[rune]uint16
	gb18030TableOnce  sync.Once
	gb18030Values     []uint16
)

// gb18030DecodeTable parses the embedded little-endian uint16 table once.
func gb18030DecodeTable() []uint16 {
	gb18030TableOnce.Do(func() {
		n := len(gb18030TableBytes) / 2
		t := make([]uint16, n)
		for i := range t {
			t[i] = binary.LittleEndian.Uint16(gb18030TableBytes[2*i:])
		}
		gb18030Values = t
	})
	return gb18030Values
}

// gb18030TwoByte maps a rune to its two-byte GBK code, built once from the
// decoder table so it holds exactly the codes the decoder accepts.
func gb18030TwoByte() map[rune]uint16 {
	gb18030Once.Do(func() {
		table := gb18030DecodeTable()
		m := make(map[rune]uint16, 22000)
		for idx, v := range table {
			if v == 0 {
				continue
			}
			b1 := byte(idx/190 + 0x81)
			off := idx % 190
			b2 := byte(off + 0x40)
			if off >= 63 {
				b2 = byte(off + 0x41)
			}
			if _, ok := m[rune(v)]; !ok {
				m[rune(v)] = uint16(b1)<<8 | uint16(b2)
			}
		}
		gb18030TwoByteMap = m
	})
	return gb18030TwoByteMap
}

// GB18030Encode turns UTF-8 text into GB18030, byte for byte what x/text's
// GB18030 encoder produces: ASCII, then the two-byte GBK codes, then the
// four-byte code from the range's delta (or the supplementary plane's linear
// offset). Invalid UTF-8 becomes U+FFFD, as the decoder's replacement.
func GB18030Encode(s string) []byte {
	two := gb18030TwoByte()
	out := make([]byte, 0, len(s))
	for _, r := range s {
		if r < utf8.RuneSelf {
			out = append(out, byte(r))
			continue
		}
		if c, ok := two[r]; ok {
			out = append(out, byte(c>>8), byte(c))
			continue
		}
		p := gb18030Pointer(r)
		out = append(out, byte(p/12600+0x81), byte((p/1260)%10+0x30), byte((p/10)%126+0x81), byte(p%10+0x30))
	}
	return out
}

// GB18030Decode turns GB18030 bytes into UTF-8, byte for byte what x/text's
// GB18030 decoder produces: ASCII, 0x80 as the euro sign, two-byte codes from
// the table, four-byte codes from the ranges, and U+FFFD for malformed
// sequences (which consume one byte, as x/text's do).
func GB18030Decode(data []byte) ([]byte, error) {
	table := gb18030DecodeTable()
	out := make([]byte, 0, len(data))
	for i := 0; i < len(data); {
		c0 := data[i]
		r, size := utf8.RuneError, 1
		switch {
		case c0 < utf8.RuneSelf:
			r = rune(c0)
		case c0 == 0x80:
			r = '€'
		case c0 < 0xFF:
			if i+1 >= len(data) {
				break
			}
			c1 := data[i+1]
			if (0x40 <= c1 && c1 < 0x7F) || (0x80 <= c1 && c1 < 0xFF) {
				off := int(c1 - 0x40)
				if c1 >= 0x80 {
					off--
				}
				idx := int(c0-0x81)*190 + off
				r, size = utf8.RuneError, 2
				if idx < len(table) && table[idx] != 0 {
					r = rune(table[idx])
				}
				break
			}
			if c1 < 0x30 || c1 >= 0x40 || i+3 >= len(data) {
				break
			}
			c2, c3 := data[i+2], data[i+3]
			if c2 < 0x81 || c2 >= 0xFF || c3 < 0x30 || c3 >= 0x3A {
				break
			}
			p := ((rune(c0-0x81)*10+rune(c1-0x30))*126+rune(c2-0x81))*10 + rune(c3-0x30)
			size = 4
			if p < 39420 {
				r = gb18030RangeRune(int(p))
				break
			}
			q := int(p) - 189000
			if q >= 0 && q < 0x100000 {
				r = rune(q + 0x10000)
				break
			}
			size = 1
		}
		out = utf8.AppendRune(out, r)
		i += size
	}
	return out, nil
}

// gb18030RangeRune maps a four-byte pointer below 39420 to its rune: the
// range whose pointer start is at or before p supplies the delta.
func gb18030RangeRune(p int) rune {
	lo, hi := 0, len(gb18030Ranges)
	for lo < hi {
		mid := (lo + hi) / 2
		if int(gb18030Ranges[mid].from-gb18030Ranges[mid].delta) <= p {
			lo = mid + 1
		} else {
			hi = mid
		}
	}
	if lo == 0 {
		return utf8.RuneError
	}
	rg := gb18030Ranges[lo-1]
	return rune(int32(p) + rg.delta)
}

// gb18030Pointer is the four-byte code's linear index for rune r: the
// supplementary planes are linear from 189000, and the BMP is p = r - delta
// for the range holding r.
func gb18030Pointer(r rune) int {
	if r >= 0x10000 {
		return int(r) - 0x10000 + 189000
	}
	lo, hi := 0, len(gb18030Ranges)
	for lo < hi {
		mid := (lo + hi) / 2
		if gb18030Ranges[mid].to < r {
			lo = mid + 1
		} else {
			hi = mid
		}
	}
	if lo < len(gb18030Ranges) && r >= gb18030Ranges[lo].from {
		return int(int32(r) - gb18030Ranges[lo].delta)
	}
	// A rune outside every range (U+FFFD, which the encoder tables do not
	// list) uses the last range, as x/text's binary search does.
	return int(int32(r) - gb18030Ranges[len(gb18030Ranges)-1].delta)
}

// gb18030Ranges are the BMP's four-byte ranges: runes from..to encode to
// pointer r-delta. They come from the GB18030 index as x/text's encoder
// applies it; gb18030_test.go checks every rune against that encoder.
var gb18030Ranges = [...]struct {
	from, to rune
	delta    int32
}{
	{0x0080, 0x00A3, 128},
	{0x00A5, 0x00A6, 129},
	{0x00A9, 0x00AF, 131},
	{0x00B2, 0x00B6, 133},
	{0x00B8, 0x00D6, 134},
	{0x00D8, 0x00DF, 135},
	{0x00E2, 0x00E7, 137},
	{0x00EB, 0x00EB, 140},
	{0x00EE, 0x00F1, 142},
	{0x00F4, 0x00F6, 144},
	{0x00F8, 0x00F8, 145},
	{0x00FB, 0x00FB, 147},
	{0x00FD, 0x0100, 148},
	{0x0102, 0x0112, 149},
	{0x0114, 0x011A, 150},
	{0x011C, 0x012A, 151},
	{0x012C, 0x0143, 152},
	{0x0145, 0x0147, 153},
	{0x0149, 0x014C, 154},
	{0x014E, 0x016A, 155},
	{0x016C, 0x01CD, 156},
	{0x01CF, 0x01CF, 157},
	{0x01D1, 0x01D1, 158},
	{0x01D3, 0x01D3, 159},
	{0x01D5, 0x01D5, 160},
	{0x01D7, 0x01D7, 161},
	{0x01D9, 0x01D9, 162},
	{0x01DB, 0x01DB, 163},
	{0x01DD, 0x01F8, 164},
	{0x01FA, 0x0250, 165},
	{0x0252, 0x0260, 166},
	{0x0262, 0x02C6, 167},
	{0x02C8, 0x02C8, 168},
	{0x02CC, 0x02D8, 171},
	{0x02DA, 0x0390, 172},
	{0x03A2, 0x03A2, 189},
	{0x03AA, 0x03B0, 196},
	{0x03C2, 0x03C2, 213},
	{0x03CA, 0x0400, 220},
	{0x0402, 0x040F, 221},
	{0x0450, 0x0450, 285},
	{0x0452, 0x200F, 286},
	{0x2011, 0x2012, 287},
	{0x2017, 0x2017, 291},
	{0x201A, 0x201B, 293},
	{0x201E, 0x2024, 295},
	{0x2027, 0x202F, 297},
	{0x2031, 0x2031, 298},
	{0x2034, 0x2034, 300},
	{0x2036, 0x203A, 301},
	{0x203C, 0x20AB, 302},
	{0x20AD, 0x2102, 303},
	{0x2104, 0x2104, 304},
	{0x2106, 0x2108, 305},
	{0x210A, 0x2115, 306},
	{0x2117, 0x2120, 307},
	{0x2122, 0x215F, 308},
	{0x216C, 0x216F, 320},
	{0x217A, 0x218F, 330},
	{0x2194, 0x2195, 334},
	{0x219A, 0x2207, 338},
	{0x2209, 0x220E, 339},
	{0x2210, 0x2210, 340},
	{0x2212, 0x2214, 341},
	{0x2216, 0x2219, 342},
	{0x221B, 0x221C, 343},
	{0x2221, 0x2222, 347},
	{0x2224, 0x2224, 348},
	{0x2226, 0x2226, 349},
	{0x222C, 0x222D, 354},
	{0x222F, 0x2233, 355},
	{0x2238, 0x223C, 359},
	{0x223E, 0x2247, 360},
	{0x2249, 0x224B, 361},
	{0x224D, 0x2251, 362},
	{0x2253, 0x225F, 363},
	{0x2262, 0x2263, 365},
	{0x2268, 0x226D, 369},
	{0x2270, 0x2294, 371},
	{0x2296, 0x2298, 372},
	{0x229A, 0x22A4, 373},
	{0x22A6, 0x22BE, 374},
	{0x22C0, 0x2311, 375},
	{0x2313, 0x245F, 376},
	{0x246A, 0x2473, 386},
	{0x249C, 0x24FF, 426},
	{0x254C, 0x254F, 502},
	{0x2574, 0x2580, 538},
	{0x2590, 0x2592, 553},
	{0x2596, 0x259F, 556},
	{0x25A2, 0x25B1, 558},
	{0x25B4, 0x25BB, 560},
	{0x25BE, 0x25C5, 562},
	{0x25C8, 0x25CA, 564},
	{0x25CC, 0x25CD, 565},
	{0x25D0, 0x25E1, 567},
	{0x25E6, 0x2604, 571},
	{0x2607, 0x2608, 573},
	{0x260A, 0x263F, 574},
	{0x2641, 0x2641, 575},
	{0x2643, 0x2E80, 576},
	{0x2E82, 0x2E83, 577},
	{0x2E85, 0x2E87, 578},
	{0x2E89, 0x2E8A, 579},
	{0x2E8D, 0x2E96, 581},
	{0x2E98, 0x2EA6, 582},
	{0x2EA8, 0x2EA9, 583},
	{0x2EAB, 0x2EAD, 584},
	{0x2EAF, 0x2EB2, 585},
	{0x2EB4, 0x2EB5, 586},
	{0x2EB8, 0x2EBA, 588},
	{0x2EBC, 0x2EC9, 589},
	{0x2ECB, 0x2FEF, 590},
	{0x2FFC, 0x2FFF, 602},
	{0x3004, 0x3004, 606},
	{0x3018, 0x301C, 625},
	{0x301F, 0x3020, 627},
	{0x302A, 0x303D, 636},
	{0x303F, 0x3040, 637},
	{0x3094, 0x309A, 720},
	{0x309F, 0x30A0, 724},
	{0x30F7, 0x30FB, 810},
	{0x30FF, 0x3104, 813},
	{0x312A, 0x321F, 850},
	{0x322A, 0x3230, 860},
	{0x3232, 0x32A2, 861},
	{0x32A4, 0x338D, 862},
	{0x3390, 0x339B, 864},
	{0x339F, 0x33A0, 867},
	{0x33A2, 0x33C3, 868},
	{0x33C5, 0x33CD, 869},
	{0x33CF, 0x33D0, 870},
	{0x33D3, 0x33D4, 872},
	{0x33D6, 0x3446, 873},
	{0x3448, 0x3472, 874},
	{0x3474, 0x359D, 875},
	{0x359F, 0x360D, 876},
	{0x360F, 0x3619, 877},
	{0x361B, 0x3917, 878},
	{0x3919, 0x396D, 879},
	{0x396F, 0x39CE, 880},
	{0x39D1, 0x39DE, 882},
	{0x39E0, 0x3A72, 883},
	{0x3A74, 0x3B4D, 884},
	{0x3B4F, 0x3C6D, 885},
	{0x3C6F, 0x3CDF, 886},
	{0x3CE1, 0x4055, 887},
	{0x4057, 0x415E, 888},
	{0x4160, 0x4336, 889},
	{0x4338, 0x43AB, 890},
	{0x43AD, 0x43B0, 891},
	{0x43B2, 0x43DC, 892},
	{0x43DE, 0x44D5, 893},
	{0x44D7, 0x464B, 894},
	{0x464D, 0x4660, 895},
	{0x4662, 0x4722, 896},
	{0x4724, 0x4728, 897},
	{0x472A, 0x477B, 898},
	{0x477D, 0x478C, 899},
	{0x478E, 0x4946, 900},
	{0x4948, 0x4979, 901},
	{0x497B, 0x497C, 902},
	{0x497E, 0x4981, 903},
	{0x4984, 0x4984, 905},
	{0x4987, 0x499A, 907},
	{0x499C, 0x499E, 908},
	{0x49A0, 0x49B5, 909},
	{0x49B8, 0x4C76, 911},
	{0x4C78, 0x4C9E, 912},
	{0x4CA4, 0x4D12, 917},
	{0x4D1A, 0x4DAD, 924},
	{0x4DAF, 0x4DFF, 925},
	{0x9FA6, 0xE76B, 21827},
	{0xE76C, 0xE7C7, 25775},
	{0xE7C8, 0xE7E6, 25866},
	{0xE7E7, 0xE814, 25896},
	{0xE815, 0xE818, 25929},
	{0xE819, 0xE81E, 25932},
	{0xE81F, 0xE826, 25933},
	{0xE827, 0xE82C, 25934},
	{0xE82D, 0xE832, 25936},
	{0xE833, 0xE83B, 25938},
	{0xE83C, 0xE843, 25939},
	{0xE844, 0xE855, 25940},
	{0xE856, 0xE864, 25942},
	{0xE865, 0xF92B, 25943},
	{0xF92D, 0xF978, 25944},
	{0xF97A, 0xF994, 25945},
	{0xF996, 0xF9E6, 25946},
	{0xF9E8, 0xF9F0, 25947},
	{0xF9F2, 0xFA0B, 25948},
	{0xFA10, 0xFA10, 25952},
	{0xFA12, 0xFA12, 25953},
	{0xFA15, 0xFA17, 25955},
	{0xFA19, 0xFA1E, 25956},
	{0xFA22, 0xFA22, 25959},
	{0xFA25, 0xFA26, 25961},
	{0xFA2A, 0xFE2F, 25964},
	{0xFE32, 0xFE32, 25966},
	{0xFE45, 0xFE48, 25984},
	{0xFE53, 0xFE53, 25994},
	{0xFE58, 0xFE58, 25998},
	{0xFE67, 0xFE67, 26012},
	{0xFE6C, 0xFF00, 26016},
	{0xFF5F, 0xFFDF, 26110},
	{0xFFE6, 0xFFFF, 26116},
}
