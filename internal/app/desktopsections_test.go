package app

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"yy/internal/approval"
)

// TestDesktopSettings checks the startup and notification switches of the
// general page: the defaults, the form, saving them to config.json and
// reloading, and the login item following the saved setting.
func TestDesktopSettings(t *testing.T) {
	isolateProfile(t)
	if (config{}).openAtLogin() {
		t.Fatal("starting at login is on by default")
	}
	if !(config{}).notify() || !(config{}).sound() {
		t.Fatal("notifications or their sound are off by default")
	}

	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	login, calls := false, []bool{}
	a.openAtLogin = func() bool { return login }
	a.setOpenAtLogin = func(open bool) error {
		login = open
		calls = append(calls, open)
		return nil
	}
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()
	if err := tt.Click("Settings"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	for _, want := range []string{"Startup", "Start on login", "Notifications", "Desktop notifications", "Notification sound"} {
		if !tt.HasText(want) {
			t.Fatalf("the general page lacks %q: %q", want, tt.Texts())
		}
	}
	if a.fOpenAtLogin.Peek() || !a.fNotify.Peek() || !a.fSound.Peek() {
		t.Fatalf("form = login %v notify %v sound %v, want false true true",
			a.fOpenAtLogin.Peek(), a.fNotify.Peek(), a.fSound.Peek())
	}
	// The switches sit below the first screen of the page: scroll to them.
	tt.Scroll(ui.Point{X: 560, Y: 400}, 0, 400)
	tt.Frame()
	for _, label := range []string{"Start on login", "Desktop notifications", "Notification sound"} {
		if err := tt.Click(label); err != nil {
			t.Fatalf("%s: %v", label, err)
		}
		tt.Frame()
	}
	if !a.fOpenAtLogin.Peek() || a.fNotify.Peek() || a.fSound.Peek() {
		t.Fatalf("toggled form = login %v notify %v sound %v, want true false false",
			a.fOpenAtLogin.Peek(), a.fNotify.Peek(), a.fSound.Peek())
	}
	if err := tt.Click("Save"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.cfg.openAtLogin() || a.cfg.notify() || a.cfg.sound() {
		t.Fatalf("saved = login %v notify %v sound %v, want true false false",
			a.cfg.openAtLogin(), a.cfg.notify(), a.cfg.sound())
	}
	if len(calls) != 1 || !calls[0] {
		t.Fatalf("login item calls = %v, want [true]", calls)
	}
	if cfg := loadConfig(); !cfg.openAtLogin() || cfg.notify() || cfg.sound() {
		t.Fatalf("reloaded = login %v notify %v sound %v, want true false false",
			cfg.openAtLogin(), cfg.notify(), cfg.sound())
	}

	// The dialog shows what the system reports, and turning everything
	// back on writes the login entry again.
	if err := tt.Click("Settings"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.fOpenAtLogin.Peek() || a.fNotify.Peek() || a.fSound.Peek() {
		t.Fatalf("reopened form = login %v notify %v sound %v, want true false false",
			a.fOpenAtLogin.Peek(), a.fNotify.Peek(), a.fSound.Peek())
	}
	tt.Scroll(ui.Point{X: 560, Y: 400}, 0, 400)
	tt.Frame()
	for _, label := range []string{"Start on login", "Desktop notifications", "Notification sound"} {
		if err := tt.Click(label); err != nil {
			t.Fatalf("%s: %v", label, err)
		}
		tt.Frame()
	}
	if err := tt.Click("Save"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.cfg.openAtLogin() || !a.cfg.notify() || !a.cfg.sound() {
		t.Fatalf("saved back = login %v notify %v sound %v, want false true true",
			a.cfg.openAtLogin(), a.cfg.notify(), a.cfg.sound())
	}
	if len(calls) != 2 || calls[1] {
		t.Fatalf("login item calls = %v, want [true false]", calls)
	}
	if loadConfig().openAtLogin() {
		t.Fatal("turning startup off was not saved")
	}
}

// TestNotificationSwitches checks what the notification and sound switches
// do: both on raises a banner and plays the alert sound, banners off beeps
// when the sound is on, both off raises nothing, and sound off shows the
// banner without a sound.
func TestNotificationSwitches(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "m", Theme: "dark"})
	got := captureNotices(a)
	beeps := 0
	a.beep = func() { beeps++ }
	a.isForeground = func() bool { return false }
	call := approval.Call{Name: "fetch_url", Arguments: `{"url":"http://127.0.0.1/x"}`}

	a.notifyApproval(call)
	if len(*got) != 1 || !(*got)[0].n.Silent || beeps != 1 {
		t.Fatalf("default: %d notices, %d beeps, %+v", len(*got), beeps, *got)
	}

	// Banners off, sound on: no banner, a beep.
	*got = nil
	a.cfg.Notify = boolPtr(false)
	a.notifyApproval(call)
	if len(*got) != 0 || beeps != 2 {
		t.Fatalf("banners off: %d notices, %d beeps", len(*got), beeps)
	}

	// Both off: neither.
	*got = nil
	a.cfg.Sound = boolPtr(false)
	a.notifyApproval(call)
	if len(*got) != 0 || beeps != 2 {
		t.Fatalf("both off: %d notices, %d beeps", len(*got), beeps)
	}

	// Sound off, banners on: a banner with no sound.
	a.cfg.Notify = boolPtr(true)
	a.notifyApproval(call)
	if len(*got) != 1 || !(*got)[0].n.Silent || beeps != 2 {
		t.Fatalf("sound off: %d notices, %d beeps, %+v", len(*got), beeps, *got)
	}
}

// TestTestNotification checks the test button follows the form's switches
// before they are saved: banner with sound, silent banner, beep only, and
// nothing when both are off.
func TestTestNotification(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "m", Theme: "dark"})
	got := captureNotices(a)
	beeps := 0
	a.beep = func() { beeps++ }

	a.testNotice()
	if len(*got) != 1 || (*got)[0].n.ID != noticeTest || !(*got)[0].n.Silent || beeps != 1 {
		t.Fatalf("both on: %d notices, %d beeps, %+v", len(*got), beeps, *got)
	}

	*got = nil
	a.fSound.Set(false)
	a.testNotice()
	if len(*got) != 1 || !(*got)[0].n.Silent || beeps != 1 {
		t.Fatalf("sound off: %d notices, %d beeps, %+v", len(*got), beeps, *got)
	}

	*got = nil
	a.fNotify.Set(false)
	a.testNotice()
	if len(*got) != 0 || beeps != 1 {
		t.Fatalf("both off: %d notices, %d beeps", len(*got), beeps)
	}

	a.fSound.Set(true)
	a.testNotice()
	if len(*got) != 0 || beeps != 2 {
		t.Fatalf("banners off: %d notices, %d beeps", len(*got), beeps)
	}
}

// TestOpenAtLoginSync checks the login entry is written again at startup
// only when the setting is on and the system no longer starts yy at login.
func TestOpenAtLoginSync(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "m", Theme: "dark"})
	state, calls := false, 0
	a.openAtLogin = func() bool { return state }
	a.setOpenAtLogin = func(open bool) error {
		state = open
		calls++
		return nil
	}

	// Off: nothing is written.
	a.syncOpenAtLogin()
	if calls != 0 {
		t.Fatalf("sync with the setting off wrote %d times", calls)
	}

	// On and missing: written again.
	a.cfg.OpenAtLogin = boolPtr(true)
	a.syncOpenAtLogin()
	if calls != 1 || !state {
		t.Fatalf("sync with the entry missing: %d calls, state %v", calls, state)
	}

	// On and present: left alone.
	a.syncOpenAtLogin()
	if calls != 1 {
		t.Fatalf("sync with the entry present wrote %d times, want 1", calls)
	}
}
