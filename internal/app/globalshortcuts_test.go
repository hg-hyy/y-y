package app

import (
	"errors"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// fakeShortcutRegistry stands in for mygo's GlobalShortcut in a test: it
// records what would be registered and lets a test fail a key.
type fakeShortcutRegistry struct {
	registered   []string
	unregistered []string
	fns          map[string]func()
	fail         map[string]error
}

func (f *fakeShortcutRegistry) register(acc string, fn func()) error {
	if err := f.fail[acc]; err != nil {
		return err
	}
	if f.fns == nil {
		f.fns = map[string]func(){}
	}
	f.registered = append(f.registered, acc)
	f.fns[acc] = fn
	return nil
}

func (f *fakeShortcutRegistry) unregister(acc string) {
	f.unregistered = append(f.unregistered, acc)
	delete(f.fns, acc)
}

// useFakeShortcuts points the app at a fake registry.
func useFakeShortcuts(a *app, f *fakeShortcutRegistry) {
	a.registerShortcut = f.register
	a.unregisterShortcut = f.unregister
}

// TestGlobalShortcutsRegister checks the keys yy claims system-wide: the
// window toggle, a new chat, and the voice key of the settings.
func TestGlobalShortcutsRegister(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "m", Theme: "dark"})
	f := &fakeShortcutRegistry{}
	useFakeShortcuts(a, f)
	a.applyGlobalShortcuts()

	want := "ctrl+alt+space,ctrl+alt+n,ctrl+shift+space,ctrl+alt+esc"
	if got := strings.Join(f.registered, ","); got != want {
		t.Fatalf("registered %q, want %q", got, want)
	}
	if len(a.shortcutIssues.Peek()) != 0 {
		t.Fatalf("unexpected shortcut issues: %+v", a.shortcutIssues.Peek())
	}
	if len(a.globalRegistered) != 4 {
		t.Fatalf("yy holds %d shortcuts, want 4", len(a.globalRegistered))
	}

	// The new chat key starts a chat from wherever the person is.
	a.cur.title.Set("existing chat")
	before := len(a.convs.Peek())
	f.fns["ctrl+alt+n"]()
	if got := len(a.convs.Peek()); got != before+1 {
		t.Fatalf("the new chat key made %d chats, want %d", got, before+1)
	}
	if a.cur == nil || a.cur.title.Peek() != "New chat" {
		t.Fatalf("the new chat key did not open a fresh chat")
	}
}

// TestGlobalShortcutConflictsReported checks that a key the system refuses,
// or one yy already gave to another action, is named in the settings instead
// of failing silently, while the other keys still register.
func TestGlobalShortcutConflictsReported(t *testing.T) {
	t.Run("system refuses", func(t *testing.T) {
		isolateProfile(t)
		a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "m", Theme: "dark"})
		f := &fakeShortcutRegistry{fail: map[string]error{"ctrl+alt+n": errors.New("already taken by another program")}}
		useFakeShortcuts(a, f)
		a.applyGlobalShortcuts()

		if got := strings.Join(f.registered, ","); got != "ctrl+alt+space,ctrl+shift+space,ctrl+alt+esc" {
			t.Fatalf("registered %q, want the other keys", got)
		}
		issues := a.shortcutIssues.Peek()
		if len(issues) != 1 || issues[0].Acc != "Ctrl+Alt+N" || issues[0].Duplicate {
			t.Fatalf("issues = %+v, want one refused Ctrl+Alt+N", issues)
		}
		text := shortcutIssueText(issues[0])
		if !strings.Contains(text, "Ctrl+Alt+N") || !strings.Contains(text, "already taken by another program") {
			t.Fatalf("issue text %q does not name the key and reason", text)
		}
	})

	t.Run("same key twice", func(t *testing.T) {
		isolateProfile(t)
		a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "m", Theme: "dark",
			Shortcuts: shortcutConfig{ToggleWindow: "ctrl+shift+space"}})
		f := &fakeShortcutRegistry{}
		useFakeShortcuts(a, f)
		a.applyGlobalShortcuts()

		if got := strings.Join(f.registered, ","); got != "ctrl+shift+space,ctrl+alt+n,ctrl+alt+esc" {
			t.Fatalf("registered %q, want the shared key once and the other keys", got)
		}
		issues := a.shortcutIssues.Peek()
		if len(issues) != 1 || !issues[0].Duplicate || issues[0].Acc != "Ctrl+Shift+Space" {
			t.Fatalf("issues = %+v, want one duplicate Ctrl+Shift+Space", issues)
		}
		if !strings.Contains(shortcutIssueText(issues[0]), "already used") {
			t.Fatalf("issue text %q does not say the key is already used", shortcutIssueText(issues[0]))
		}
	})
}

