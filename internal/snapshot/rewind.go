// Rewinding a chat: putting the workspace back the way it was before a
// message whose turn, and every turn after it, is being dropped from the
// chat. Unlike /undo, which walks back one turn at a time, a rewind restores
// only the first dropped snapshot and marks the rest undone: putting the
// workspace back before that turn already takes back what the later dropped
// turns did.
package snapshot

import "os"

// UndoFrom puts the workspace back the way it was before snapshot turn
// (turn, attempt), the first snapshot of the message being rewound to, and
// marks every snapshot from it on undone. Snapshots before (turn, attempt)
// belong to kept turns and are left alone. It reports true when there was a
// snapshot to restore; a boundary snapshot that was skipped is refused with
// *UndoRefused, as is another chat's newer change of the same workspace.
func (s *Store) UndoFrom(session, root string, turn, attempt int) (UndoResult, bool, error) {
	if s == nil || s.Dir == "" || session == "" || turn <= 0 {
		return UndoResult{}, false, nil
	}
	var chk checker
	var drop []Meta
	for _, m := range s.List(session) {
		if m.Undone || m.Turn < turn || (m.Turn == turn && m.Attempt < attempt) {
			continue
		}
		if chk.validate(m, session, root) != nil {
			continue
		}
		drop = append(drop, m)
	}
	if len(drop) == 0 {
		return UndoResult{}, false, nil
	}
	first := drop[0]
	if first.Turn != turn || first.Attempt != attempt {
		// The message's own snapshot is missing: a skip marker says why, and
		// the rewind is refused instead of restoring a later turn's snapshot.
		if k, ok := s.skipAt(session, turn, attempt); ok {
			return UndoResult{}, false, &UndoRefused{Turn: turn, Gap: turn, Reason: k.Reason, Stale: true}
		}
	}
	if other, blocked := s.otherChatAfter(session, first); blocked {
		return UndoResult{}, false, &UndoRefused{Turn: first.Turn, Other: other.Session, OtherTurn: other.Turn}
	}
	info, err := os.Stat(first.Root)
	if err != nil || !info.IsDir() {
		return UndoResult{}, false, nil
	}
	restored, removed, trashDir, err := s.restore(first)
	res := UndoResult{Turn: first.Turn, Root: first.Root, Restored: restored, Removed: removed, TrashDir: trashDir}
	if err != nil {
		return res, true, err
	}
	for _, m := range drop {
		m.Undone = true
		if err := writeMeta(s.attemptDir(session, m.Turn, m.Attempt), m); err != nil {
			return res, true, err
		}
	}
	return res, true, nil
}

// skipAt returns the skip marker of one exact attempt, if any.
func (s *Store) skipAt(session string, turn, attempt int) (Skip, bool) {
	for _, k := range s.Skips(session) {
		if k.Turn == turn && k.Attempt == attempt {
			return k, true
		}
	}
	return Skip{}, false
}
