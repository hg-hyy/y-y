// Session folder locks and the transcript store they guard: the window locks
// only the chat on show or running, so `yy -c` can continue any other chat.
package app

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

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
	a.syncStoreMeta(c, st)
	c.meta, c.hasMeta = st.MetaCopy(), true
	return st
}

// syncStoreMeta writes the chat's current name, place and model into the
// store's meta when they differ from what it already carries. Writing
// meta.json signs and fsyncs it, so a chat opened again with nothing changed
// skips the write instead of paying for it on every switch.
func (a *app) syncStoreMeta(c *conversation, st *transcript.Store) {
	if c == nil || st == nil {
		return
	}
	cur := st.MetaCopy()
	want := cur
	a.fillMeta(c, &want)
	if want == cur {
		return
	}
	st.SetMeta(func(m *transcript.Meta) { a.fillMeta(c, m) })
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

// asyncHydrateTurns is the stored turn count from which a cold open reads
// the chat's transcript in the background. Reading one is a few dozen
// milliseconds of file I/O, JSON parsing, meta signing and turn building:
// on the window's thread that is many dropped 120Hz frames. Smaller chats
// (and chats whose meta carries no turn count) still open with their turns
// ready on the first frame; reading those is bounded and quick.
const asyncHydrateTurns = 8

// hydrate loads a chat's turns from its transcript the first time it is
// opened, so a chat restored at startup shows its history again. A chat
// opened again after being left takes its lock while it is on show, and
// rereads its transcript when another process changed it in between. A long
// chat's first open runs in the background (startHydrate): the window shows
// the chat at once and fills its turns when they land.
func (a *app) hydrate(c *conversation) {
	if c == nil {
		return
	}
	// A chat with a run in flight keeps the live turns it holds: rebuilding
	// them from the transcript would replace the streaming answer with a
	// finished copy and drop its loading state.
	if c.busy || c.isRunning() {
		c.hydrated = true
		return
	}
	if c.hydrating {
		// A background read is already on its way; keep what the chat shows
		// until it lands.
		return
	}
	if c.hydrated || (c.store != nil && c.lock == nil && c.store.Unchanged()) {
		a.hydrateWarm(c)
		return
	}
	c.hydrated = true
	if c.hasMeta && c.meta.Turn >= asyncHydrateTurns {
		a.startHydrate(c)
		return
	}
	a.hydrateSmall(c)
}

// hydrateWarm handles a chat whose store or turns are already in memory: a
// switch back keeps the loaded store and turns and only takes the lock
// again, or rebuilds them when another process changed the transcript on
// disk. It reads the transcript only in that changed case, so it stays a
// bounded warm path rather than a first open.
func (a *app) hydrateWarm(c *conversation) {
	if c.store != nil && c.lock == nil && c.store.Unchanged() {
		// The transcript is exactly what the loaded store last read or wrote:
		// keep the store and its turns and only take the lock again, so a
		// switch back does not reread and reparse the whole transcript. A
		// command's local notice is not in the transcript, so turns holding
		// one are rebuilt from the store instead of kept.
		if hasLocalTurns(c.turns) {
			c.turns = a.turnsFromStore(c, c.store)
		}
		if _, err := a.lockChat(c); err != nil {
			c.storeErr = err
			c.store = nil
			return
		}
		c.storeErr = nil
		a.syncStoreMeta(c, c.store)
		c.hydrated = true
		return
	}
	// An idle chat whose transcript changed on disk is rebuilt from it when
	// it comes back on show: keeping the in-memory turns would also keep
	// transient command replies (for example the "/stop" exchange) that the
	// transcript never recorded.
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
			if before != len(st.ItemsCopy()) || hasLocalTurns(c.turns) {
				c.turns = a.turnsFromStore(c, st)
			}
		}
	}
}

