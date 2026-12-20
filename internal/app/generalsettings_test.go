package app

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestGeneralPageOrder checks the four areas of the general page come in
// the order appearance, language, shortcuts, updates, and that the old
// explanatory paragraphs are gone.
func TestGeneralPageOrder(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()
	if err := tt.Click("Settings"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()

	texts := tt.Texts()
	pos := func(s string) int {
		for i, x := range texts {
			if x == s {
				return i
			}
		}
		return -1
	}
	order := []string{"Appearance", "Language", "Shortcuts", "Startup", "Notifications", "Updates"}
	last := -1
	for _, s := range order {
		p := pos(s)
		if p < 0 {
			t.Fatalf("the general page lacks the %q area: %q", s, texts)
		}
		if p < last {
			t.Fatalf("the %q area is out of order: %q", s, texts)
		}
		last = p
	}
	for _, gone := range []string{
		"System follows the appearance of Windows",
		"Interface language",
		"Enter sends the message",
		"Ctrl+Enter sends the message",
		"Starts voice input from anywhere",
		"These keys work while yy is in the background",
		"Updates are signed and checked",
		"Append-only trail",
		"Every tool call that went through",
		"Hooks run shell commands",
		"The model reads and writes notes",
		"Every file operation is checked",
		"Patterns accept",
		"Calls you chose to always allow",
		"Top chats by tokens",
		"Chats by tokens used",
	} {
		if tt.HasText(gone) {
			t.Fatalf("the settings still show the explanation %q: %q", gone, texts)
		}
	}
}

// TestThemePreviewCancelRestores checks a click on an appearance card
// previews the theme at once, and Cancel puts the saved theme back.
func TestThemePreviewCancelRestores(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()
	if !a.c.Theme().Dark {
		t.Fatal("the window is not dark to begin with")
	}
	if err := tt.Click("Settings"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("Light"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.c.Theme().Dark {
		t.Fatal("the Light card did not preview the light theme")
	}
	if a.cfg.Theme != "dark" {
		t.Fatalf("the preview changed the config: %q", a.cfg.Theme)
	}
	if err := tt.Click("Cancel"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.c.Theme().Dark || a.cfg.Theme != "dark" {
		t.Fatalf("Cancel left the previewed theme: dark=%v config=%q", a.c.Theme().Dark, a.cfg.Theme)
	}
}

// TestShortcutRecorderCapturesKeys checks the system-wide shortcut fields
// record the keys pressed, pause yy's global keys meanwhile, and save the
// recorded key or "none" when cleared.
func TestShortcutRecorderCapturesKeys(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", APIKey: "test", Model: "m", Theme: "dark"})
	f := &fakeShortcutRegistry{}
	useFakeShortcuts(a, f)
	a.applyGlobalShortcuts()
	f.registered, f.unregistered = nil, nil

	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()
	if err := tt.Click("Settings"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	// The Reply style card sits above the shortcuts, so the Show window
	// field starts below the fold of the 620-high dialog.
	tt.Scroll(ui.Point{X: 560, Y: 400}, 0, 200)
	tt.Frame()
	if err := tt.Click("Show window"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(f.unregistered) == 0 {
		t.Fatal("recording a shortcut did not pause the global keys")
	}
	tt.Key(ui.Ctrl|ui.Alt, ui.KeyK)
	tt.Frame()
	if got := a.fToggleKey.Peek(); got != (ui.KeyShortcut{Mods: ui.Ctrl | ui.Alt, Key: ui.KeyK}) {
		t.Fatalf("recorded shortcut = %+v, want Ctrl+Alt+K", got)
	}
	if !tt.HasText("Ctrl+Alt+K") {
		t.Fatalf("the field does not show the recorded key: %q", tt.Texts())
	}
	if err := tt.Click("Save"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.cfg.Shortcuts.ToggleWindow != "ctrl+alt+k" {
		t.Fatalf("saved show window key = %q, want ctrl+alt+k", a.cfg.Shortcuts.ToggleWindow)
	}
	if cfg := loadConfig(); cfg.Shortcuts.toggleWindowKey() != "ctrl+alt+k" {
		t.Fatalf("config.json show window key = %q", cfg.Shortcuts.ToggleWindow)
	}
	if _, ok := f.fns["ctrl+alt+k"]; !ok {
		t.Fatalf("registered %v, want the recorded key", f.fns)
	}

	// Clearing a field turns that shortcut off.
	f.registered, f.unregistered = nil, nil
	if err := tt.Click("Settings"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Scroll(ui.Point{X: 560, Y: 400}, 0, 200)
	tt.Frame()
	if err := tt.Click("Stop task"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Key(0, ui.KeyBackspace)
	tt.Frame()
	if !a.fStopKey.Peek().IsZero() {
		t.Fatalf("Backspace did not clear the shortcut: %+v", a.fStopKey.Peek())
	}
	if err := tt.Click("Save"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.cfg.Shortcuts.Stop != "none" {
		t.Fatalf("saved stop key = %q, want none", a.cfg.Shortcuts.Stop)
	}
	if _, ok := f.fns["ctrl+alt+esc"]; ok {
		t.Fatalf("cleared stop key was still registered: %v", f.fns)
	}
	if _, ok := f.fns["ctrl+alt+k"]; !ok {
		t.Fatalf("the show window key was lost: %v", f.fns)
	}
}

// TestUpdateNotesListAndLimit checks the release notes become a short list
// of items within the 100 character limit.
func TestUpdateNotesListAndLimit(t *testing.T) {
	items := updateNoteItems("## 0.2.0\n\n- Faster search\n- Better voice input\n\n**Full Changelog**: v0.1.0...v0.2.0")
	if len(items) != 3 || items[0] != "Faster search" || items[1] != "Better voice input" {
		t.Fatalf("update note items = %q", items)
	}
	if got := strings.Join(items, ""); len([]rune(got)) > updateNotesLimit {
		t.Fatalf("update note items run %d characters, want at most %d", len([]rune(got)), updateNotesLimit)
	}
	long := updateNoteItems("- " + strings.Repeat("a", 150))
	if len(long) != 1 || len([]rune(long[0])) != updateNotesLimit || !strings.HasSuffix(long[0], "…") {
		t.Fatalf("long note = %q, want one %d character item ending in an ellipsis", long, updateNotesLimit)
	}
}

// TestUpdateNotesShownAsList checks the general page lists a found
// update's notes, cut to the limit.
func TestUpdateNotesShownAsList(t *testing.T) {
	isolateProfile(t)
	up := &pendingUpdate{version: "0.2.0", notes: "## 0.2.0\n\n- Faster search\n- " + strings.Repeat("long note ", 30)}
	stubUpdates(t, true, up, nil, nil)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()
	if err := tt.Click("Settings"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	waitTerm(t, tt, "the update to be offered", func() bool { return a.updateVer.Peek() == "0.2.0" })
	tt.Frame()
	if !tt.HasText("Release notes") {
		t.Fatalf("the updates area lacks the release notes item: %q", tt.Texts())
	}
	clickInSettings(t, tt, "Release notes")
	tt.Frame()
	for _, want := range []string{"Faster search", "…"} {
		if !tt.HasText(want) {
			t.Fatalf("the updates area lacks %q: %q", want, tt.Texts())
		}
	}
	if tt.HasText("## 0.2.0") {
		t.Fatalf("the raw Markdown notes are shown: %q", tt.Texts())
	}
}
