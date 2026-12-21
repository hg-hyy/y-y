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
	if a.c == nil {
		a.postMu.Lock()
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
	a.c.Post(fn)
}

// flushPosted runs the updates queued before the window context existed, in
// the order they were posted.
func (a *app) flushPosted() {
	if a.c == nil {
		return
	}
	a.postMu.Lock()
	backlog := a.postBacklog
	a.postBacklog = nil
	a.postMu.Unlock()
	for _, fn := range backlog {
		fn()
	}
}
