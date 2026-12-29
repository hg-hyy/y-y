package app

import (
	"path/filepath"
	"sync"
)

// tidyScopes tracks the memory scopes whose /memory tidy is waiting for its
// model call: a second tidy of the same scope, and a forget from it, wait
// until the first one finishes, while other scopes and chats keep working.
type tidyScopes struct {
	mu sync.Mutex
	on map[string]bool
}

// scopeKey names a scope directory for the guard.
func scopeKey(dir string) string {
	return filepath.Clean(dir)
}

// tryBegin reserves dir for a tidy; it reports false when a tidy already
// holds it.
func (t *tidyScopes) tryBegin(dir string) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	key := scopeKey(dir)
	if t.on[key] {
		return false
	}
	if t.on == nil {
		t.on = map[string]bool{}
	}
	t.on[key] = true
	return true
}

// end releases dir once its tidy has finished or failed.
func (t *tidyScopes) end(dir string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	delete(t.on, scopeKey(dir))
}

// busy reports whether a tidy is running on dir.
func (t *tidyScopes) busy(dir string) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.on[scopeKey(dir)]
}
