package app

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"yy/internal/yyhome"
)

// TestWindowStateStore keeps the window's bounds in the person's yy folder
// and ignores a damaged file rather than failing to open the window.
func TestWindowStateStore(t *testing.T) {
	isolateProfile(t)
	store := windowStateStore{}
	if states, err := store.LoadWindowStates(); err != nil || len(states) != 0 {
		t.Fatalf("a fresh profile has states %v, %v", states, err)
	}
	want := map[string]mygo.WindowState{
		windowStateKey: {X: 120, Y: 80, Width: 1400, Height: 900, Maximized: true},
	}
	if err := store.SaveWindowStates(want); err != nil {
		t.Fatalf("saving the window state: %v", err)
	}
	path, err := yyhome.Path(windowStateFile)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("window-state.json is not in the yy folder: %v", err)
	}
	got, err := store.LoadWindowStates()
	if err != nil {
		t.Fatalf("loading the window state: %v", err)
	}
	if got[windowStateKey] != want[windowStateKey] {
		t.Fatalf("loaded %+v, want %+v", got[windowStateKey], want[windowStateKey])
	}

	// A damaged file is no state, not an error.
	if err := os.WriteFile(path, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err = store.LoadWindowStates()
	if err != nil || len(got) != 0 {
		t.Fatalf("a damaged file gave %v, %v", got, err)
	}
}

