package app

import "yy/internal/ui/kit"

// The palette of yy, in light and dark. style.LightDark colors resolve to the
// one the window's theme shows, so a view names a color once.
var (
	bgWindow     = kit.BgWindow
	bgSidebar    = kit.BgSidebar
	bgCard       = kit.BgCard
	bgField      = kit.BgField
	bgFieldHover = kit.BgFieldHover
	bgNavHover   = kit.BgNavHover
	bgNavActive  = kit.BgNavActive
	bgBubble     = kit.BgBubble
	fgLine       = kit.FgLine
	fgBorder     = kit.FgBorder
	gridLine     = kit.GridLine
	fgText       = kit.FgText
	fgMuted      = kit.FgMuted
	fgFaint      = kit.FgFaint
	fgAccent     = kit.FgAccent
	fgWarning    = kit.FgWarning
	fgDanger     = kit.FgDanger
)

// The theme modes, as the settings pick them.
const (
	themeSystem = iota
	themeLight
	themeDark
)

func (a *app) applyTheme() {
	switch a.cfg.Theme {
	case "light":
		a.c.SetTheme(kit.LightTheme())
	case "dark":
		a.c.SetTheme(kit.DarkTheme())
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
