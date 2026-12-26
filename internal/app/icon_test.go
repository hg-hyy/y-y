package app

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

// TestIconAssets checks the icon files yy ships: the master and its rounded
// corners, the executable's ico with every Windows size, and the tray's six
// drawn sizes. Every corner must be transparent, so no shell draws black
// there, and the tray's sizes are the ones the notification area asks for at
// 100–300% scaling, so none of them is resampled into a blur.
func TestIconAssets(t *testing.T) {
	master, err := os.ReadFile(filepath.Join("resources", "icon.png"))
	if err != nil {
		t.Fatal(err)
	}
	if len(master) > 300*1024 {
		t.Errorf("resources/icon.png is %d bytes, want at most 300 KB", len(master))
	}
	checkCorners(t, "resources/icon.png", decodePNG(t, master), 1024)

	ico, err := os.ReadFile(filepath.Join("..", "..", "cmd", "yy", "app.ico"))
	if err != nil {
		t.Fatal(err)
	}
	if len(ico) > 120*1024 {
		t.Errorf("cmd/yy/app.ico is %d bytes, want at most 120 KB", len(ico))
	}
	checkICO(t, ico)

	for _, n := range []int{16, 20, 24, 32, 40, 48} {
		name := filepath.Join("..", "platform", "resources", "tray-"+strconv.Itoa(n)+".png")
		data, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		checkCorners(t, name, decodePNG(t, data), n)
	}
}

// checkICO checks an ico's entries: the ten Windows sizes, bitmaps up to
// 64 pixels and PNGs above, with clear corners in every entry.
func checkICO(t *testing.T, data []byte) {
	t.Helper()
	if len(data) < 6 || binary.LittleEndian.Uint16(data[2:]) != 1 {
		t.Fatal("cmd/yy/app.ico is not an icon file")
	}
	n := int(binary.LittleEndian.Uint16(data[4:]))
	want := []int{16, 20, 24, 32, 40, 48, 64, 96, 128, 256}
	if n != len(want) {
		t.Fatalf("cmd/yy/app.ico has %d entries, want %d (%v)", n, len(want), want)
	}
	for i, w := range want {
		at := 6 + 16*i
		width := int(data[at])
		if width == 0 {
			width = 256
		}
		height := int(data[at+1])
		if height == 0 {
			height = 256
		}
		if width != w || height != w {
			t.Errorf("cmd/yy/app.ico entry %d is %dx%d, want %dx%d", i, width, height, w, w)
			continue
		}
		size := int(binary.LittleEndian.Uint32(data[at+8:]))
		off := int(binary.LittleEndian.Uint32(data[at+12:]))
		body := data[off : off+size]
		isPNG := bytes.HasPrefix(body, []byte("\x89PNG\r\n\x1a\n"))
		if isPNG != (w >= 96) {
			t.Errorf("cmd/yy/app.ico %dpx: png=%v, want %v", w, isPNG, w >= 96)
			continue
		}
		if isPNG {
			checkCorners(t, fmt.Sprintf("cmd/yy/app.ico %dpx", w), decodePNG(t, body), w)
			continue
		}
		checkDIB(t, w, body)
	}
}

// checkDIB checks one 32bpp bitmap entry of an ico: its header, and that its
// four corners are both transparent in alpha and clear in the mask, which
// every shell reads.
func checkDIB(t *testing.T, w int, body []byte) {
	t.Helper()
	if len(body) < 40 {
		t.Fatalf("cmd/yy/app.ico %dpx: bitmap is truncated", w)
	}
	bw := int(int32(binary.LittleEndian.Uint32(body[4:])))
	bh := int(int32(binary.LittleEndian.Uint32(body[8:]))) / 2
	if bw != w || bh != w {
		t.Errorf("cmd/yy/app.ico %dpx: bitmap is %dx%d", w, bw, bh)
		return
	}
	const pix = 40
	row := ((w + 31) / 32) * 4
	mask := pix + w*w*4
	for _, p := range [][2]int{{0, 0}, {w - 1, 0}, {0, w - 1}, {w - 1, w - 1}} {
		x, y := p[0], p[1]
		alpha := body[pix+((bh-1-y)*bw+x)*4+3]
		clear := body[mask+(bh-1-y)*row+x/8]&(0x80>>(x%8)) != 0
		if alpha != 0 || !clear {
			t.Errorf("cmd/yy/app.ico %dpx corner (%d,%d): alpha %d, clear mask %v; want transparent",
				w, x, y, alpha, clear)
		}
	}
}

// writePNG writes img to path as a PNG, for the snapshot test's pictures.
func writePNG(t *testing.T, path string, img image.Image) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}

// decodePNG decodes a PNG asset the test reads.
func decodePNG(t *testing.T, data []byte) image.Image {
	t.Helper()
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	return img
}

// checkCorners checks that img is want by want pixels and that its four
// corners are fully transparent.
func checkCorners(t *testing.T, name string, img image.Image, want int) {
	t.Helper()
	b := img.Bounds()
	if b.Dx() != want || b.Dy() != want {
		t.Errorf("%s is %dx%d, want %dx%d", name, b.Dx(), b.Dy(), want, want)
		return
	}
	for _, p := range [][2]int{{0, 0}, {want - 1, 0}, {0, want - 1}, {want - 1, want - 1}} {
		if _, _, _, a := img.At(p[0], p[1]).RGBA(); a != 0 {
			t.Errorf("%s corner (%d,%d) has alpha %d, want 0 (transparent)", name, p[0], p[1], a)
		}
	}
}
