// Reusing a loaded store: whether transcript.json is still the file the
// store last read or wrote.
package transcript

import (
	"errors"
	"io/fs"
	"os"
)

// Unchanged reports whether transcript.json on disk is still the file this
// store last read or wrote, by its size and modification time. A store whose
// transcript another process changed returns false, so a caller that was
// about to reuse the loaded store reopens it instead.
func (s *Store) Unchanged() bool {
	s.mu.Lock()
	size, mod, known := s.diskSize, s.diskMod, s.diskKnown
	s.mu.Unlock()
	if !known {
		return false
	}
	fi, err := os.Stat(s.Path())
	if size < 0 {
		return errors.Is(err, fs.ErrNotExist)
	}
	if err != nil {
		return false
	}
	return fi.Size() == size && fi.ModTime().Equal(mod)
}
