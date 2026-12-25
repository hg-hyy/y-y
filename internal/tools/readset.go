// Read-before-write tracking: the files one chat knows through read_file, or
// through its own successful write_file or edit_file. write_file consults it
// so the model cannot blindly overwrite an existing file it never looked at
// in this chat; a file this chat wrote itself is known and may be written
// again. The scope is only the file tools: bash redirection or scripts are
// out of reach, so this is a guard against blind overwrites, not a security
// boundary.
package tools

import (
	"path/filepath"
	"runtime"
	"strings"
	"sync"
)

// ReadSet is the set of files one chat session knows, keyed by normalized
// absolute path. It is safe for concurrent use; a nil *ReadSet disables the
// check.
type ReadSet struct {
	mu   sync.Mutex
	seen map[string]bool
}

// NewReadSet returns an empty read set.
func NewReadSet() *ReadSet { return &ReadSet{seen: map[string]bool{}} }

// pathKey normalizes an absolute path for the set: cleaned, and folded to
// lower case on Windows, where the file system ignores case.
func pathKey(abs string) string {
	k := filepath.Clean(abs)
	if runtime.GOOS == "windows" {
		k = strings.ToLower(k)
	}
	return k
}

// Add records that the chat knows abs (it read or wrote the file).
func (s *ReadSet) Add(abs string) {
	if s == nil || abs == "" {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.seen == nil {
		s.seen = map[string]bool{}
	}
	s.seen[pathKey(abs)] = true
}

// Has reports whether abs was read in this session.
func (s *ReadSet) Has(abs string) bool {
	if s == nil || abs == "" {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.seen[pathKey(abs)]
}
