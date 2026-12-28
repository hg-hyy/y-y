// Command yyremote is the phone client of yy's remote control: it pairs
// with a desktop yy over the local network (or Tailscale / a relay), lists
// the chats of the remote workspace, sends prompts, follows a turn's live
// events and status, shows tool steps and artifact cards, answers approvals
// and questions, switches the chat's model, and notifies in the background.
// It is built for Android with MyGo; the same code runs on the desktop for
// development.
package main

import (
	"log"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func main() {
	a := newApp()
	// A notification tapped while the app was in the background (or one of
	// an earlier run that launched it) opens the chat it is about.
	mygo.App.OnNotificationClick(func(id string) {
		sid := sidFromNoteID(id)
		if sid == "" {
			return
		}
		a.post(func() {
			a.foreground.Store(true)
			a.openSessionByID(sid)
		})
	})
	mygo.App.WhenReady(func() {
		a.win = mygo.NewWindow(mygo.WindowOptions{
			Title:   "yy 远程",
			Width:   420,
			Height:  800,
			Content: ui.View(a.view),
		})
		mygo.App.OnDidBecomeActive(func() {
			a.foreground.Store(true)
			a.post(func() {
				mygo.ClearNotifications()
				if c := a.client(); c != nil {
					switch a.screen.Peek() {
					case "sessions":
						a.refreshSessions()
					case "chat":
						a.refollowChat(a.sessionID.Peek())
					}
				}
			})
		})
		mygo.App.OnDidResignActive(func() { a.foreground.Store(false) })
		mygo.Power.OnResume(func() {
			a.post(func() {
				a.foreground.Store(true)
				if c := a.client(); c != nil {
					switch a.screen.Peek() {
					case "sessions":
						a.refreshSessions()
					case "chat":
						a.refollowChat(a.sessionID.Peek())
					}
				}
			})
		})
		// After the window exists, so the saved appearance has an app to
		// apply to.
		a.loadState()
		if !a.connectSaved() {
			a.screen.Set("pair")
		}
		// Keep the chat list in step with chats started on the desktop while
		// the list is on screen.
		go a.pollSessions()
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
