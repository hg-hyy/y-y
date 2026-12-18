package app

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
	"yy/internal/ui/kit"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The icon's colors: an indigo that stands out on a light taskbar and a dark
// one, with white letters.
var (
	iconFill = ui.LinearGradient{
		From:  s.Hex("#6F68FF"),
		To:    s.Hex("#4633D9"),
		Angle: 135,
		Oklab: true,
	}
	iconInk = s.Hex("#FFFFFF")
)

// iconView draws the icon at size DIPs: "yy" on a square of the fill, shifted
// by dx and dy so the letters can be put in the middle of their ink.
func iconView(size, dx, dy float32) func() {
	k := size / 1024
	return func() {
		ui.Column().
			Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center),
				ui.GradientFill(iconFill)).
			Children(func() {
				ui.Text("yy").Style(
					s.FontSize(548*k),
					s.FontWeight(s.Bold),
					s.TextColor(iconInk),
					s.LetterSpacing(-12*k),
					s.Translate(dx, dy),
				)
			})
	}
}

// appIcon returns the icon at size pixels: the letters centered by their ink, and
// the corners rounded away, transparent where it is not painted.
func appIcon(size int) *image.RGBA {
	var dx, dy float32
	img := ui.Render(iconView(float32(size), 0, 0), size, size, 1)
	for range 3 {
		ox, oy := inkOffset(img)
		if ox == 0 && oy == 0 {
			break
		}
		dx += ox
		dy += oy
		img = ui.Render(iconView(float32(size), dx, dy), size, size, 1)
	}
	roundCorners(img, float32(size)*0.219)
	return img
}

// inkOffset is how far the painted letters are from the middle of img.
func inkOffset(img *image.RGBA) (dx, dy float32) {
	b := img.Bounds()
	minX, minY, maxX, maxY := b.Max.X, b.Max.Y, -1, -1
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r, g, bl, a := img.RGBAAt(x, y).RGBA()
			if a < 0x8000 || r < 0xd800 || g < 0xd800 || bl < 0xd800 {
				continue
			}
			if x < minX {
				minX = x
			}
			if y < minY {
				minY = y
			}
			if x > maxX {
				maxX = x
			}
			if y > maxY {
				maxY = y
			}
		}
	}
	if maxX < 0 {
		return 0, 0
	}
	cx := float32(minX+maxX+1) / 2
	cy := float32(minY+maxY+1) / 2
	return float32(b.Dx())/2 - cx, float32(b.Dy())/2 - cy
}

// roundCorners clears what lies outside a rounded square of radius r, with an
// edge a pixel wide that fades, as a drawn one would.
func roundCorners(img *image.RGBA, r float32) {
	b := img.Bounds()
	w, h := float32(b.Dx()), float32(b.Dy())
	for y := 0; y < b.Dy(); y++ {
		for x := 0; x < b.Dx(); x++ {
			cy := float32(y) + 0.5 - h/2
			cx := float32(x) + 0.5 - w/2
			ox := float32(0)
			if ax := absf(cx) - (w/2 - r); ax > 0 {
				ox = ax
			}
			oy := float32(0)
			if ay := absf(cy) - (h/2 - r); ay > 0 {
				oy = ay
			}
			d := float32(math.Hypot(float64(ox), float64(oy))) - r
			if d <= -0.5 {
				continue
			}
			c := img.RGBAAt(x, y)
			switch {
			case d >= 0.5:
				c = color.RGBA{}
			default:
				c.A = uint8(float32(c.A) * (0.5 - d))
			}
			img.SetRGBA(x, y, c)
		}
	}
}

func absf(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

// TestIcon draws the icon, and writes resources/icon.png, the platform
// layer's resources/tray.png and app.ico, which the executable embeds.
func TestIcon(t *testing.T) {
	if os.Getenv("YY_ICON") == "" {
		t.Skip("set YY_ICON=1 to draw the icon")
	}
	sizes := []int{16, 32, 48, 64, 128, 256, 512, 1024}
	imgs := map[int]*image.RGBA{}
	for _, n := range sizes {
		imgs[n] = appIcon(n)
	}
	if err := os.MkdirAll("resources", 0o755); err != nil {
		t.Fatal(err)
	}
	writePNG(t, filepath.Join("resources", "icon.png"), imgs[1024])
	writePNG(t, filepath.Join("..", "platform", "resources", "tray.png"), imgs[32])
	writeICO(t, filepath.Join("..", "..", "cmd", "yy", "app.ico"), imgs, []int{16, 32, 48, 64, 128, 256})

	// The letters' ink, as the icon has them, and the corners.
	dx, dy := inkOffset(imgs[1024])
	if absf(dx) > 0.5 || absf(dy) > 0.5 {
		t.Errorf("the letters sit %v, %v off the middle", dx, dy)
	}
	for _, p := range [][2]int{{0, 0}, {1023, 0}, {0, 1023}, {1023, 1023}} {
		if _, _, _, a := imgs[1024].At(p[0], p[1]).RGBA(); a != 0 {
			t.Errorf("the corner at %v is not transparent: alpha %d", p, a)
		}
	}
}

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

// writeICO writes a Windows icon of PNG-compressed images.
func writeICO(t *testing.T, path string, imgs map[int]*image.RGBA, sizes []int) {
	t.Helper()
	var buf bytes.Buffer
	write := func(v any) { _ = binary.Write(&buf, binary.LittleEndian, v) }
	write(uint16(0))          // reserved
	write(uint16(1))          // an icon
	write(uint16(len(sizes))) // how many

	datas := make([][]byte, len(sizes))
	for i, n := range sizes {
		if n <= 64 {
			// Small icons as bitmaps with a mask, which every shell reads,
			// and whose clear pixels are clear to those that know no alpha.
			datas[i] = kit.DIBEntry(imgs[n])
			continue
		}
		var p bytes.Buffer
		if err := png.Encode(&p, imgs[n]); err != nil {
			t.Fatal(err)
		}
		datas[i] = p.Bytes()
	}
	offset := 6 + 16*len(sizes)
	for i, n := range sizes {
		b := byte(n)
		if n >= 256 {
			b = 0
		}
		buf.Write([]byte{b, b, 0, 0})
		write(uint16(1)) // planes
		write(uint16(32))
		write(uint32(len(datas[i])))
		write(uint32(offset))
		offset += len(datas[i])
	}
	for _, d := range datas {
		buf.Write(d)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}
