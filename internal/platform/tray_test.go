package platform

import (
	"bytes"
	"image/png"
	"testing"
)

// TestTrayIconAt checks that each edge picks the drawn icon of the smallest
// size that covers it, so the shell never resizes a tray icon into a blur.
func TestTrayIconAt(t *testing.T) {
	for _, tc := range []struct{ edge, want int }{
		{16, 16}, {20, 20}, {24, 24}, {28, 32}, {32, 32}, {40, 40}, {48, 48}, {60, 48},
	} {
		cfg, err := png.DecodeConfig(bytes.NewReader(trayIconAt(tc.edge)))
		if err != nil {
			t.Fatalf("trayIconAt(%d): %v", tc.edge, err)
		}
		if cfg.Width != tc.want || cfg.Height != tc.want {
			t.Errorf("trayIconAt(%d) is %dx%d, want %dx%d", tc.edge, cfg.Width, cfg.Height, tc.want, tc.want)
		}
	}
}
