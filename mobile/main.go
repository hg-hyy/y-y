// Command yyremote is the phone client of yy's remote control: it pairs
// with a desktop yy over the local network (or Tailscale), lists the chats
// of the remote workspace, sends prompts, follows a turn's events, and
// answers approvals and questions. It is built for Android with MyGo; the
// same code runs on the desktop for development.
package main

import (
	"log"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func main() {
	a := newApp()
	mygo.App.WhenReady(func() {
		a.win = mygo.NewWindow(mygo.WindowOptions{
			Title:   "yy 远程",
			Width:   420,
			Height:  800,
			Content: ui.View(a.view),
		})
		// After the window exists, so the saved appearance has an app to
		// apply to.
		a.loadState()
		if !a.connectSaved() {
			a.screen.Set("pair")
		}
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
