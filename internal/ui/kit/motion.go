package kit

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// Motion durations, borrowed as facts from dsh-Go's motion scale: a press
// is felt at once, an expand takes a little longer, and the standard
// setting does not bounce. MyGo honours the desktop's reduced-motion
// preference on top of these: pose, size and position jump, while colors,
// opacity, radius and shadows still settle smoothly.
const (
	Press      = 90 * time.Millisecond
	Quick      = 160 * time.Millisecond
	Standard   = 240 * time.Millisecond
	Collapse   = 280 * time.Millisecond
	Emphasized = 340 * time.Millisecond
)

// Animations for the durations above. Every one is a curve rather than a
// spring: a spring would still be settling after the eye has moved on,
// and the standard setting does not bounce.
var (
	MotionPress      = ui.Animation{Duration: Press, Ease: ui.EaseOut}
	MotionQuick      = ui.Animation{Duration: Quick, Ease: ui.EaseOut}
	MotionStandard   = ui.Animation{Duration: Standard, Ease: ui.EaseInOut}
	MotionCollapse   = ui.Animation{Duration: Collapse, Ease: ui.EaseInOut}
	MotionEmphasized = ui.Animation{Duration: Emphasized, Ease: ui.EaseOut}
)

// PressTransition animates a button's press: its pose (the 0.97 scale of
// Pressed) and its colors move in Press ms. It names no properties, so
// every paint-only property animates; Size and Position stay out, so a
// press never lays anything out again.
func PressTransition() *ui.Transition {
	return &ui.Transition{Animation: MotionPress}
}

// FadeTransition animates the paint-only properties in Quick ms: colors,
// opacity, radius and shadows, for a state change such as a copied check
// or a status dot. Like PressTransition it never lays anything out.
func FadeTransition() *ui.Transition {
	return &ui.Transition{Animation: MotionQuick}
}
