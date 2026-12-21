package kit

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The palette of yy, in light and dark. style.LightDark colors resolve to the
// one the window's theme shows, so a view names a color once.
var (
	BgWindow  = style.LightDark(style.Hex("#EFEFF2"), style.Hex("#08080A"))
	BgSidebar = style.LightDark(style.Hex("#E9E9EE"), style.Hex("#0C0C0F"))
	BgCard    = style.LightDark(style.Hex("#FFFFFF"), style.Hex("#141416"))
	BgField   = style.LightDark(style.Hex("#F4F4F6"), style.Hex("#1E1E22"))
	// BgFieldHover is one step darker than BgField in light mode and stays
	// clearly apart from BgSidebar: it used to equal the sidebar color, which
	// made the hover highlight of the sidebar's buttons and group titles
	// vanish in the light theme; the light values are deep enough to read.
	BgFieldHover = style.LightDark(style.Hex("#CDCDDA"), style.Hex("#26262B"))
	// Nav hover and active share one background: a row does not change shade
	// when it becomes the chosen one, only its text and icon do.
	BgNavHover  = style.LightDark(style.Hex("#CDCDDA"), style.Hex("#26262B"))
	BgNavActive = style.LightDark(style.Hex("#CDCDDA"), style.Hex("#26262B"))
	// BgBubble is the reader's own message bubble; it stays clearly apart
	// from BgWindow in light mode, where it used to differ by one step.
	BgBubble = style.LightDark(style.Hex("#E1E1EB"), style.Hex("#242428"))
	FgLine   = style.LightDark(style.Hex("#DEDEE4"), style.Hex("#26262B"))
	FgBorder = style.LightDark(style.Hex("#D2D2DA"), style.Hex("#34343B"))
	FgText   = style.LightDark(style.Hex("#131316"), style.Hex("#F5F5F7"))
	FgMuted  = style.LightDark(style.Hex("#6C6C75"), style.Hex("#93939B"))
	FgFaint  = style.LightDark(style.Hex("#8E8E97"), style.Hex("#7C7C84"))
	FgAccent = style.LightDark(style.Hex("#4F46E5"), style.Hex("#8B8BF8"))
	// FgWarning is the context meter's 60–85% band and other "look at
	// this soon" states; it stays readable on both window backgrounds.
	FgWarning = style.LightDark(style.Hex("#B45309"), style.Hex("#FBBF24"))
	FgDanger  = style.LightDark(style.Hex("#D92D20"), style.Hex("#F97066"))
)

// lightTheme and darkTheme are the window themes: the toolkit's own, in yy's
// grays, with rounder corners than the defaults.
func LightTheme() *ui.Theme {
	t := ui.LightTheme()
	t.Background = style.Hex("#EFEFF2")
	t.Surface = style.Hex("#FFFFFF")
	t.SurfaceHover = style.Hex("#F4F4F6")
	t.SurfacePressed = style.Hex("#E9E9EE")
	t.Border = style.Hex("#E3E3E8")
	t.Text = style.Hex("#131316")
	t.TextMuted = style.Hex("#74747C")
	t.Accent = style.Hex("#4F46E5")
	t.AccentHover = style.Hex("#4338CA")
	t.AccentPressed = style.Hex("#3730A3")
	t.AccentText = style.Hex("#FFFFFF")
	t.Selection = style.RGBA(79, 70, 229, 0.22)
	t.Focus = style.RGBA(79, 70, 229, 0.45)
	t.Scrollbar = style.RGBA(0, 0, 0, 0.22)
	t.Radius = 10
	t.FontSize = 14
	return t
}

func DarkTheme() *ui.Theme {
	t := ui.DarkTheme()
	t.Background = style.Hex("#08080A")
	t.Surface = style.Hex("#141416")
	t.SurfaceHover = style.Hex("#1E1E22")
	t.SurfacePressed = style.Hex("#26262B")
	t.Border = style.Hex("#2A2A2F")
	t.Text = style.Hex("#F5F5F7")
	t.TextMuted = style.Hex("#8B8B92")
	t.Accent = style.Hex("#8B8BF8")
	t.AccentHover = style.Hex("#A5A5FA")
	t.AccentPressed = style.Hex("#7B7BF0")
	t.AccentText = style.Hex("#0B0B10")
	t.Selection = style.RGBA(139, 139, 248, 0.35)
	t.Focus = style.RGBA(139, 139, 248, 0.55)
	t.Scrollbar = style.RGBA(255, 255, 255, 0.22)
	t.Radius = 10
	t.FontSize = 14
	return t
}
