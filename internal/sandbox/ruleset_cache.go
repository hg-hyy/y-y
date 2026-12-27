// Compiled ruleset cache: building a ruleset resolves every rule's path
// through the filesystem, so the same workspace root, environment and saved
// user rules reuse the ruleset built before.
package sandbox

import (
	"crypto/sha256"
	"os"
	"sync"

	"yy/internal/seal"
)

// rulesetCache holds compiled rulesets keyed by the workspace root, the
// environment the rule patterns expand against and the saved user rules.
// Compiling resolves every rule's literal path through the filesystem (on
// Windows a CreateFile + GetFinalPathName per rule), which is far too slow
// to repeat for every tool call and every diff refresh.
var (
	rulesetMu    sync.Mutex
	rulesetCache = map[[32]byte]*Ruleset{}
)

// rulesetKey fingerprints what a ruleset is compiled from: the canonical
// root, the process environment (patterns expand %VAR% and ~ against it) and
// the signed user rules file with its signature.
func rulesetKey(root string) [32]byte {
	h := sha256.New()
	h.Write([]byte(root))
	for _, kv := range os.Environ() {
		h.Write([]byte{0})
		h.Write([]byte(kv))
	}
	if path, err := UserRulesPath(); err == nil {
		h.Write([]byte{0})
		h.Write([]byte(path))
		if data, rerr := os.ReadFile(path); rerr == nil {
			h.Write([]byte{1})
			h.Write(data)
		}
		if sig, serr := os.ReadFile(seal.SigPath(path)); serr == nil {
			h.Write([]byte{2})
			h.Write(sig)
		}
	}
	var sum [32]byte
	copy(sum[:], h.Sum(nil))
	return sum
}

// NewRuleset builds the rules for a workspace folder. Root may be empty, in
// which case relative paths are judged as written. Compiled rulesets are
// cached per root, environment and saved user rules, and are read-only once
// built.
func NewRuleset(root string) *Ruleset {
	root = canonicalRoot(root)
	key := rulesetKey(root)
	rulesetMu.Lock()
	if rs := rulesetCache[key]; rs != nil {
		rulesetMu.Unlock()
		return rs
	}
	rulesetMu.Unlock()
	rs := &Ruleset{
		root:   root,
		floor:  compileRules(floorRules(root), root),
		user:   compileRules(loadUserRules(), root),
		preset: compileRules(presetRules(root), root),
	}
	rulesetMu.Lock()
	if old := rulesetCache[key]; old != nil {
		rulesetMu.Unlock()
		return old
	}
	if len(rulesetCache) >= 128 {
		rulesetCache = map[[32]byte]*Ruleset{}
	}
	rulesetCache[key] = rs
	rulesetMu.Unlock()
	return rs
}
