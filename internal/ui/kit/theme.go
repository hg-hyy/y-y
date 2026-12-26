package kit

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// ColorPair is one color in the light palette and in the dark palette.
// Palette holds every color yy paints with as such a pair, so a color is
// named once and its light and dark values sit side by side.
type ColorPair struct {
	Light style.Color
	Dark  style.Color
}

// Color resolves the pair to the color the window's theme shows.
func (p ColorPair) Color() style.Color { return style.LightDark(p.Light, p.Dark) }

// Palette is the single source of yy's colors: the window surfaces, the text
// and state colors, and the tokens the toolkit's own widgets take. The
// palette is checked by CheckContrast (see contrast.go): accent colors stay
// at 3:1 or more against the surfaces they sit on, text and the accent's own
// label at 4.5:1 or more.
type Palette struct {
	// Surfaces and lines.
	BgWindow, BgSidebar, BgCard, BgField ColorPair
	// BgFieldHover is one step darker than BgField in light mode and stays
	// clearly apart from BgSidebar: it used to equal the sidebar color, which
	// made the hover highlight of the sidebar's buttons and group titles
	// vanish in the light theme; the light values are deep enough to read.
	BgFieldHover ColorPair
	// Nav hover and active share one background: a row does not change shade
	// when it becomes the chosen one, only its text and icon do.
	BgNavHover, BgNavActive ColorPair
	// BgBubble is the reader's own message bubble; it stays clearly apart
	// from BgWindow in light mode, where it used to differ by one step.
	BgBubble ColorPair
	FgLine   ColorPair
	FgBorder ColorPair
	// GridLine draws the cell borders of a table grid, visible on BgCard in
	// both themes.
	GridLine ColorPair
	// FgText, FgMuted and FgFaint are primary, secondary and decorative text.
	// FgAccent marks interactive and selected states, FgWarning is the
	// context meter's 60–85% band and other "look at this soon" states, and
	// FgDanger is errors and refused calls; all three stay readable on both
	// window backgrounds.
	FgText, FgMuted, FgFaint, FgAccent, FgWarning, FgDanger ColorPair
	// Window theme tokens (ui.Theme): the toolkit's own border and muted
	// text, the accent's hover and pressed steps, the label on accent fills,
	// and the translucent selection, focus ring and scrollbar.
	Border, TextMuted, AccentHover, AccentPressed, AccentText ColorPair
	Selection, Focus, Scrollbar                               ColorPair
}

func hexPair(light, dark string) ColorPair {
	return ColorPair{Light: style.Hex(light), Dark: style.Hex(dark)}
}

// DefaultPalette is the palette yy ships with. The light muted, warning and
// danger colors were deepened until they pass the contrast guard on every
// surface they are drawn on.
var DefaultPalette = Palette{
	BgWindow:      hexPair("#EFEFF2", "#08080A"),
	BgSidebar:     hexPair("#E9E9EE", "#0C0C0F"),
	BgCard:        hexPair("#FFFFFF", "#141416"),
	BgField:       hexPair("#F4F4F6", "#1E1E22"),
	BgFieldHover:  hexPair("#CDCDDA", "#26262B"),
	BgNavHover:    hexPair("#CDCDDA", "#26262B"),
	BgNavActive:   hexPair("#CDCDDA", "#26262B"),
	BgBubble:      hexPair("#E1E1EB", "#242428"),
	FgLine:        hexPair("#DEDEE4", "#26262B"),
	FgBorder:      hexPair("#D2D2DA", "#34343B"),
	GridLine:      hexPair("#E0E0E6", "#3A3A42"),
	FgText:        hexPair("#131316", "#F5F5F7"),
	FgMuted:       hexPair("#64646D", "#93939B"),
	FgFaint:       hexPair("#8E8E97", "#7C7C84"),
	FgAccent:      hexPair("#4F46E5", "#8B8BF8"),
	FgWarning:     hexPair("#A34907", "#FBBF24"),
	FgDanger:      hexPair("#C22418", "#F97066"),
	Border:        hexPair("#E3E3E8", "#2A2A2F"),
	TextMuted:     hexPair("#74747C", "#8B8B92"),
	AccentHover:   hexPair("#4338CA", "#A5A5FA"),
	AccentPressed: hexPair("#3730A3", "#7B7BF0"),
	AccentText:    hexPair("#FFFFFF", "#0B0B10"),
	Selection:     ColorPair{Light: style.RGBA(79, 70, 229, 0.22), Dark: style.RGBA(139, 139, 248, 0.35)},
	Focus:         ColorPair{Light: style.RGBA(79, 70, 229, 0.45), Dark: style.RGBA(139, 139, 248, 0.55)},
	Scrollbar:     ColorPair{Light: style.RGBA(0, 0, 0, 0.22), Dark: style.RGBA(255, 255, 255, 0.22)},
}

// The palette as the style.LightDark colors views name directly.
var (
	BgWindow     = DefaultPalette.BgWindow.Color()
	BgSidebar    = DefaultPalette.BgSidebar.Color()
	BgCard       = DefaultPalette.BgCard.Color()
	BgField      = DefaultPalette.BgField.Color()
	BgFieldHover = DefaultPalette.BgFieldHover.Color()
	BgNavHover   = DefaultPalette.BgNavHover.Color()
	BgNavActive  = DefaultPalette.BgNavActive.Color()
	BgBubble     = DefaultPalette.BgBubble.Color()
	FgLine       = DefaultPalette.FgLine.Color()
	FgBorder     = DefaultPalette.FgBorder.Color()
	GridLine     = DefaultPalette.GridLine.Color()
	FgText       = DefaultPalette.FgText.Color()
	FgMuted      = DefaultPalette.FgMuted.Color()
	FgFaint      = DefaultPalette.FgFaint.Color()
	FgAccent     = DefaultPalette.FgAccent.Color()
	FgWarning    = DefaultPalette.FgWarning.Color()
	FgDanger     = DefaultPalette.FgDanger.Color()
)

// LightTheme returns the window theme for the light palette: the toolkit's
// own, in yy's grays, with rounder corners than the defaults.
func LightTheme() *ui.Theme { return themeOf(false) }

// DarkTheme returns the window theme for the dark palette.
func DarkTheme() *ui.Theme { return themeOf(true) }

func themeOf(dark bool) *ui.Theme {
	p := DefaultPalette
	side := func(c ColorPair) style.Color {
		if dark {
			return c.Dark
		}
		return c.Light
	}
	t := ui.LightTheme()
	if dark {
		t = ui.DarkTheme()
	}
	t.Background = side(p.BgWindow)
	t.Surface = side(p.BgCard)
	t.SurfaceHover = side(p.BgField)
	t.SurfacePressed = side(p.BgSidebar)
	t.Border = side(p.Border)
	t.Text = side(p.FgText)
	t.TextMuted = side(p.TextMuted)
	t.Accent = side(p.FgAccent)
	t.AccentHover = side(p.AccentHover)
	t.AccentPressed = side(p.AccentPressed)
	t.AccentText = side(p.AccentText)
	t.Selection = side(p.Selection)
	t.Focus = side(p.Focus)
	t.Scrollbar = side(p.Scrollbar)
	t.Radius = 10
	t.FontSize = 14
	return t
}
