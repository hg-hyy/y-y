package main

import (
	"bytes"
	"encoding/binary"
	"image"
)

// dibEntry is an icon image as a bitmap with its mask, bottom row first, which
// every shell since Windows 95 reads: the mask says which pixels are clear.
func dibEntry(img *image.RGBA) []byte {
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	var buf bytes.Buffer
	write := func(v any) { _ = binary.Write(&buf, binary.LittleEndian, v) }
	write(uint32(40))        // the header size
	write(int32(w))          // width
	write(int32(h * 2))      // height, of the colors and of the mask
	write(uint16(1))         // planes
	write(uint16(32))        // bits a pixel
	write(uint32(0))         // no compression
	write(uint32(w * h * 4)) // the size of the colors
	write(int32(0))          // x pixels a meter
	write(int32(0))          // y pixels a meter
	write(uint32(0))         // colors in the table
	write(uint32(0))         // colors that matter
	for y := h - 1; y >= 0; y-- {
		for x := 0; x < w; x++ {
			c := img.RGBAAt(x, y)
			buf.Write([]byte{c.B, c.G, c.R, c.A})
		}
	}
	rowBytes := ((w + 31) / 32) * 4
	mask := make([]byte, rowBytes*h)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			if img.RGBAAt(x, y).A == 0 {
				mask[(h-1-y)*rowBytes+x/8] |= 0x80 >> (x % 8)
			}
		}
	}
	buf.Write(mask)
	return buf.Bytes()
}
