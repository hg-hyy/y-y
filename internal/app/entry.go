// yy is a desktop agent: a window MyGo draws itself, an agent from Microsoft
// Agent Framework for Go, and an OpenAI-compatible model behind both.
//
//	go run ./cmd/yy
package app

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"runtime/debug"
	"yy/internal/platform"
	"yy/internal/yyhome"

	"github.com/egoist/mygo"

	"yy/internal/applog"
	"yy/internal/mcp"
	yyskills "yy/internal/skills"
)

// minWidth is the narrowest yy goes: the list of chats, the room the composer
// needs for its buttons, the panel at its narrowest (its tabs beside the
// window's controls), and the line between them.
const minWidth = 252 + chatMinWidth + minPanelWidth + 1

// appUserModelID is the name the Windows shell files yy's taskbar button,
// jump list and Task Manager group under; it is mygo.json's identifier, the
// name the installed app registers under.
const appUserModelID = "app.yy.desktop"

func Main(args []string) int {
	_ = applog.Init()
	defer applog.Close()
	// A crash leaves a trace in the log before the window goes away.
	defer func() {
		if r := recover(); r != nil {
			applog.Printf("panic: %v\n%s", r, debug.Stack())
			panic(r)
		}
	}()
	app := mygo.App
	// The name decides where the app keeps its data.
	app.SetName("yy")
	// The shell fixes a process's AppUserModelID the first time it sees a
	// window, a tray icon or a notification; without one it derives an id
	// from the exe's path and Task Manager shows that id (a long hex
	// string) as the group's name. Naming yy here, before any of them
	// exist, gives the group its own name on every machine.
	if err := platform.SetAppUserModelID(appUserModelID); err != nil {
		applog.Printf("app id not set: %v", err)
	}
	// A low-integrity launch (a sandboxed shell) cannot write mygo's own
	// folders under %APPDATA% and %LOCALAPPDATA%: keep them in the low
	// profile, beside yy's own data there.
	if yyhome.LowIntegrity() {
		if dir, err := yyhome.Dir(); err == nil {
			for _, p := range []struct {
				name mygo.PathName
				sub  string
			}{{mygo.PathUserData, "mygo"}, {mygo.PathCache, "mygo"}, {mygo.PathLogs, "logs"}} {
				target := filepath.Join(dir, p.sub)
				_ = os.MkdirAll(target, 0o700)
				app.SetPath(p.name, target)
			}
		}
	}
	// The window's position and size live in the person's yy folder, beside
	// config.json, rather than in mygo's own data folder.
	app.SetWindowStateStore(windowStateStore{})
	// `yy eval ...` runs the golden evaluation cases read-only through the
	// scripted runner the test suite uses: it prints the report as JSON and
	// exits 0 when every case passed, before a window or the single-instance
	// lock exists.
	if len(args) > 0 && args[0] == "eval" {
		platform.EnsureHeadlessStdio()
		return RunEvalCLI(args[1:], os.Stdout, os.Stderr)
	}
	// `yy mcp ...` is a command line tool: it prints to the console and exits
	// before a window or the single-instance lock exists.
	if len(args) > 0 && args[0] == "mcp" {
		platform.EnsureHeadlessStdio()
		return mcp.RunCLI(args[1:], os.Stdout, os.Stderr)
	}
	// `yy skill ...` installs, lists and removes the person's skills under
	// %USERPROFILE%\.yy\skills, also before any window exists.
	if len(args) > 0 && (args[0] == "skill" || args[0] == "skills") {
		platform.EnsureHeadlessStdio()
		return yyskills.RunCLI(args[1:], os.Stdout, os.Stderr)
	}
	// `yy --version` prints the build version and exits.
	if len(args) > 0 && (args[0] == "--version" || args[0] == "-version" || args[0] == "version") {
		platform.EnsureHeadlessStdio()
		fmt.Fprintln(os.Stdout, "yy "+Version)
		return 0
	}
	// `yy smoke --csv <file> --xlsx <file>` checks the built app's table paths
	// headlessly for the release smoke script, before any window exists.
	if len(args) > 0 && args[0] == "smoke" {
		platform.EnsureHeadlessStdio()
		return runSmokeCLI(args[1:], loadConfig(), os.Stdout, os.Stderr)
	}
	// `yy -p ...` is headless too: it runs one prompt through the same core
	// the window uses and prints the answer, without creating a window or
	// taking the single-instance lock.
	cfg := loadConfig()
	if headlessArgs(args) {
		platform.EnsureHeadlessStdio()
	}
	if code := runHeadless(args, os.Stdin, os.Stdout, os.Stderr, cfg); code >= 0 {
		return code
	}

	applog.Printf("yy %s starting (model %s)", Version, cfg.Model)
	platform.PrepareNativeTerminal()
	a := newApp(cfg)
	defer a.closeTerminalsOnly()
	a.quitter = func() { app.Quit() }
	a.forceExit = func() { app.Exit(0) }
	// One yy at a time: a second launch brings the running window forward,
	// rather than starting a process of its own, with an icon of its own in
	// the notification area.
	if !app.RequestSingleInstanceLock() {
		return 0
	}
	app.OnSecondInstance(func([]string, string) { a.showWindow() })
	app.WhenReady(func() {
		// The window's own background, behind the first frame, and the window
		// controls drawn over it: the theme's.
		dark, background := true, "#08080A"
		switch a.cfg.Theme {
		case "light":
			dark, background = false, "#EFEFF2"
		case "system":
			if !mygo.Theme.IsDark() {
				dark, background = false, "#EFEFF2"
			}
		}
		// Started by the login item, yy waits in the notification area
		// rather than covering the desktop.
		hidden := mygo.App.WasOpenedAtLogin()
		opts := a.windowOptions(background)
		opts.Hidden = hidden
		registerArtifactScheme()
		a.win = mygo.NewWindow(opts)
		// The login item and the alert sound are reached through mygo.
		a.setOpenAtLogin = mygo.App.SetOpenAtLogin
		a.openAtLogin = mygo.App.OpenAtLogin
		a.beep = mygo.Shell.Beep
		a.revealItem = mygo.Shell.RevealItem
		a.openFolder = openFolderInOS
		// The login entry names the executable by its path: a moved copy,
		// or an entry switched off in Task Manager, is written again while
		// the setting is on.
		a.syncOpenAtLogin()
		// From here the layout is kept in config.json as it changes.
		a.rememberLayout = true
		// Notifications tell the person a reply is ready, a tool call waits,
		// or the model asked a question while the window is out of sight; a
		// click on one brings yy back.
		a.notifier = showNotification
		a.isForeground = func() bool {
			return a.win != nil && a.win.IsVisible() && !a.win.IsMinimized() && a.win.IsFocused()
		}
		// What the person has seen in the window need not wait in the
		// notification center.
		mygo.App.OnDidBecomeActive(func() { mygo.ClearNotifications() })
		// The system-wide keys work from any program; a key that could not
		// be registered is named in the settings.
		a.registerShortcut = mygo.GlobalShortcut.Register
		a.unregisterShortcut = mygo.GlobalShortcut.Unregister
		a.applyGlobalShortcuts()
		a.reportShortcutIssues()
		// The view was built before the window existed, so its effect on the
		// theme drew no controls: draw them now, and on every change after.
		a.syncWindowButtons(dark)
		// Closing the window leaves yy in the notification area, where the
		// icon brings it back.
		a.setUpTray()
		// Started at login with no tray icon to bring it back from, the
		// window shows rather than hiding for good.
		if hidden && a.tray == nil {
			a.showWindow()
		}
		// An update that failed to start was put back before the window
		// opened: say so once, and then look for the next one in the
		// background.
		a.reportRolledBack()
		a.reportAuditBreak()
		a.reportToolsTrimmed()
		if a.cfg.checkUpdates() {
			a.autoCheckUpdates()
		}
		a.win.OnClose(func(e *mygo.CloseEvent) {
			if staysInTray(a.tray != nil, a.quitting) {
				e.PreventDefault()
				a.win.Hide()
				return
			}
			// A quit already agreed to in the unsaved-edits question goes
			// through without asking again.
			if !a.quitting {
				if dirty := a.dirtyDocs(); len(dirty) > 0 {
					e.PreventDefault()
					a.askDiscardDocs(dirty, a.quitNow)
					return
				}
			}
			a.closeTerminalsOnly()
		})
		// Whatever asked yy to quit, its icon goes with it: a tray icon left
		// behind stays as a ghost in the notification area until the shell
		// happens to look at it again.
		a.setUpQuit()
	})
	if err := app.Run(); err != nil {
		applog.Printf("window stopped with error: %v", err)
		log.Print(err)
		return 1
	}
	applog.Printf("yy %s exited", Version)
	return 0
}
