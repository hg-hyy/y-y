// The snapshot quota: how many turn snapshots a chat keeps before the oldest
// are dropped, set by the person on the security page and stored in
// config.json.
package snapshot

// MinKeepTurns and MaxKeepTurns bound the snapshot quota a person may set.
const (
	MinKeepTurns = 1
	MaxKeepTurns = 100
)

// WithKeep sets how many turn snapshots a chat keeps, clamped to the
// accepted range, and returns the store.
func (s *Store) WithKeep(n int) *Store {
	s.Keep = ClampKeep(n)
	return s
}

// ClampKeep keeps a snapshot quota within MinKeepTurns..MaxKeepTurns; zero or
// less uses KeepTurns and a larger value is capped at MaxKeepTurns.
func ClampKeep(n int) int {
	if n <= 0 {
		return KeepTurns
	}
	if n > MaxKeepTurns {
		return MaxKeepTurns
	}
	return n
}

// keepTurns is how many snapshots a chat keeps.
func (s *Store) keepTurns() int {
	if s == nil || s.Keep <= 0 {
		return KeepTurns
	}
	return ClampKeep(s.Keep)
}
