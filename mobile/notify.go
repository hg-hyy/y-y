package main

import (
	"strings"

	"github.com/egoist/mygo"
)

// note is one local notification the app wants to show while it is in the
// background: a finished turn, a pending approval or question, an
// interruption, or an error.
type note struct {
	kind  string // done | approval | interrupt | error
	title string
	body  string
	sid   string // chat the notification is about
}

// notifyNoteID names the notification for kind and chat so a tap can find
// the chat again, also after the system restarted the app.
func noteID(kind, sid string) string { return "yy-" + kind + "-" + sid }

// sidFromNoteID recovers the chat id from a notification id.
func sidFromNoteID(id string) string {
	if !strings.HasPrefix(id, "yy-") {
		return ""
	}
	rest := strings.TrimPrefix(id, "yy-")
	i := strings.Index(rest, "-")
	if i < 0 {
		return ""
	}
	return rest[i+1:]
}

// notify shows a local notification when the app is not in front, so a
// turn that finishes, asks for approval or fails while the phone shows
// another app still reaches the person. The app's short background window
// (Power.KeepRunning) is what lets the event stream deliver the event that
// triggers it; taps open the chat.
func (a *app) notify(kind, title, body, sid string) {
	if a.foreground.Load() {
		return
	}
	if a.noteFn != nil {
		a.noteFn(note{kind: kind, title: title, body: body, sid: sid})
		return
	}
	if a.win == nil {
		return
	}
	if !mygo.NotificationsSupported() {
		return
	}
	n := mygo.NewNotification(mygo.NotificationOptions{
		ID:    noteID(kind, sid),
		Title: title,
		Body:  body,
		Group: "yy",
	})
	_ = n.Show()
}

// acquireKeep holds a KeepRunning request while a turn runs: after the app
// leaves the screen the phone keeps it alive for a short window (about
// three minutes on Android, thirty seconds on iOS), long enough for the
// stream and a local notification.
func (a *app) acquireKeep() {
	a.keepMu.Lock()
	defer a.keepMu.Unlock()
	if a.keepStop != nil {
		return
	}
	start := a.keepFn
	if start == nil {
		if a.win == nil {
			return
		}
		start = mygo.Power.KeepRunning
	}
	if stop := start("yy 正在处理任务"); stop != nil {
		a.keepStop = stop
	}
}

// releaseKeep lets the phone suspend the app once no turn is running.
func (a *app) releaseKeep() {
	a.keepMu.Lock()
	stop := a.keepStop
	a.keepStop = nil
	a.keepMu.Unlock()
	if stop != nil {
		stop()
	}
}