// TestWindowStateStoreDropsFullScreen: a state saved in full screen (F11,
// or a page asking for full screen, then closing the window) restores
// windowed or maximized instead. Full screen covers the taskbar and hides
// the window controls, so the next launch would open with no visible way
// out.
func TestWindowStateStoreDropsFullScreen(t *testing.T) {
	isolateProfile(t)
	path, err := yyhome.Path(windowStateFile)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	saved := `{"main":{"x":307,"y":136,"width":1200,"height":760,"maximized":true,"fullScreen":true,"pixelX":307,"pixelY":136,"pixelWidth":1200,"pixelHeight":760}}`
	if err := os.WriteFile(path, []byte(saved), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := windowStateStore{}.LoadWindowStates()
	if err != nil {
		t.Fatalf("loading the window state: %v", err)
	}
	st, ok := got[windowStateKey]
	if !ok {
		t.Fatalf("the saved state is missing: %v", got)
	}
	if st.FullScreen {
		t.Fatalf("a state saved in full screen restores full screen: %+v", st)
	}
	want := mygo.WindowState{X: 307, Y: 136, Width: 1200, Height: 760, Maximized: true, PixelX: 307, PixelY: 136, PixelWidth: 1200, PixelHeight: 760}
	if st != want {
		t.Fatalf("loaded %+v, want %+v", st, want)
	}
}

// TestWindowOptionsRememberState: the window carries a state key, so mygo
// remembers where it was and how big it was.
func TestWindowOptionsRememberState(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	opts := a.windowOptions("#08080A")
	if opts.StateKey != windowStateKey {
		t.Fatalf("the window has state key %q, want %q", opts.StateKey, windowStateKey)
	}
	if opts.Width != 1200 || opts.Height != 760 || opts.MinWidth != minWidth {
		t.Fatalf("the window options changed: %dx%d min %d", opts.Width, opts.Height, opts.MinWidth)
	}
}

// TestLayoutRestored: the widths of the chat list and the panel, which
// tool the panel showed, and whether each was open come back from the
// config.
func TestLayoutRestored(t *testing.T) {
	isolateProfile(t)
	cfg := config{
		BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark",
		Window: windowConfig{SidebarWidth: 300, PanelWidth: 520, PanelTab: "files", PanelOpen: true},
	}
	a := newTestApp(t, cfg)
	if got := a.sidebarW.Peek(); got != 300 {
		t.Fatalf("the chat list opens %v wide, want 300", got)
	}
	if !a.sidebar.Peek() {
		t.Fatal("the chat list opens closed")
	}
	if got := a.panelW.Peek(); got != 520 {
		t.Fatalf("the panel opens %v wide, want 520", got)
	}
	if !a.panel.Peek() {
		t.Fatal("the panel opens closed")
	}
	if got := a.panelTab.Peek(); got != tabFiles {
		t.Fatalf("the panel opens on tab %d, want the files", got)
	}

	// A closed list and the terminal tab come back too.
	b := newTestApp(t, config{
		BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark",
		Window: windowConfig{SidebarClosed: true, PanelTab: "term", PanelOpen: true},
	})
	if b.sidebar.Peek() {
		t.Fatal("the closed chat list opened again")
	}
	if got := b.panelTab.Peek(); got != tabTerm {
		t.Fatalf("the panel opens on tab %d, want the terminal", got)
	}
}

// TestLayoutClamped: a config naming impossible widths or an unknown tab
// still opens a usable window.
func TestLayoutClamped(t *testing.T) {
	isolateProfile(t)
	cases := []struct {
		in             windowConfig
		sidebar, panel float32
		tab            int
	}{
		{windowConfig{SidebarWidth: 5000, PanelWidth: 5000, PanelTab: "bogus"}, maxSidebarWidth, maxPanelWidth, tabWeb},
		{windowConfig{SidebarWidth: 10, PanelWidth: 10, PanelTab: "doc"}, minSidebarWidth, minPanelWidth, tabDoc},
		{windowConfig{PanelTab: "tasks"}, defaultSidebarWidth, defaultPanelWidth, tabWeb},
		{windowConfig{}, defaultSidebarWidth, defaultPanelWidth, tabWeb},
	}
	for _, c := range cases {
		a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark", Window: c.in})
		if got := a.sidebarW.Peek(); got != c.sidebar {
			t.Errorf("%+v: the chat list opens %v wide, want %v", c.in, got, c.sidebar)
		}
		if got := a.panelW.Peek(); got != c.panel {
			t.Errorf("%+v: the panel opens %v wide, want %v", c.in, got, c.panel)
		}
		if got := a.panelTab.Peek(); got != c.tab {
			t.Errorf("%+v: the panel opens on tab %d, want %d", c.in, got, c.tab)
		}
	}
}

// TestLayoutSavedAcrossRestart drags the dividers, picks the files tab,
// and finds the same layout in the next launch.
func TestLayoutSavedAcrossRestart(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	// The window is up: layout changes are kept from here.
	a.rememberLayout = true
	tt := ui.NewTester(a.view, 1200, 760)
	defer tt.Close()
	tt.Frame()

	// The chat list narrower, the panel open on Files, the panel wider.
	tt.Drag(ui.Point{X: 252, Y: 300}, ui.Point{X: 232, Y: 300})
	tt.Frame()
	a.panel.Set(true)
	a.panelTab.Set(tabFiles)
	tt.Frame()
	panelWant := float32(defaultPanelWidth + 40)
	divider := float32(1200) - defaultPanelWidth - 0.5
	tt.Drag(ui.Point{X: divider, Y: 300}, ui.Point{X: divider - 40, Y: 300})
	tt.Frame()
	if got := a.sidebarW.Peek(); got != 232 {
		t.Fatalf("the chat list is %v wide, want 232", got)
	}
	if got := a.panelW.Peek(); got != panelWant {
		t.Fatalf("the panel is %v wide, want %v", got, panelWant)
	}

	// The layout is written once it stays still for a moment.
	waitTerm(t, tt, "the layout to be saved", func() bool {
		w := loadConfig().Window
		return w.SidebarWidth == 232 && w.PanelWidth == panelWant && w.PanelTab == "files" && w.PanelOpen
	})

	// The next launch opens as it was left.
	b := newTestApp(t, loadConfig())
	if got := b.sidebarW.Peek(); got != 232 {
		t.Fatalf("the chat list opens %v wide, want 232", got)
	}
	if got := b.panelW.Peek(); got != panelWant {
		t.Fatalf("the panel opens %v wide, want %v", got, panelWant)
	}
	if !b.panel.Peek() {
		t.Fatal("the panel opens closed")
	}
	if got := b.panelTab.Peek(); got != tabFiles {
		t.Fatalf("the panel opens on tab %d, want the files", got)
	}
}
