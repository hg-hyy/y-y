package app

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
		{Label: tr("Open yy", "打开 yy"), Click: func(*mygo.MenuItem, *mygo.Window) { a.showWindow() }},
		{Label: tr("New chat", "新聊天"), Click: func(*mygo.MenuItem, *mygo.Window) {
			a.showWindow()
			a.newChat()
		}},
		mygo.Separator(),
		{Label: tr("Check for updates…", "检查更新…"), Click: func(*mygo.MenuItem, *mygo.Window) {
			a.showWindow()
			a.openSettingsOn(settingsUpdateTab)
		}},
		mygo.Separator(),
		{Label: tr("Quit yy", "退出 yy"), Click: func(*mygo.MenuItem, *mygo.Window) { a.quit() }},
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

// refreshTray rebuilds the tray menu after a language change.
func (a *app) refreshTray() {
	if a.tray == nil {
		return
	}
	a.dropTray()
	a.setUpTray()
}

// showWindow brings the window back, from the tray or wherever it went.
func (a *app) showWindow() {
	if a.win == nil {
		return
	}
	if a.win.IsMinimized() {
		a.win.Restore()
	}
	a.win.Show()
	a.win.Focus()
}

// staysInTray says whether a window close is a hide rather than a quit: while
// yy has an icon and no quit is under way, the window goes to the tray.
func staysInTray(hasTray, quitting bool) bool { return hasTray && !quitting }

// quit asks mygo to end yy. The hooks in setUpQuit do the rest: the window
// closes for good and the icon leaves the notification area with it.
func (a *app) quit() {
	mygo.App.Quit()
}

// setUpQuit takes the icon down however yy is asked to quit, not only from its
// menu: a tray icon left behind stays as a ghost in the notification area until
// the shell happens to look at that corner again.
func (a *app) setUpQuit() {
	// mygo asks windows to close before it fires OnWillQuit. Our OnClose
	// hides the window unless the quit is marked, so mark it here, before any
	// window is asked: a quit the system started (a signal, End task, logoff)
	// would otherwise be cancelled and the icon would outlive it.
	mygo.App.OnBeforeQuit(func(*mygo.QuitEvent) { a.quitting = true })
	mygo.App.OnWillQuit(func(*mygo.QuitEvent) {
		a.flushLayout()
		a.releaseGlobalShortcuts()
		a.releaseSessionLocks()
		a.closeTerminalsOnly()
		a.dropTray()
	})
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
