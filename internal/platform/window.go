// Package platform holds yy's OS-facing pieces: the window's saved state and
// layout, desktop notifications, the tray icon, global shortcuts, the
// headless stdio shim and the native terminal library. It knows nothing
// about the app's chats, the agent or the views.
package platform

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/egoist/mygo"

	"yy/internal/applog"
	"yy/internal/yyhome"
)

// WindowStateKey is the name mygo keeps yy's window under in
// window-state.json: where it sat, how big it was, and whether it was
// maximized or full screen.
const WindowStateKey = "main"

// WindowStateFile is where those states live: window-state.json in the
// person's yy folder, beside config.json rather than in mygo's own data
// folder.
const WindowStateFile = "window-state.json"

// WindowStateStore keeps the window's state in the person's yy folder, for
// App.SetWindowStateStore. mygo calls it on the main thread.
type WindowStateStore struct{}

// path is where window-state.json lives.
func (WindowStateStore) path() (string, error) { return yyhome.Path(WindowStateFile) }

// LoadWindowStates reads the saved states. No file is no states; a damaged
// file is ignored, so the window opens with its own options rather than
// failing to open.
func (WindowStateStore) LoadWindowStates() (map[string]mygo.WindowState, error) {
	path, err := WindowStateStore{}.path()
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
	// Full screen is a transient mode (F11, or a page asking for it), not a
	// layout to come back to: restored into it, the window covers the
	// taskbar and mygo hides the window controls, so there is no visible way
	// back. Every launch opens windowed or maximized instead; the rest of
	// the state is kept as saved.
	for key, st := range states {
		st.FullScreen = false
		states[key] = st
	}
	return states, nil
}

// SaveWindowStates writes the states, readable by their owner alone, in
// one replace so a crash mid-write leaves the old file whole.
func (WindowStateStore) SaveWindowStates(states map[string]mygo.WindowState) error {
	path, err := WindowStateStore{}.path()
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

// The tools the panel shows, as its tabs number them.
const (
	TabWeb = iota
	TabFiles
	TabDoc
	TabTerm
	TabDiff
	TabPreview
	TabTable
	TabSide
)

// The widths of the chat list and the panel, in DIPs, and the bounds the
// splitters keep them in.
const (
	DefaultSidebarWidth = 252
	MinSidebarWidth     = 200
	MaxSidebarWidth     = 420
	DefaultPanelWidth   = 430
	// MinPanelWidth keeps every tab of the panel's header visible beside the
	// toggle and the window's controls: eight 28px tabs with 2px between them
	// (238), the 10px left pad, the 2px gap, the 28px toggle and the 150px
	// the window's controls take add up to 428; the two left over keep a
	// rounded edge from clipping the last tab.
	MinPanelWidth = 430
	MaxPanelWidth = 960
)

// WindowConfig is the part of the window's layout yy keeps in config.json:
// how wide the chat list and the panel were, the tool the panel showed,
// and whether each was open. Where the window sat and how big it was is
// kept by mygo (WindowStateStore).
type WindowConfig struct {
	SidebarWidth  float32 `json:"sidebarWidth,omitempty"`
	SidebarClosed bool    `json:"sidebarClosed,omitempty"`
	PanelWidth    float32 `json:"panelWidth,omitempty"`
	PanelOpen     bool    `json:"panelOpen,omitempty"`
	// PanelTab is the tool the panel shows: "web", "files", "doc",
	// "term", "diff", "preview", "table" or "side" (the docked side chat).
	// An older config naming the removed "tasks" tab opens the web page.
	PanelTab string `json:"panelTab,omitempty"`
}

// Normalized fills in the defaults and keeps the widths within what the
// splitters allow: a config edited by hand, or written by a version with
// other limits, still opens a usable window.
func (w WindowConfig) Normalized() WindowConfig {
	w.SidebarWidth = ClampWidth(w.SidebarWidth, DefaultSidebarWidth, MinSidebarWidth, MaxSidebarWidth)
	w.PanelWidth = ClampWidth(w.PanelWidth, DefaultPanelWidth, MinPanelWidth, MaxPanelWidth)
	w.PanelTab = PanelTabName(w.PanelTabIndex())
	return w
}

// ClampWidth keeps v between lo and hi, and uses def when v is unset.
func ClampWidth(v, def, lo, hi float32) float32 {
	if v <= 0 {
		return def
	}
	return max(lo, min(v, hi))
}

// PanelTabNames are the names config.json gives the panel's tabs.
var PanelTabNames = [...]string{TabWeb: "web", TabFiles: "files", TabDoc: "doc", TabTerm: "term", TabDiff: "diff", TabPreview: "preview", TabTable: "table", TabSide: "side"}

// PanelTabName is the name config.json keeps for a tab.
func PanelTabName(tab int) string {
	if tab >= 0 && tab < len(PanelTabNames) {
		return PanelTabNames[tab]
	}
	return PanelTabNames[TabWeb]
}

// PanelTabIndex is the tab named by the config; an unknown name is the web
// page, as a config that never named one opens.
func (w WindowConfig) PanelTabIndex() int {
	for i, n := range PanelTabNames {
		if n == w.PanelTab {
			return i
		}
	}
	return TabWeb
}
