// Context limits learned from provider refusals. A model's declared context
// window is a claim; a "prompt is too long" refusal is a measurement. The
// size the provider refused is an upper bound, so the window is clamped
// below it (85% of a refused request size, or the explicit maximum when the
// message names one) and the same endpoint cannot hit the wall twice. The
// learned bounds are kept per endpoint and model in a small JSON file.
package compact

import (
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
)

const (
	// rejectionSafety is how far below a refused request size the learned
	// window sits: the refused size is an upper bound, not the limit itself.
	rejectionSafety = 85
	// minPlausibleWindow and maxPlausibleWindow bound what a refusal can
	// teach; a number outside them is not a context window.
	minPlausibleWindow = 2000
	maxPlausibleWindow = 16_000_000
)

var (
	// "maximum context length is 128000 tokens" / "context window is 128000"
	// / "context length of 64000".
	reMaxContext = regexp.MustCompile(`(?i)(?:maximum context length|max context length|context window|context length)[^0-9\n]{0,24}([0-9][0-9,]{2,})`)
	// "200000 maximum" / "200000 tokens max".
	reMaxSuffix = regexp.MustCompile(`(?i)([0-9][0-9,]{3,})\s*(?:tokens?\s*)?(?:maximum|max)\b`)
	// The request size the provider refused, in the wordings providers use.
	reRejectedTokens = []*regexp.Regexp{
		regexp.MustCompile(`(?i)(?:requested|resulted in|input|prompt|messages)[^0-9\n]{0,24}([0-9][0-9,]{3,})\s*tokens?`),
		regexp.MustCompile(`(?i)([0-9][0-9,]{3,})\s*tokens?\s*(?:>|exceeds|is over|maximum)`),
		regexp.MustCompile(`(?i)约\s*([0-9][0-9,]{3,})\s*tokens?`),
	}
)

// ParseRejectedLimit reads the context window to plan against out of a
// provider's "too long" refusal: the explicit maximum when the message names
// one, else 85% of the request size it refused. It reports whether the text
// named a plausible number at all (a refusal that names none teaches
// nothing).
func ParseRejectedLimit(message string) (int, bool) {
	if message == "" {
		return 0, false
	}
	if n, ok := firstPlausible(reMaxContext, message); ok {
		return n, true
	}
	if n, ok := firstPlausible(reMaxSuffix, message); ok {
		return n, true
	}
	for _, re := range reRejectedTokens {
		if n, ok := firstPlausible(re, message); ok {
			return n * rejectionSafety / 100, true
		}
	}
	return 0, false
}

// firstPlausible returns the first submatch of re that parses to a plausible
// window.
func firstPlausible(re *regexp.Regexp, text string) (int, bool) {
	for _, m := range re.FindAllStringSubmatch(text, -1) {
		if len(m) < 2 {
			continue
		}
		n, err := strconv.Atoi(strings.ReplaceAll(m[1], ",", ""))
		if err != nil {
			continue
		}
		if n >= minPlausibleWindow && n <= maxPlausibleWindow {
			return n, true
		}
	}
	return 0, false
}

// LimitKey is the key a learned limit is stored under: the endpoint host and
// the model, because a refusal measures one provider's endpoint and must not
// clamp the same model id served elsewhere.
func LimitKey(model, baseURL string) string {
	model = strings.TrimSpace(model)
	if model == "" {
		return ""
	}
	if u, err := url.Parse(strings.TrimSpace(baseURL)); err == nil && u.Host != "" {
		return u.Host + "/" + model
	}
	return model
}

// LimitStore keeps the windows learned from provider refusals, one per
// endpoint and model, in a small JSON file. Learning is best effort: a store
// that cannot read or write its file still clamps the window in memory for
// this run.
type LimitStore struct {
	mu     sync.Mutex
	path   string
	loaded bool
	limits map[string]int
}

// NewLimitStore makes a store backed by path ("" keeps it in memory only).
func NewLimitStore(path string) *LimitStore {
	return &LimitStore{path: path}
}

// loadLocked reads the file once; a missing or malformed file is an empty
// store.
func (s *LimitStore) loadLocked() {
	if s.loaded {
		return
	}
	s.loaded = true
	s.limits = map[string]int{}
	if s.path == "" {
		return
	}
	raw, err := os.ReadFile(s.path)
	if err != nil {
		return
	}
	var m map[string]int
	if json.Unmarshal(raw, &m) != nil {
		return
	}
	for k, v := range m {
		if v >= minPlausibleWindow && v <= maxPlausibleWindow {
			s.limits[k] = v
		}
	}
}

// Get returns the learned window for key, or 0 when nothing was learned.
func (s *LimitStore) Get(key string) int {
	if s == nil || key == "" {
		return 0
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.loadLocked()
	return s.limits[key]
}

// Record stores limit for key, keeping the tighter bound when one was
// already learned, and persists the store. It returns the bound in force
// (0 when limit is not a plausible window).
func (s *LimitStore) Record(key string, limit int) int {
	if s == nil || key == "" || limit < minPlausibleWindow || limit > maxPlausibleWindow {
		return 0
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.loadLocked()
	if old, ok := s.limits[key]; ok && old > 0 && old <= limit {
		return old
	}
	s.limits[key] = limit
	s.saveLocked()
	return limit
}

// saveLocked writes the store back; errors are ignored because losing the
// file costs one more refusal, not correctness.
func (s *LimitStore) saveLocked() {
	if s.path == "" {
		return
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return
	}
	raw, err := json.MarshalIndent(s.limits, "", "  ")
	if err != nil {
		return
	}
	_ = os.WriteFile(s.path, raw, 0o600)
}
