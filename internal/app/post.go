package app

import "yy/internal/applog"

// maxPostBacklog bounds the updates kept while the window context is not
// ready yet; older than that are dropped and counted in the log.
const maxPostBacklog = 256

// post runs fn in the window, on the main thread. Before the window context
// exists (startup, headless setup) the update is kept in a bounded backlog
// and run in order once the window is ready, instead of being lost.
func (a *app) post(fn func()) {
	if fn == nil {
		return
	}
	// The window context is written by view() on the window's thread while
	// background reads call post, so it is read under the same lock.
	a.postMu.Lock()
	c := a.c
	if c == nil {
		if len(a.postBacklog) >= maxPostBacklog {
			a.postBacklog = a.postBacklog[1:]
			a.postDropped++
			if a.postDropped == 1 || a.postDropped%50 == 0 {
				applog.Printf("updates posted before the window was ready: dropped %d oldest", a.postDropped)
			}
		}
		a.postBacklog = append(a.postBacklog, fn)
		a.postMu.Unlock()
		return
	}
	a.postMu.Unlock()
	c.Post(fn)
}

// flushPosted runs the updates queued before the window context existed, in
// the order they were posted.
func (a *app) flushPosted() {
	a.postMu.Lock()
	if a.c == nil {
		a.postMu.Unlock()
		return
	}
	backlog := a.postBacklog
	a.postBacklog = nil
	a.postMu.Unlock()
	for _, fn := range backlog {
		fn()
	}
}
