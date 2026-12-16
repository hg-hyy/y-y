// yy is a desktop agent: a window MyGo draws itself, an agent from Microsoft
// Agent Framework for Go, and an OpenAI-compatible model behind both.
//
//	go run .
package main

import (
	"log"
	"os"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"yy/internal/mcp"
)

// minWidth is the narrowest yy goes: the list of chats, the room the composer
// needs for its buttons, the panel at its narrowest, and the line between them.
const minWidth = 252 + 500 + 280 + 1

func main() {
	app := mygo.App
	// The name decides where the app keeps its data.
	app.SetName("yy")
	// `yy mcp ...` is a command line tool: it prints to the console and exits
	// before a window or the single-instance lock exists.
	if len(os.Args) > 1 && os.Args[1] == "mcp" {
		os.Exit(mcp.RunCLI(os.Args[2:], os.Stdout, os.Stderr))
	}
	// `yy -p ...` is headless too: it runs one prompt through the same core
	// the window uses and prints the answer, without creating a window or
	// taking the single-instance lock.
	cfg := loadConfig()
	if headlessArgs(os.Args[1:]) {
		ensureHeadlessStdio()
	}
	if code := runHeadless(os.Args[1:], os.Stdin, os.Stdout, os.Stderr, cfg); code >= 0 {
		os.Exit(code)
	}

	a := newApp(cfg)
	a.quitter = func() { app.Quit() }
	// One yy at a time: a second launch brings the running window forward,
	// rather than starting a process of its own, with an icon of its own in
	// the notification area.
	if !app.RequestSingleInstanceLock() {
		return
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
		a.win = mygo.NewWindow(mygo.WindowOptions{
			Title:           "yy",
			Width:           1200,
			Height:          760,
			MinWidth:        minWidth,
			MinHeight:       520,
			TitleBarStyle:   mygo.TitleBarHidden,
			TitleBarHeight:  48,
			BackgroundColor: background,
			// yy stays where the other windows are: it is an app to work in,
			// not a HUD over them.
			AlwaysOnTop: false,
			Content:     ui.View(a.view),
		})
		// The view was built before the window existed, so its effect on the
		// theme drew no controls: draw them now, and on every change after.
		a.syncWindowButtons(dark)
		// Closing the window leaves yy in the notification area, where the
		// icon brings it back.
		a.setUpTray()
		a.win.OnClose(func(e *mygo.CloseEvent) {
			if !staysInTray(a.tray != nil, a.quitting) {
				return
			}
			e.PreventDefault()
			a.win.Hide()
		})
		// Whatever asked yy to quit, its icon goes with it: a tray icon left
		// behind stays as a ghost in the notification area until the shell
		// happens to look at it again.
		a.setUpQuit()
	})
	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
