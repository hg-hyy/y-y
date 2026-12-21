package kit

import (
	"math"

	"github.com/egoist/mygo/style"
)

// Contrast thresholds of the guard (WCAG 2.x): a non-text accent needs 3:1
// against what it is drawn on, text needs 4.5:1 against its background.
const (
	ContrastMinAccent = 3.0
	ContrastMinText   = 4.5
)

// contrastSteps bounds the binary search EnsureContrast runs: 24 halvings
// resolve the mix ratio to well under one 8-bit channel step.
const contrastSteps = 24

// ContrastRatio returns the WCAG 2.x contrast ratio of two opaque colors:
// 1 for equal colors, 21 for black on white. Alpha is ignored.
func ContrastRatio(a, b style.Color) float64 {
	la, lb := luminance(a), luminance(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}

func luminance(c style.Color) float64 {
	return 0.2126*linearChannel(c.R) + 0.7152*linearChannel(c.G) + 0.0722*linearChannel(c.B)
}

func linearChannel(v uint8) float64 {
	c := float64(v) / 255
	if c <= 0.03928 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

// EnsureContrast returns fg moved toward black or white — whichever the
// background is farther from — until ContrastRatio(fg, bg) reaches min. A
// color that already passes is returned unchanged. The mix ratio is found by
// a binary search of at most 24 steps; when even the target color cannot
// reach min (a mid-gray background), the target is returned.
func EnsureContrast(fg, bg style.Color, min float64) style.Color {
	c, _ := ensureContrast(fg, bg, min, contrastSteps)
	return c
}

func ensureContrast(fg, bg style.Color, min float64, steps int) (style.Color, int) {
	if ContrastRatio(fg, bg) >= min {
		return fg, 0
	}
	black := style.RGB(0, 0, 0)
	white := style.RGB(255, 255, 255)
	target := black
	if ContrastRatio(white, bg) >= ContrastRatio(black, bg) {
		target = white
	}
	if ContrastRatio(target, bg) < min {
		return target, 0
	}
	lo, hi := 0.0, 1.0
	used := 0
	for i := 0; i < steps; i++ {
		used++
		mid := (lo + hi) / 2
		if ContrastRatio(mixRGB(fg, target, mid), bg) >= min {
			hi = mid
		} else {
			lo = mid
		}
	}
	return mixRGB(fg, target, hi), used
}

// mixRGB blends a toward b by t (0 keeps a, 1 is b) channel by channel.
func mixRGB(a, b style.Color, t float64) style.Color {
	blend := func(x, y uint8) uint8 {
		return uint8(math.Round(float64(x) + (float64(y)-float64(x))*t))
	}
	return style.RGB(blend(a.R, b.R), blend(a.G, b.G), blend(a.B, b.B))
}

// ContrastIssue is one palette pair that misses its minimum ratio.
type ContrastIssue struct {
	Theme string // "light" or "dark"
	Fg    string // pair name, as written in Palette
	Bg    string
	Ratio float64
	Min   float64
}

// contrastRule is one pair the guard checks.
type contrastRule struct {
	fg, bg         func(Palette) ColorPair
	fgName, bgName string
	min            float64
}

func accentTextRule() contrastRule {
	return contrastRule{
		fg: func(p Palette) ColorPair { return p.AccentText }, fgName: "AccentText",
		bg: func(p Palette) ColorPair { return p.FgAccent }, bgName: "FgAccent",
		min: ContrastMinText,
	}
}

// contrastRules lists every pair yy relies on: accent colors against the
// surfaces they sit on, and text (primary, muted, warning, danger and the
// accent's own label) against its backgrounds.
func contrastRules() []contrastRule {
	text := func(fg func(Palette) ColorPair, fgName string, min float64) []contrastRule {
		bgs := []struct {
			name string
			get  func(Palette) ColorPair
		}{
			{"BgWindow", func(p Palette) ColorPair { return p.BgWindow }},
			{"BgCard", func(p Palette) ColorPair { return p.BgCard }},
			{"BgSidebar", func(p Palette) ColorPair { return p.BgSidebar }},
			{"BgBubble", func(p Palette) ColorPair { return p.BgBubble }},
		}
		out := make([]contrastRule, 0, len(bgs))
		for _, bg := range bgs {
			out = append(out, contrastRule{fg: fg, fgName: fgName, bg: bg.get, bgName: bg.name, min: min})
		}
		return out
	}
	var rules []contrastRule
	rules = append(rules, text(func(p Palette) ColorPair { return p.FgText }, "FgText", ContrastMinText)...)
	rules = append(rules, text(func(p Palette) ColorPair { return p.FgMuted }, "FgMuted", ContrastMinText)...)
	rules = append(rules, text(func(p Palette) ColorPair { return p.FgWarning }, "FgWarning", ContrastMinText)...)
	rules = append(rules, text(func(p Palette) ColorPair { return p.FgDanger }, "FgDanger", ContrastMinText)...)
	for _, bg := range []struct {
		name string
		get  func(Palette) ColorPair
	}{
		{"BgWindow", func(p Palette) ColorPair { return p.BgWindow }},
		{"BgCard", func(p Palette) ColorPair { return p.BgCard }},
		{"BgSidebar", func(p Palette) ColorPair { return p.BgSidebar }},
		{"BgFieldHover", func(p Palette) ColorPair { return p.BgFieldHover }},
	} {
		rules = append(rules, contrastRule{
			fg: func(p Palette) ColorPair { return p.FgAccent }, fgName: "FgAccent",
			bg: bg.get, bgName: bg.name, min: ContrastMinAccent,
		})
	}
	rules = append(rules, accentTextRule())
	rules = append(rules, contrastRule{
		fg: func(p Palette) ColorPair { return p.TextMuted }, fgName: "TextMuted",
		bg: func(p Palette) ColorPair { return p.BgCard }, bgName: "BgCard", min: ContrastMinText,
	})
	return rules
}

// CheckContrast checks both sides of the palette against the guard and
// returns every pair that misses its minimum ratio; an empty result means
// the palette passes.
func (p Palette) CheckContrast() []ContrastIssue {
	var issues []ContrastIssue
	for _, r := range contrastRules() {
		fg, bg := r.fg(p), r.bg(p)
		for _, side := range []struct {
			theme string
			color style.Color
		}{{"light", fg.Light}, {"dark", fg.Dark}} {
			back := bg.Light
			if side.theme == "dark" {
				back = bg.Dark
			}
			if ratio := ContrastRatio(side.color, back); ratio < r.min {
				issues = append(issues, ContrastIssue{
					Theme: side.theme, Fg: r.fgName, Bg: r.bgName, Ratio: ratio, Min: r.min,
				})
			}
		}
	}
	return issues
}
