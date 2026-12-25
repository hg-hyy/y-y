// Per-session read sets for the write-before-read rule: each chat keeps the
// files it has read through read_file, and write_file refuses to overwrite an
// existing file that chat never read. The sets are keyed by session id and
// live for the process: two chats never share one, and a restart starts
// empty so the model reads again. Only write_file consults the set;
// edit_file needs the exact old_text and bash redirection is out of reach,
// so this is a guard against blind overwrites, not a security boundary.
package app

import (
	"sync"

	"yy/internal/tools"
)

// readSetStore holds one ReadSet per chat session id.
type readSetStore struct {
	mu   sync.Mutex
	sets map[string]*tools.ReadSet
}

// forSession returns the read set of one chat session, making it on first
// use.
func (s *readSetStore) forSession(sid string) *tools.ReadSet {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.sets == nil {
		s.sets = map[string]*tools.ReadSet{}
	}
	rs := s.sets[sid]
	if rs == nil {
		rs = tools.NewReadSet()
		s.sets[sid] = rs
	}
	return rs
}