// TestGlobalShortcutsCanBeTurnedOff checks that "none" leaves a key
// unregistered.
func TestGlobalShortcutsCanBeTurnedOff(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "m", Theme: "dark",
		Shortcuts: shortcutConfig{ToggleWindow: "none", NewChat: "off"}})
	f := &fakeShortcutRegistry{}
	useFakeShortcuts(a, f)
	a.applyGlobalShortcuts()

	if got := strings.Join(f.registered, ","); got != "ctrl+shift+space,ctrl+alt+esc" {
		t.Fatalf("registered %q, want only the voice and stop keys", got)
	}
}

// TestGlobalShortcutsFollowSettings saves a new voice key in the settings:
// the old key is let go, the new one takes over, and the other system-wide
// keys the person set in config.json stay.
func TestGlobalShortcutsFollowSettings(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", APIKey: "test", Model: "m", Theme: "dark",
		Shortcuts: shortcutConfig{ToggleWindow: "ctrl+alt+t", NewChat: "ctrl+alt+m"}})
	f := &fakeShortcutRegistry{}
	useFakeShortcuts(a, f)
	a.applyGlobalShortcuts()
	if got := strings.Join(f.registered, ","); got != "ctrl+alt+t,ctrl+alt+m,ctrl+shift+space,ctrl+alt+esc" {
		t.Fatalf("registered %q, want the configured keys", got)
	}
	f.registered, f.unregistered = nil, nil

	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()
	if err := tt.Click("Settings"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	// The shortcuts sit below the first screen of the page: scroll to them.
	tt.Scroll(ui.Point{X: 560, Y: 400}, 0, 200)
	tt.Frame()
	if err := tt.Click("Voice input"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("F9"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("Save"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()

	if got := strings.Join(f.unregistered, ","); got != "ctrl+alt+t,ctrl+alt+m,ctrl+shift+space,ctrl+alt+esc" {
		t.Fatalf("unregistered %q, want the previous keys", got)
	}
	if got := strings.Join(f.registered, ","); got != "ctrl+alt+t,ctrl+alt+m,f9,ctrl+alt+esc" {
		t.Fatalf("registered %q, want the new voice key and the kept keys", got)
	}
	cfg := loadConfig()
	if cfg.Shortcuts.toggleWindowKey() != "ctrl+alt+t" || cfg.Shortcuts.newChatKey() != "ctrl+alt+m" || cfg.Shortcuts.voiceKey() != "f9" {
		t.Fatalf("saved shortcuts = %+v", cfg.Shortcuts)
	}
}

// TestGlobalShortcutsReleased checks that yy lets go of every system-wide
// key it holds, and that letting go twice is harmless.
func TestGlobalShortcutsReleased(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "m", Theme: "dark"})
	f := &fakeShortcutRegistry{}
	useFakeShortcuts(a, f)
	a.applyGlobalShortcuts()
	a.releaseGlobalShortcuts()

	want := "ctrl+alt+space,ctrl+alt+n,ctrl+shift+space,ctrl+alt+esc"
	if got := strings.Join(f.unregistered, ","); got != want {
		t.Fatalf("unregistered %q, want %q", got, want)
	}
	if len(a.globalRegistered) != 0 {
		t.Fatalf("yy still holds %v", a.globalRegistered)
	}
	a.releaseGlobalShortcuts()
	if len(f.unregistered) != 4 {
		t.Fatalf("unregistered %d keys after a second release, want 4", len(f.unregistered))
	}
}

// TestShortcutConfigGlobalDefaults checks the system-wide shortcut defaults
// and that "none" turns one off.
func TestShortcutConfigGlobalDefaults(t *testing.T) {
	var empty shortcutConfig
	if empty.toggleWindowKey() != shortcutToggleDefault || empty.newChatKey() != shortcutNewChatDefault {
		t.Fatalf("defaults = %q / %q", empty.toggleWindowKey(), empty.newChatKey())
	}
	if empty.stopKey() != shortcutStopDefault {
		t.Fatalf("stop default = %q, want %q", empty.stopKey(), shortcutStopDefault)
	}
	off := shortcutConfig{ToggleWindow: " none ", NewChat: "Disabled", Stop: "off"}
	if off.toggleWindowKey() != "" || off.newChatKey() != "" || off.stopKey() != "" {
		t.Fatalf("turned off = %q / %q / %q, want empty", off.toggleWindowKey(), off.newChatKey(), off.stopKey())
	}
	custom := shortcutConfig{ToggleWindow: " Ctrl+Alt+Y ", NewChat: "f10", Stop: "ctrl+alt+x"}
	if custom.toggleWindowKey() != "Ctrl+Alt+Y" || custom.newChatKey() != "f10" || custom.stopKey() != "ctrl+alt+x" {
		t.Fatalf("custom = %q / %q / %q", custom.toggleWindowKey(), custom.newChatKey(), custom.stopKey())
	}
}

// TestEmergencyStopShortcutCancelsTheRun checks the stop key cancels the run
// in flight from anywhere: the way out when a desktop tool is driving another
// window and yy's own Stop button is not in front.
func TestEmergencyStopShortcutCancelsTheRun(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "m", Theme: "dark"})
	f := &fakeShortcutRegistry{}
	useFakeShortcuts(a, f)
	a.applyGlobalShortcuts()
	cancelled := false
	a.setCancel(a.cur.id, func() { cancelled = true })
	f.fns["ctrl+alt+esc"]()
	if !cancelled {
		t.Fatal("the stop shortcut did not cancel the running task")
	}
}

