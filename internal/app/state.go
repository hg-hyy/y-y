package app

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"yy/internal/applog"
	"yy/internal/yyhome"
)

// windowStateKey is the name mygo keeps yy's window under in
// window-state.json: where it sat, how big it was, and whether it was
// maximized or full screen.
const windowStateKey = "main"

// windowStateFile is where those states live: window-state.json in the
// person's yy folder, beside config.json rather than in mygo's own data
// folder.
const windowStateFile = "window-state.json"

// windowStateStore keeps the window's state in the person's yy folder, for
// App.SetWindowStateStore. mygo calls it on the main thread.
type windowStateStore struct{}

// path is where window-state.json lives.
func (windowStateStore) path() (string, error) { return yyhome.Path(windowStateFile) }

// LoadWindowStates reads the saved states. No file is no states; a damaged
// file is ignored, so the window opens with its own options rather than
// failing to open.
func (windowStateStore) LoadWindowStates() (map[string]mygo.WindowState, error) {
	path, err := windowStateStore{}.path()
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var states map[string]mygo.WindowState
	if err := json.Unmarshal(data, &states); err != nil {
		applog.Printf("window-state.json is not valid JSON, ignoring it: %v", err)
		return nil, nil
	}
	return states, nil
}

// SaveWindowStates writes the states, readable by their owner alone, in
// one replace so a crash mid-write leaves the old file whole.
func (windowStateStore) SaveWindowStates(states map[string]mygo.WindowState) error {
	path, err := windowStateStore{}.path()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(states, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(data, '\n'), 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

// The widths of the chat list and the panel, in DIPs, and the bounds the
// splitters keep them in (viewBody's Limits).
const (
	defaultSidebarWidth = 252
	minSidebarWidth     = 200
	maxSidebarWidth     = 420
	defaultPanelWidth   = 400
	minPanelWidth       = 320
	maxPanelWidth       = 720
)

// windowConfig is the part of the window's layout yy keeps in config.json:
// how wide the chat list and the panel were, the tool the panel showed,
// and whether each was open. Where the window sat and how big it was is
// kept by mygo (windowStateStore).
type windowConfig struct {
	SidebarWidth  float32 `json:"sidebarWidth,omitempty"`
	SidebarClosed bool    `json:"sidebarClosed,omitempty"`
	PanelWidth    float32 `json:"panelWidth,omitempty"`
	PanelOpen     bool    `json:"panelOpen,omitempty"`
	// PanelTab is the tool the panel shows: "web", "files", "doc",
	// "term" or "diff".
	PanelTab string `json:"panelTab,omitempty"`
}

// normalized fills in the defaults and keeps the widths within what the
// splitters allow: a config edited by hand, or written by a version with
// other limits, still opens a usable window.
func (w windowConfig) normalized() windowConfig {
	w.SidebarWidth = clampWidth(w.SidebarWidth, defaultSidebarWidth, minSidebarWidth, maxSidebarWidth)
	w.PanelWidth = clampWidth(w.PanelWidth, defaultPanelWidth, minPanelWidth, maxPanelWidth)
	w.PanelTab = panelTabName(w.panelTabIndex())
	return w
}

// clampWidth keeps v between lo and hi, and uses def when v is unset.
func clampWidth(v, def, lo, hi float32) float32 {
	if v <= 0 {
		return def
	}
	return max(lo, min(v, hi))
}

// panelTabNames are the names config.json gives the panel's tabs.
var panelTabNames = [...]string{tabWeb: "web", tabFiles: "files", tabDoc: "doc", tabTerm: "term", tabDiff: "diff"}

// panelTabName is the name config.json keeps for a tab.
func panelTabName(tab int) string {
	if tab >= 0 && tab < len(panelTabNames) {
		return panelTabNames[tab]
	}
	return panelTabNames[tabWeb]
}

// panelTabIndex is the tab named by the config; an unknown name is the web
// page, as a config that never named one opens.
func (w windowConfig) panelTabIndex() int {
	for i, n := range panelTabNames {
		if n == w.PanelTab {
			return i
		}
	}
	return tabWeb
}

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
	prev := a.cfg.Window
	a.cfg.Window = w
	if err := a.cfg.save(); err != nil {
		a.cfg.Window = prev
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
