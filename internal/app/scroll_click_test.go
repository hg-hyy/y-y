package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// clickInSettings scrolls the settings page until label can be clicked
// and clicks it. The pages hold several sections, so a button near the
// bottom starts below the fold; the page scrolls toward the label and
// clicks only once the label shows inside the dialog's viewport, since
// one clipped at the dialog's edge still lies inside the window and a
// click there would land on what is behind the dialog.
func clickInSettings(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	var last error
	for i := 0; i < 160; i++ {
		r, ok := tt.Find(label)
		// The dialog is 620 high, centered in the 760-high window: its
		// scrollable body runs between the top bar and the footer. A
		// label at either edge can have its control clipped there, and a
		// click on the bare text would do nothing, so wait until the
		// label sits well inside the body.
		if ok && r.Y >= 130 && r.Y+r.H <= 610 {
			if err := tt.Click(label); err == nil {
				tt.Frame()
				return
			} else {
				last = err
			}
		}
		step := float32(300)
		switch {
		case ok && r.Y < 130:
			step = -300
		case ok && r.Y+r.H > 610:
			step = 300
		case !ok && (i/6)%2 == 1:
			// The label is not rendered yet: walk down and back up.
			step = -300
		}
		tt.Scroll(ui.Point{X: 560, Y: 400}, 0, step)
		tt.Frame()
	}
	t.Fatalf("could not click %q in the settings page: %v", label, last)
}
