package kit

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// TestMotionTokens checks the shared durations and that the transitions
// never ask MyGo to animate layout: Size and Position stay off, so a press
// or a fade repaints its own element without measuring anything again.
func TestMotionTokens(t *testing.T) {
	if Press != 90*time.Millisecond || Quick != 160*time.Millisecond ||
		Standard != 240*time.Millisecond || Collapse != 280*time.Millisecond ||
		Emphasized != 340*time.Millisecond {
		t.Fatalf("motion durations changed: %v %v %v %v %v", Press, Quick, Standard, Collapse, Emphasized)
	}
	for name, tr := range map[string]*ui.Transition{
		"press": PressTransition(),
		"fade":  FadeTransition(),
	} {
		if tr.Size || tr.Position || tr.Width || tr.Height {
			t.Errorf("%s transition animates layout: %+v", name, tr)
		}
		if tr.Animation.Duration <= 0 {
			t.Errorf("%s transition is not a curve: %+v", name, tr.Animation)
		}
	}
}
