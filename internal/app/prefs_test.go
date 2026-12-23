package app

import (
	"bytes"
	"image"
	"image/png"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestShortcutConfigDefaultsAndValues checks the window shortcuts resolve
// their defaults when unset, save "none" when cleared, and write the key
// itself once it differs from the default.
func TestShortcutConfigDefaultsAndValues(t *testing.T) {
	var sc shortcutConfig
	for _, tc := range []struct{ name, got, want string }{
		{"stop run", sc.stopRunKey(), "esc"},
		{"search", sc.searchKey(), "ctrl+f"},
		{"settings", sc.settingsKey(), "ctrl+,"},
		{"sidebar", sc.sidebarKey(), "ctrl+b"},
		{"panel", sc.panelKey(), "ctrl+j"},
		{"full screen", sc.fullScreenKey(), "f11"},
		{"screenshot", sc.screenshotKey(), "ctrl+alt+q"},
		{"previous chat", sc.prevChatKey(), "ctrl+alt+up"},
		{"next chat", sc.nextChatKey(), "ctrl+alt+down"},
		{"locate chat", sc.locateChatKey(), "ctrl+alt+l"},
		{"voice toggle", sc.voiceToggleKey(), "ctrl+d"},
	} {
		if tc.got != tc.want {
			t.Errorf("%s default = %q, want %q", tc.name, tc.got, tc.want)
		}
	}
	if got := shortcutOf(sc.stopRunKey()); got != (ui.KeyShortcut{Key: ui.KeyEscape}) {
		t.Errorf("esc parses to %+v, want plain Escape", got)
	}
	if got := shortcutValue("", sc.searchKey(), ui.KeyShortcut{}); got != "none" {
		t.Errorf("cleared search saves %q, want none", got)
	}
	if got := shortcutValue("", sc.searchKey(), shortcutOf(sc.searchKey())); got != "" {
		t.Errorf("default search saves %q, want the raw empty value", got)
	}
	if got := shortcutValue("ctrl+shift+f", "ctrl+shift+f", shortcutOf(sc.searchKey())); got != "ctrl+f" {
		t.Errorf("reset search saves %q, want ctrl+f", got)
	}
}

// TestEscapeStopsRunningTurn checks Escape cancels the run in flight, as
// the Stop button does.
func TestEscapeStopsRunningTurn(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	seedConversation(a, true)
	stopped := false
	a.setCancel(a.cur.id, func() { stopped = true })
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()
	tt.Key(0, ui.KeyEscape)
	if !stopped {
		t.Fatal("Escape did not stop the running turn")
	}
}

// TestSearchAndSettingsShortcuts checks Ctrl+F opens the in-chat find bar
// (Ctrl+Shift+F puts /search in the composer) and Ctrl+, opens the
// settings.
func TestSearchAndSettingsShortcuts(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()
	tt.Key(ui.Ctrl, ui.KeyF)
	tt.Frame()
	if !a.findUI().open.Peek() {
		t.Fatal("Ctrl+F did not open the in-chat find bar")
	}
	if got := a.draft.Peek(); got != "" {
		t.Fatalf("Ctrl+F put %q in the composer, want the find bar instead", got)
	}
	tt.Key(ui.Ctrl|ui.Shift, ui.KeyF)
	tt.Frame()
	if got := a.draft.Peek(); got != "/search " {
		t.Fatalf("Ctrl+Shift+F put %q in the composer, want /search ", got)
	}
	tt.Key(ui.Ctrl, ui.KeyComma)
	tt.Frame()
	if !a.open.Peek() {
		t.Fatal("Ctrl+, did not open the settings")
	}
}

// TestSidebarAndPanelShortcutsFollowForm checks Ctrl+B and Ctrl+J toggle
// the sidebar and the panel, and a key changed in the form takes effect
// before Save while the old key stops working.
func TestSidebarAndPanelShortcutsFollowForm(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()
	side := a.sidebar.Peek()
	tt.Key(ui.Ctrl, ui.KeyB)
	tt.Frame()
	if a.sidebar.Peek() == side {
		t.Fatal("Ctrl+B did not toggle the sidebar")
	}
	panel := a.panel.Peek()
	tt.Key(ui.Ctrl, ui.KeyJ)
	tt.Frame()
	if a.panel.Peek() == panel {
		t.Fatal("Ctrl+J did not toggle the panel")
	}
	a.prefsUI().panel.Set(ui.KeyShortcut{Mods: ui.Ctrl | ui.Alt, Key: ui.KeyK})
	tt.Frame()
	before := a.panel.Peek()
	tt.Key(ui.Ctrl, ui.KeyJ)
	tt.Frame()
	if a.panel.Peek() != before {
		t.Fatal("Ctrl+J still toggled the panel after it was rebound")
	}
	tt.Key(ui.Ctrl|ui.Alt, ui.KeyK)
	tt.Frame()
	if a.panel.Peek() == before {
		t.Fatal("the rebound key did not toggle the panel")
	}
}

// TestFullScreenShortcutWithoutWindow checks F11 runs without a window
// without panicking, as in a test window.
func TestFullScreenShortcutWithoutWindow(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()
	tt.Key(0, ui.KeyF11)
}

// TestWindowShortcutSettingsSaveAndReset records a window shortcut in the
// settings card: Save writes it to config.json, and Reset to defaults puts
// every field back to its default key.
func TestWindowShortcutSettingsSaveAndReset(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()
	if err := tt.Click("Settings"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	clickInSettings(t, tt, "Search in chats")
	tt.Key(ui.Ctrl|ui.Shift, ui.KeyF)
	tt.Frame()
	if got := a.prefsUI().search.Peek(); got != (ui.KeyShortcut{Mods: ui.Ctrl | ui.Shift, Key: ui.KeyF}) {
		t.Fatalf("recorded search key = %+v, want Ctrl+Shift+F", got)
	}
	if err := tt.Click("Save"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.cfg.Shortcuts.Search != "ctrl+shift+f" {
		t.Fatalf("saved search key = %q, want ctrl+shift+f", a.cfg.Shortcuts.Search)
	}
	if got := loadConfig().Shortcuts.searchKey(); got != "ctrl+shift+f" {
		t.Fatalf("config.json search key = %q, want ctrl+shift+f", got)
	}
	if err := tt.Click("Settings"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	clickInSettings(t, tt, "Reset to defaults")
	tt.Frame()
	if got := a.prefsUI().search.Peek(); got != (ui.KeyShortcut{Mods: ui.Ctrl, Key: ui.KeyF}) {
		t.Fatalf("after reset search key = %+v, want Ctrl+F", got)
	}
	if err := tt.Click("Save"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := a.cfg.Shortcuts.searchKey(); got != "ctrl+f" {
		t.Fatalf("saved search key after reset = %q, want ctrl+f", got)
	}
	// A cleared recorder saves "none" and unbinds the key.
	if err := tt.Click("Settings"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	clickInSettings(t, tt, "Screenshot")
	tt.Key(0, ui.KeyBackspace)
	tt.Frame()
	if !a.prefsUI().screenshot.Peek().IsZero() {
		t.Fatalf("Backspace did not clear the screenshot key: %+v", a.prefsUI().screenshot.Peek())
	}
	if err := tt.Click("Save"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.cfg.Shortcuts.Screenshot != "none" || loadConfig().Shortcuts.screenshotKey() != "" {
		t.Fatalf("saved screenshot key = %q/%q, want none", a.cfg.Shortcuts.Screenshot, loadConfig().Shortcuts.screenshotKey())
	}
}

// TestShortcutFilterNarrowsRows checks the filter over the window
// shortcuts leaves only the rows whose name holds the words typed.
func TestShortcutFilterNarrowsRows(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()
	if err := tt.Click("Settings"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Focus("Filter shortcuts"); err != nil {
		t.Fatal(err)
	}
	tt.Type("chat")
	tt.Frame()
	if !tt.HasText("Search in chats") || !tt.HasText("Previous chat") || !tt.HasText("Next chat") {
		t.Fatalf("the filter hid a chat shortcut: %q", tt.Texts())
	}
	if tt.HasText("Toggle sidebar") || tt.HasText("Open settings") {
		t.Fatalf("the filter kept unrelated shortcuts: %q", tt.Texts())
	}
	a.prefsUI().shortcutFilter.Set("")
	tt.Frame()
	if !tt.HasText("Toggle sidebar") || !tt.HasText("Screenshot") {
		t.Fatalf("clearing the filter did not bring the rows back: %q", tt.Texts())
	}
}

// TestAttachScreenshotAddsAttachment checks a captured PNG joins the
// composer's attachments under a screenshot name.
func TestAttachScreenshotAddsAttachment(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 4, 4))); err != nil {
		t.Fatal(err)
	}
	a.attachScreenshot(buf.Bytes(), 4, 4)
	atts := a.atts.Peek()
	if len(atts) != 1 {
		t.Fatalf("attachments = %d, want 1", len(atts))
	}
	if !strings.HasPrefix(atts[0].name, "screenshot-") || !strings.HasSuffix(atts[0].name, ".png") {
		t.Fatalf("attachment name = %q, want screenshot-N.png", atts[0].name)
	}
	if atts[0].w != 4 || atts[0].h != 4 || atts[0].bmp == nil {
		t.Fatalf("attachment = %dx%d bmp=%v, want 4x4 with a bitmap", atts[0].w, atts[0].h, atts[0].bmp)
	}
}
