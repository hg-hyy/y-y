package kit

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/egoist/mygo/style"
)

// TestContrastRatioKnownValues pins the WCAG 2.x endpoints: equal colors are
// 1:1 and black on white is 21:1.
func TestContrastRatioKnownValues(t *testing.T) {
	black, white := style.RGB(0, 0, 0), style.RGB(255, 255, 255)
	if got := ContrastRatio(black, black); math.Abs(got-1) > 1e-9 {
		t.Fatalf("black on black = %v, want 1", got)
	}
	if got := ContrastRatio(black, white); math.Abs(got-21) > 0.01 {
		t.Fatalf("black on white = %v, want 21", got)
	}
	if got := ContrastRatio(white, black); math.Abs(got-21) > 0.01 {
		t.Fatalf("contrast is not symmetric: white on black = %v", got)
	}
}

// TestEnsureContrastReachesThreshold checks that a failing foreground is
// moved just far enough toward the far end of the scale: it passes the
// minimum, stays on the dark side of a light background, and is not pushed
// all the way to black.
func TestEnsureContrastReachesThreshold(t *testing.T) {
	bg := style.Hex("#FFFFFF")
	fg := style.Hex("#BBBBBB")
	got := EnsureContrast(fg, bg, ContrastMinText)
	ratio := ContrastRatio(got, bg)
	if ratio < ContrastMinText {
		t.Fatalf("adjusted color ratio = %.3f, want >= %.1f", ratio, ContrastMinText)
	}
	if ratio > ContrastMinText+0.15 {
		t.Fatalf("adjusted color overshoots: ratio = %.3f", ratio)
	}
	if got.R > fg.R {
		t.Fatalf("adjusted color moved the wrong way on a light background: %+v", got)
	}
	if got == style.RGB(0, 0, 0) {
		t.Fatal("adjusted color collapsed to black instead of stopping at the threshold")
	}
}

// TestEnsureContrastKeepsPassingColor checks that a color already above the
// minimum is returned unchanged.
func TestEnsureContrastKeepsPassingColor(t *testing.T) {
	fg, bg := style.Hex("#131316"), style.Hex("#FFFFFF")
	if got := EnsureContrast(fg, bg, ContrastMinText); got != fg {
		t.Fatalf("passing color changed: %+v -> %+v", fg, got)
	}
}

// TestEnsureContrastLightensOnDark checks the other direction: on a dark
// background the foreground is moved toward white.
func TestEnsureContrastLightensOnDark(t *testing.T) {
	bg := style.Hex("#141416")
	fg := style.Hex("#2A2A2E")
	got := EnsureContrast(fg, bg, ContrastMinText)
	if ratio := ContrastRatio(got, bg); ratio < ContrastMinText {
		t.Fatalf("adjusted color ratio = %.3f, want >= %.1f", ratio, ContrastMinText)
	}
	if got.R < fg.R {
		t.Fatalf("adjusted color moved the wrong way on a dark background: %+v", got)
	}
}

// TestEnsureContrastBoundedSteps checks the search never runs more than 24
// halvings and stops early when no adjustment is needed.
func TestEnsureContrastBoundedSteps(t *testing.T) {
	if _, used := ensureContrast(style.Hex("#131316"), style.Hex("#FFFFFF"), ContrastMinText, contrastSteps); used != 0 {
		t.Fatalf("passing color used %d steps, want 0", used)
	}
	_, used := ensureContrast(style.Hex("#CCCCCC"), style.Hex("#FFFFFF"), ContrastMinText, contrastSteps)
	if used == 0 || used > contrastSteps {
		t.Fatalf("search used %d steps, want 1..%d", used, contrastSteps)
	}
	if contrastSteps != 24 {
		t.Fatalf("contrastSteps = %d, want 24", contrastSteps)
	}
}

// TestDefaultPalettePassesGuard runs the contrast guard on the shipped
// palette: every pair it lists must meet its minimum in both themes.
func TestDefaultPalettePassesGuard(t *testing.T) {
	if issues := DefaultPalette.CheckContrast(); len(issues) != 0 {
		var b strings.Builder
		for _, is := range issues {
			b.WriteString("\n  ")
			b.WriteString(is.Theme + " " + is.Fg + " on " + is.Bg + ": ")
			b.WriteString(fmt.Sprintf("%.2f:1 < %.1f:1", is.Ratio, is.Min))
		}
		t.Fatalf("palette misses the contrast guard:%s", b.String())
	}
}

// TestGuardCatchesLowContrastPalette is the probe for the guard itself: a
// palette whose accent fades into the window must be reported, naming the
// pair and the theme.
func TestGuardCatchesLowContrastPalette(t *testing.T) {
	broken := DefaultPalette
	broken.FgAccent = ColorPair{Light: style.Hex("#EEEEF5"), Dark: DefaultPalette.FgAccent.Dark}
	issues := broken.CheckContrast()
	found := false
	for _, is := range issues {
		if is.Theme == "light" && is.Fg == "FgAccent" && is.Bg == "BgWindow" {
			found = true
			if is.Ratio >= ContrastMinAccent {
				t.Fatalf("reported ratio %.2f is not below the minimum", is.Ratio)
			}
		}
	}
	if !found {
		t.Fatalf("guard did not report light FgAccent on BgWindow: %+v", issues)
	}
}

// TestGuardCatchesAccentText checks the label on an accent fill: white text
// on a pale accent must fail the 4.5:1 text threshold.
func TestGuardCatchesAccentText(t *testing.T) {
	broken := DefaultPalette
	broken.FgAccent = ColorPair{Light: style.Hex("#A5B4FC"), Dark: DefaultPalette.FgAccent.Dark}
	issues := broken.CheckContrast()
	for _, is := range issues {
		if is.Theme == "light" && is.Fg == "AccentText" && is.Bg == "FgAccent" {
			return
		}
	}
	t.Fatalf("guard did not report light AccentText on FgAccent: %+v", issues)
}
