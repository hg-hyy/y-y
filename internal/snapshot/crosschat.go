// Cross-chat undo guard: snapshots are kept per chat, but the workspace they
// restore is shared. When another chat took a newer snapshot of the same
// folder (or tried to and recorded a skip marker), its turn may have created
// or changed files this snapshot does not know; restoring this snapshot
// would delete or overwrite them. The undo is refused instead.
package snapshot

import (
	"os"
	"time"
)

// otherChange is the newest change another chat made to a workspace after
// one of this chat's snapshots was taken.
type otherChange struct {
	Session string
	Turn    int
	At      time.Time
}

// otherChatAfter reports the newest snapshot or skip marker of another chat
// for the same workspace root that is newer than m, if any. A snapshot the
// other chat already undid is ignored: its changes were put back already.
func (s *Store) otherChatAfter(session string, m Meta) (otherChange, bool) {
	if s == nil || s.Dir == "" || m.Root == "" {
		return otherChange{}, false
	}
	entries, err := os.ReadDir(s.Dir)
	if err != nil {
		return otherChange{}, false
	}
	var best otherChange
	found := false
	note := func(sess string, turn int, at time.Time) {
		if at.Before(m.At) {
			return
		}
		if !found || at.After(best.At) || (at.Equal(best.At) && turn > best.Turn) {
			best = otherChange{Session: sess, Turn: turn, At: at}
			found = true
		}
	}
	for _, de := range entries {
		if !de.IsDir() || de.Name() == session {
			continue
		}
		other := de.Name()
		for _, om := range s.List(other) {
			if om.Session != other || om.Undone || !sameRoot(om.Root, m.Root) {
				continue
			}
			note(other, om.Turn, om.At)
		}
		for _, k := range s.Skips(other) {
			if k.Root == "" || !sameRoot(k.Root, m.Root) {
				continue
			}
			note(other, k.Turn, k.At)
		}
	}
	return best, found
}
