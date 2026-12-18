package platform

import "github.com/egoist/mygo"

// Hooks are the app's callbacks for the quit events mygo raises, so the
// platform layer can install the handlers without knowing the app.
type Hooks struct {
	// BeforeQuit runs as yy is asked to quit, before its windows close; it
	// may cancel the quit (e.g. unsaved edits) and run it again later.
	BeforeQuit func(e *mygo.QuitEvent)
	// WillQuit runs once the quit goes ahead: release timers, locks,
	// shortcuts and the tray icon here.
	WillQuit func()
	// QuitCanceled runs when a quit was stopped, so the app keeps running.
	QuitCanceled func()
}

// InstallQuitHooks registers h with mygo's quit events.
func InstallQuitHooks(h Hooks) {
	if h.BeforeQuit != nil {
		mygo.App.OnBeforeQuit(h.BeforeQuit)
	}
	if h.WillQuit != nil {
		mygo.App.OnWillQuit(func(*mygo.QuitEvent) { h.WillQuit() })
	}
	if h.QuitCanceled != nil {
		mygo.App.OnQuitCanceled(h.QuitCanceled)
	}
}
