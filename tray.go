package main

import (
	_ "embed"

	"github.com/egoist/mygo"
)

// trayIcon is the icon of the notification area, drawn with the app's.
//
//go:embed resources/tray.png
var trayIcon []byte

// setUpTray puts yy in the notification area, so that closing the window
// leaves it running, and the icon brings it back.
func (a *app) setUpTray() {
	menu := mygo.NewMenu([]*mygo.MenuItem{
		{Label: "Open yy", Click: func(*mygo.MenuItem, *mygo.Window) { a.showWindow() }},
		{Label: "New chat", Click: func(*mygo.MenuItem, *mygo.Window) {
			a.showWindow()
			a.newChat()
		}},
		mygo.Separator(),
		{Label: "Quit yy", Click: func(*mygo.MenuItem, *mygo.Window) { a.quit() }},
	})
	tray, err := mygo.NewTray(mygo.TrayOptions{
		ID:      "yy",
		Icon:    trayIcon,
		ToolTip: "yy",
		Menu:    menu,
	})
	if err != nil {
		// Without a tray the window closes as any window does; the app
		// works all the same.
		return
	}
	a.tray = tray
	tray.OnClick(a.showWindow)
}

// showWindow brings the window back, from the tray or wherever it went.
func (a *app) showWindow() {
	if a.win == nil {
		return
	}
	a.win.Show()
	a.win.Focus()
}

// quit ends yy for good: the window closes rather than hiding, and the icon
// leaves the notification area with it.
func (a *app) quit() {
	a.quitting = true
	a.dropTray()
	mygo.App.Quit()
}

// setUpQuit takes the icon down however yy is asked to quit, not only from its
// menu: a tray icon left behind stays as a ghost in the notification area until
// the shell happens to look at that corner again.
func (a *app) setUpQuit() {
	mygo.App.OnWillQuit(func(*mygo.QuitEvent) { a.dropTray() })
	// The window refused to close, or something else stopped the quit: yy is
	// still running, and its window closes to the tray as before.
	mygo.App.OnQuitCanceled(func() { a.quitting = false })
}

// dropTray removes the icon, once.
func (a *app) dropTray() {
	if a.tray == nil {
		return
	}
	a.tray.Destroy()
	a.tray = nil
}
