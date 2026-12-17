package app

import "time"

// pinToEndSoon scrolls the thread to its end once the list has laid out what
// was just added. ScrollToEnd in the handler that adds a turn only sees the
// rows of the last layout, so the new turn stays below the view until the
// next scroll; a run that streams calls pinToEnd again anyway, but a command
// answer has no run to do it.
func (a *app) pinToEndSoon() {
	if a.c == nil || a.pinPending {
		return
	}
	a.pinPending = true
	a.c.After(20*time.Millisecond, func() {
		a.pinPending = false
		if a.pinned && a.list != nil && a.list.Valid() {
			a.list.ScrollToEnd()
		}
	})
}
