// Context windows learned from provider refusals: the file they are kept
// in and the clamp that makes compaction plan against the real ceiling.
package app

import (
	"yy/internal/compact"
	"yy/internal/yyhome"
)

// contextLimitsFile is where the windows learned from provider refusals
// are kept, per endpoint and model, in the person's yy folder.
const contextLimitsFile = "context-limits.json"

// contextLimitStore returns the store of learned context windows; a folder
// that cannot be resolved keeps it in memory only.
func contextLimitStore() *compact.LimitStore {
	path, err := yyhome.Path(contextLimitsFile)
	if err != nil {
		path = ""
	}
	return compact.NewLimitStore(path)
}

// clampLearnedLimit caps the compactor at the window a provider refusal
// taught earlier for this endpoint and model. Called from prepare while
// m.mu is held.
func (m *model) clampLearnedLimit() {
	if m.compactor == nil {
		return
	}
	if learned := contextLimitStore().Get(compact.LimitKey(m.cfg.Model, m.cfg.BaseURL)); learned > 0 {
		m.compactor.ClampWindow(learned)
	}
}

// learnLimit clamps the compactor's window to what a provider refusal just
// taught and remembers it, so the same endpoint does not hit the wall
// twice and the next agent built for it starts from the learned bound.
func (m *model) learnLimit(limit int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.compactor == nil {
		return
	}
	m.compactor.ClampWindow(limit)
	contextLimitStore().Record(compact.LimitKey(m.cfg.Model, m.cfg.BaseURL), limit)
}
