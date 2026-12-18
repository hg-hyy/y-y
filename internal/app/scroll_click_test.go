package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// clickInSettings scrolls the settings page until label can be clicked
// and clicks it. The security page holds several sections, so a button near
// the bottom starts below the fold; the scroll walks down and back up.
func clickInSettings(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	var last error
	for i := 0; i < 80; i++ {
		last = tt.Click(label)
		if last == nil {
			tt.Frame()
			return
		}
		step := float32(200)
		if (i/6)%2 == 1 {
			step = -200
		}
		tt.Scroll(ui.Point{X: 560, Y: 400}, 0, step)
	}
	t.Fatalf("could not click %q in the settings page: %v", label, last)
}