// hydrateSmall opens a short chat's transcript on the window's thread: at
// most asyncHydrateTurns-1 stored turns, a bounded read that keeps short
// chats opening with their turns on the first frame.
func (a *app) hydrateSmall(c *conversation) {
	if !a.hasTranscript(c) {
		return
	}
	st := a.ensureStore(c)
	if st == nil {
		return
	}
	c.turns = a.turnsFromStore(c, st)
}

// startHydrate opens a long chat's transcript in the background: it takes
// the session lock, opens and parses the transcript and writes the chat's
// meta when it changed, then lands the store through post while the chat's
// generation is still the one it started with. The window's thread does none
// of that I/O, so the frame that opens the chat stays inside one 120Hz
// refresh; the turns are rebuilt from the store on the window's thread when
// it lands, because the turn signals belong to the UI's reactive graph.
func (a *app) startHydrate(c *conversation) {
	if c.sid == "" {
		return
	}
	c.hydSeq++
	seq := c.hydSeq
	c.hydrating = true
	sid := c.sid
	view := hydrateView{conv: c.id, began: c.began, root: a.chatRoot(c), worktree: c.worktree}
	want := transcript.Meta{}
	a.fillMeta(c, &want)
	go func() {
		var lock *session.Lock
		var st *transcript.Store
		var openErr error
		dir, derr := transcript.SessionDir(sid)
		if derr != nil {
			openErr = fmt.Errorf("could not find the sessions folder: %w", derr)
		} else if lock, openErr = session.Acquire(dir); openErr == nil {
			if st, openErr = transcript.Open(dir); openErr != nil {
				openErr = fmt.Errorf("could not open the chat's transcript folder %s: %w", dir, openErr)
				st = nil
			}
		}
		if st != nil {
			if cur := st.MetaCopy(); cur != want {
				st.SetMeta(func(m *transcript.Meta) { *m = want })
			}
		}
		a.post(func() {
			a.landHydrate(c, seq, lock, st, view, openErr)
		})
	}()
}

// landHydrate stores a background cold open's result, unless the chat was
// given a store since (a message was sent, it was cleared), deleted or
// opened again: then the read is dropped and the lock it took let go. It
// runs on the window's thread, where the turns are rebuilt from the store.
func (a *app) landHydrate(c *conversation, seq int, lock *session.Lock, st *transcript.Store, view hydrateView, err error) {
	if c == nil {
		if lock != nil {
			_ = lock.Release()
		}
		return
	}
	if c.hydSeq != seq || c.deleted {
		if lock != nil {
			_ = lock.Release()
		}
		return
	}
	if c.store != nil {
		// A message was sent or the chat was cleared while the read was on
		// its way: that path opened the store itself, so drop this read.
		c.hydrating = false
		if lock != nil {
			_ = lock.Release()
		}
		return
	}
	c.hydrating = false
	if err != nil {
		if lock != nil {
			_ = lock.Release()
		}
		c.storeErr = err
		return
	}
	c.storeErr = nil
	c.lock = lock
	c.store = st
	c.meta, c.hasMeta = st.MetaCopy(), true
	c.turns = a.turnsFromStoreIn(view, st)
	if c != a.cur && !c.busy {
		// A chat left before its read landed keeps its store and turns but
		// not the lock, as any other chat not on show.
		releaseStoreLock(c)
	}
	if a.cur == c {
		a.turns.Set(c.turns)
		if a.c != nil {
			// The list lays the messages out before it can show their end.
			a.c.After(20*time.Millisecond, a.pinToEnd)
		}
	}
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
		a.syncStoreMeta(c, c.store)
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
	a.syncStoreMeta(c, st)
	c.meta, c.hasMeta = st.MetaCopy(), true
}

// hasLocalTurns reports whether turns holds a command's local notice,
// which the transcript never saved.
func hasLocalTurns(turns []*turn) bool {
	for _, t := range turns {
		if t != nil && t.local {
			return true
		}
	}
	return false
}