// TestPrettyAccelerator checks the way accelerators are written in the
// settings.
func TestPrettyAccelerator(t *testing.T) {
	cases := map[string]string{
		"ctrl+alt+space":    "Ctrl+Alt+Space",
		"ctrl+shift+space":  "Ctrl+Shift+Space",
		"f9":                "F9",
		"cmdorctrl+shift+y": "Ctrl+Shift+Y",
		"":                  "",
	}
	for in, want := range cases {
		if got := prettyAccelerator(in); got != want {
			t.Errorf("prettyAccelerator(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestWindowShouldHide checks when the show/hide key hides the window: only
// when it is on screen, in front and not minimized.
func TestWindowShouldHide(t *testing.T) {
	cases := []struct {
		visible, focused, minimized, want bool
	}{
		{true, true, false, true},
		{true, false, false, false},
		{true, true, true, false},
		{false, true, false, false},
		{false, false, false, false},
	}
	for _, tc := range cases {
		if got := windowShouldHide(tc.visible, tc.focused, tc.minimized); got != tc.want {
			t.Errorf("windowShouldHide(%v, %v, %v) = %v, want %v", tc.visible, tc.focused, tc.minimized, got, tc.want)
		}
	}
}

// TestShortcutSettingsPageShowsSystemKeys checks the general page's
// shortcut area shows the system-wide keys in their recorder fields and
// names a key that could not be registered.
func TestShortcutSettingsPageShowsSystemKeys(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "m", Theme: "dark"})
	f := &fakeShortcutRegistry{fail: map[string]error{"ctrl+alt+n": errors.New("taken by another program")}}
	useFakeShortcuts(a, f)
	a.applyGlobalShortcuts()

	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()
	if err := tt.Click("Settings"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	for _, want := range []string{"Show window", "Ctrl+Alt+Space",
		"New chat", "Ctrl+Alt+N", "Voice input", "Ctrl+Shift+Space", "Stop task", "Ctrl+Alt+Esc"} {
		if !tt.HasText(want) {
			t.Fatalf("the general page lacks %q: %q", want, tt.Texts())
		}
	}
	if !tt.HasText("could not be registered") || !tt.HasText("taken by another program") {
		t.Fatalf("the general page does not name the refused key: %q", tt.Texts())
	}
}
