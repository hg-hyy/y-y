package app

import (
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"yy/internal/applog"
	"yy/internal/platform"
)

// windowStateKey and windowStateFile name the window state mygo keeps in
// window-state.json; the store itself lives in the platform layer.
const (
	windowStateKey  = platform.WindowStateKey
	windowStateFile = platform.WindowStateFile
)

// windowStateStore keeps the window's state in the person's yy folder, for
// App.SetWindowStateStore. mygo calls it on the main thread.
type windowStateStore = platform.WindowStateStore

// The widths of the chat list and the panel, in DIPs, and the bounds the
// splitters keep them in (viewBody's Limits).
const (
	defaultSidebarWidth = platform.DefaultSidebarWidth
	minSidebarWidth     = platform.MinSidebarWidth
	maxSidebarWidth     = platform.MaxSidebarWidth
	defaultPanelWidth   = platform.DefaultPanelWidth
	minPanelWidth       = platform.MinPanelWidth
	maxPanelWidth       = platform.MaxPanelWidth
)

// Width bounds of the chat and the panel beside it, in DIPs. The chat keeps
// room for its composer whatever the sidebar does (its tool row drops the
// icon labels under composerCompactWidth); the panel may grow to
// maxPanelWidth (960) when the sidebar is folded away, and to
// maxPanelWidthWithSidebar (720) while the sidebar is open.
const (
	chatMinWidth             = 420
	maxPanelWidthWithSidebar = 720
)

// chatSplitLimits bounds the chat and the panel at its right: the chat never
// shrinks below chatMinWidth, and the panel's largest width follows the
// sidebar, 960 when it is folded away and 720 while it is open.
func chatSplitLimits(sidebarOpen bool) ui.SplitLimits {
	panelMax := float32(maxPanelWidth)
	if sidebarOpen {
		panelMax = maxPanelWidthWithSidebar
	}
	return ui.SplitLimits{FirstMin: chatMinWidth, SecondMin: minPanelWidth, SecondMax: panelMax}
}

// sidebarSplitLimits bounds the chat list and the room beside it: while the
// panel is open that room keeps room for the chat's minimum and the panel's
// minimum, so the sidebar cannot squeeze either out of the window.
func sidebarSplitLimits(panelOpen bool) ui.SplitLimits {
	restMin := float32(chatMinWidth)
	if panelOpen {
		restMin = chatMinWidth + 1 + minPanelWidth
	}
	return ui.SplitLimits{FirstMin: minSidebarWidth, FirstMax: maxSidebarWidth, SecondMin: restMin}
}

// windowConfig is the part of the window's layout yy keeps in config.json.
type windowConfig = platform.WindowConfig

// clampWidth keeps v between lo and hi, and uses def when v is unset.
func clampWidth(v, def, lo, hi float32) float32 {
	return platform.ClampWidth(v, def, lo, hi)
}

// panelTabNames are the names config.json gives the panel's tabs.
var panelTabNames = platform.PanelTabNames

// panelTabName is the name config.json keeps for a tab.
func panelTabName(tab int) string { return platform.PanelTabName(tab) }

// windowOptions are the options of yy's one window. StateKey has mygo
// remember where the window was and how big it was, in the store of
// windowStateStore.
func (a *app) windowOptions(background string) mygo.WindowOptions {
	return mygo.WindowOptions{
		Title:           "yy",
		Width:           1200,
		Height:          760,
		MinWidth:        minWidth,
		MinHeight:       520,
		TitleBarStyle:   mygo.TitleBarHidden,
		TitleBarHeight:  48,
		BackgroundColor: background,
		// yy stays where the other windows are: it is an app to work in,
		// not a HUD over them.
		AlwaysOnTop: false,
		StateKey:    windowStateKey,
		Content:     ui.View(a.view),
	}
}

// layoutSaveDelay is how long the layout must stay still before it is
// written: dragging a divider changes it every frame, and the file is
// only worth writing once the pointer stops.
const layoutSaveDelay = 300 * time.Millisecond

// windowLayout is the layout as it is now.
func (a *app) windowLayout() windowConfig {
	return windowConfig{
		SidebarWidth:  a.sidebarW.Get(),
		SidebarClosed: !a.sidebar.Get(),
		PanelWidth:    a.panelW.Get(),
		PanelOpen:     a.panel.Get(),
		PanelTab:      panelTabName(a.panelTab.Get()),
	}
}

// saveLayoutSoon writes the layout to config.json once it has been still
// for layoutSaveDelay. Only an app with a window does it (rememberLayout),
// so a test's app never writes the person's config.
func (a *app) saveLayoutSoon() {
	if !a.rememberLayout {
		return
	}
	a.layoutMu.Lock()
	defer a.layoutMu.Unlock()
	if a.layoutTimer != nil {
		a.layoutTimer.Stop()
	}
	var t *time.Timer
	t = time.AfterFunc(layoutSaveDelay, func() {
		a.layoutMu.Lock()
		if a.layoutTimer != t {
			// A newer change replaced this timer, or a quit flushed it.
			a.layoutMu.Unlock()
			return
		}
		a.layoutTimer = nil
		a.layoutMu.Unlock()
		a.post(a.saveLayout)
	})
	a.layoutTimer = t
}

// saveLayout writes the layout to config.json now. It runs on the main
// thread: the watcher posts it, and a quit flushes it.
func (a *app) saveLayout() {
	if !a.rememberLayout {
		return
	}
	w := a.windowLayout()
	if w == a.cfg.Window {
		return
	}
	a.cfgMu.Lock()
	prev := a.cfg.Window
	a.cfg.Window = w
	a.cfgMu.Unlock()
	if err := a.cfg.save(); err != nil {
		a.cfgMu.Lock()
		a.cfg.Window = prev
		a.cfgMu.Unlock()
		applog.Printf("window layout not saved: %v", err)
	}
}

// flushLayout writes a layout change still waiting for its delay, as a
// quit does before the app goes away.
func (a *app) flushLayout() {
	a.layoutMu.Lock()
	if a.layoutTimer != nil {
		a.layoutTimer.Stop()
		a.layoutTimer = nil
	}
	a.layoutMu.Unlock()
	a.saveLayout()
}
