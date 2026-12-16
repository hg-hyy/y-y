package app

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The palette of yy, in light and dark. style.LightDark colors resolve to the
// one the window's theme shows, so a view names a color once.
var (
	bgWindow     = style.LightDark(style.Hex("#EFEFF2"), style.Hex("#08080A"))
	bgSidebar    = style.LightDark(style.Hex("#E9E9EE"), style.Hex("#0C0C0F"))
	bgCard       = style.LightDark(style.Hex("#FFFFFF"), style.Hex("#141416"))
	bgField      = style.LightDark(style.Hex("#F4F4F6"), style.Hex("#1E1E22"))
	bgFieldHover = style.LightDark(style.Hex("#E9E9EE"), style.Hex("#26262B"))
	bgNavHover   = style.LightDark(style.Hex("#DFDFE7"), style.Hex("#1E1E24"))
	bgNavActive  = style.LightDark(style.Hex("#D3D3DF"), style.Hex("#2E2E38"))
	bgBubble     = style.LightDark(style.Hex("#EFEFF3"), style.Hex("#242428"))
	fgLine       = style.LightDark(style.Hex("#DEDEE4"), style.Hex("#26262B"))
	fgBorder     = style.LightDark(style.Hex("#D2D2DA"), style.Hex("#34343B"))
	fgText       = style.LightDark(style.Hex("#131316"), style.Hex("#F5F5F7"))
	fgMuted      = style.LightDark(style.Hex("#6C6C75"), style.Hex("#93939B"))
	fgFaint      = style.LightDark(style.Hex("#8E8E97"), style.Hex("#7C7C84"))
	fgAccent     = style.LightDark(style.Hex("#4F46E5"), style.Hex("#8B8BF8"))
	fgDanger     = style.LightDark(style.Hex("#D92D20"), style.Hex("#F97066"))
)

// lightTheme and darkTheme are the window themes: the toolkit's own, in yy's
// grays, with rounder corners than the defaults.
func lightTheme() *ui.Theme {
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

func darkTheme() *ui.Theme {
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

// The theme modes, as the settings pick them.
const (
	themeSystem = iota
	themeLight
	themeDark
)

func (a *app) applyTheme() {
	switch a.cfg.Theme {
	case "light":
		a.c.SetTheme(lightTheme())
	case "dark":
		a.c.SetTheme(darkTheme())
	default:
		// SetThemes made the window follow the system's appearance.
		a.c.SetTheme(nil)
	}
}

// themeName is the config's name of a mode.
func themeName(mode int) string {
	switch mode {
	case themeLight:
		return "light"
	case themeDark:
		return "dark"
	}
	return "system"
}

// themeMode is the mode a config's name stands for.
func themeMode(name string) int {
	switch name {
	case "light":
		return themeLight
	case "dark":
		return themeDark
	}
	return themeSystem
}
