// The cancel functions of the turns in flight: one per chat, so stopping or
// deleting a chat cancels that chat's run and no other.
package app

import "context"

// setCancel records the cancel of the turn in flight in chat conv, so stop,
// delete and the background stop button cancel that chat's run and no other.
func (a *app) setCancel(conv int, cancel context.CancelFunc) {
	if a.cancels == nil {
		a.cancels = map[int]context.CancelFunc{}
	}
	a.cancels[conv] = cancel
}

// clearCancel forgets the cancel of a chat's finished turn.
func (a *app) clearCancel(conv int) {
	delete(a.cancels, conv)
}

// cancelRun stops the turn in flight in chat conv, when there is one.
func (a *app) cancelRun(conv int) {
	if cancel := a.cancels[conv]; cancel != nil {
		cancel()
	}
}
