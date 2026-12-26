// Session folder locks and the transcript store they guard: the window locks
// only the chat on show or running, so `yy -c` can continue any other chat.
package app

import (
	"fmt"
	"os"
	"path/filepath"

	"yy/internal/applog"
	"yy/internal/session"
	"yy/internal/transcript"
)

// lockChat finds the chat's transcript folder and takes this process's lock
// on it when the chat is not locked here yet.
func (a *app) lockChat(c *conversation) (string, error) {
	if c.sid == "" {
		c.sid = newSessionID(c.id)
	}
	dir, err := transcript.SessionDir(c.sid)
	if err != nil {
		return "", fmt.Errorf("could not find the sessions folder: %w", err)
	}
	if c.lock == nil {
		lock, lerr := session.Acquire(dir)
		if lerr != nil {
			return "", lerr
		}
		c.lock = lock
	}
	return dir, nil
}

// ensureStore opens the chat's transcript folder, making it the first time a
// message is sent in the chat. The chat is locked for this process while it
// is on show or running: another yy process (the window and `yy -c`, or two
// headless runs) gets a clear "open in another process" error instead of
// both writing the same transcript.
func (a *app) ensureStore(c *conversation) *transcript.Store {
	if c == nil {
		return nil
	}
	hadLock := c.lock != nil
	dir, err := a.lockChat(c)
	if err != nil {
		c.storeErr = err
		return nil
	}
	if c.store != nil && hadLock {
		c.storeErr = nil
		return c.store
	}
	// The chat was left and locked again: reread its transcript, so a turn
	// another process wrote while the chat was unlocked is not overwritten.
	st, err := transcript.Open(dir)
	if err != nil {
		c.storeErr = fmt.Errorf("could not open the chat's transcript folder %s: %w", dir, err)
		return nil
	}
	c.storeErr = nil
	c.store = st
	st.SetMeta(func(m *transcript.Meta) { a.fillMeta(c, m) })
	c.meta, c.hasMeta = st.MetaCopy(), true
	return st
}

// storeErrorText says why a chat's transcript folder could not be opened:
// the lock held by another process, or the folder error.
func storeErrorText(c *conversation, fallback string) string {
	if c != nil && c.storeErr != nil {
		return c.storeErr.Error()
	}
	return fallback
}

// releaseStoreLock lets go of a chat's folder lock while keeping its loaded
// turns: a chat that is neither on show nor running does not keep `yy -c`
// from continuing it.
func releaseStoreLock(c *conversation) {
	if c != nil && c.lock != nil {
		_ = c.lock.Release()
		c.lock = nil
	}
}

// releaseInactiveLocks lets go of the locks of every chat that is neither on
// show nor running.
func (a *app) releaseInactiveLocks() {
	if a == nil || a.convs == nil {
		return
	}
	for _, c := range a.convs.Peek() {
		if c != nil && c != a.cur && !c.busy && c.lock != nil {
			releaseStoreLock(c)
		}
	}
}

// releaseDoneLock lets go of a chat's lock once a background run ends.
func releaseDoneLock(c, cur *conversation) {
	if c != nil && c != cur && !c.busy {
		releaseStoreLock(c)
	}
}

// releaseSessionLocks lets go of every chat folder lock this process holds,
// at exit or when a test's app is torn down.
func (a *app) releaseSessionLocks() {
	if a == nil || a.convs == nil {
		return
	}
	a.stopAutoWorklogs(false)
	a.cancelAllTasks()
	for _, c := range a.convs.Peek() {
		if c != nil && c.lock != nil {
			_ = c.lock.Release()
			c.lock = nil
		}
	}
}

// closeStore releases a chat's store lock, as deleting the chat does.
func closeStore(c *conversation) {
	if c == nil {
		return
	}
	if c.store != nil {
		// Keep the meta the store held, so the sidebar meter of a chat
		// without a store still shows what was last written.
		c.meta, c.hasMeta = c.store.MetaCopy(), true
	}
	releaseStoreLock(c)
	c.store = nil
}

// hydrate loads a chat's turns from its transcript the first time it is
// opened, so a chat restored at startup shows its history again. A chat
// opened again after being left takes its lock while it is on show, and
// rereads its transcript when another process changed it in between.
func (a *app) hydrate(c *conversation) {
	if c == nil {
		return
	}
	if c.hydrated {
		if c.lock == nil && (c.store != nil || a.hasTranscript(c)) {
			before := 0
			if c.store != nil {
				before = len(c.store.ItemsCopy())
			}
			st := a.ensureStore(c)
			if st == nil {
				c.store = nil
				return
			}
			if before != len(st.ItemsCopy()) {
				c.turns = a.turnsFromStore(c, st)
			}
		}
		return
	}
	c.hydrated = true
	if !a.hasTranscript(c) {
		return
	}
	st := a.ensureStore(c)
	if st == nil {
		return
	}
	c.turns = a.turnsFromStore(c, st)
}

// persistMeta writes the chat's name, project and pinning into its
// meta.json, when the chat has a folder on disk already. A chat that is not
// locked here takes the lock just for this write and lets it go again, so
// renaming or pinning a chat in the list does not keep it locked.
func (a *app) persistMeta(c *conversation) {
	if c == nil {
		return
	}
	if c.store != nil && c.lock != nil {
		c.store.SetMeta(func(m *transcript.Meta) { a.fillMeta(c, m) })
		c.meta, c.hasMeta = c.store.MetaCopy(), true
		return
	}
	if c.sid == "" {
		return
	}
	dir, err := transcript.SessionDir(c.sid)
	if err != nil {
		return
	}
	if c.store == nil {
		if _, err := os.Stat(filepath.Join(dir, "meta.json")); err != nil {
			return
		}
	}
	lock, err := session.Acquire(dir)
	if err != nil {
		// Another process is running this chat: leave its meta alone.
		applog.Printf("chat %s meta not written: %v", c.sid, err)
		return
	}
	defer func() { _ = lock.Release() }()
	st, err := transcript.Open(dir)
	if err != nil {
		applog.Printf("chat %s meta not written: %v", c.sid, err)
		return
	}
	st.SetMeta(func(m *transcript.Meta) { a.fillMeta(c, m) })
	c.meta, c.hasMeta = st.MetaCopy(), true
}
