// Session metadata: meta.json beside the transcript, signed with yy's seal
// key so a shell cannot rewrite the worktree, trust flag or folder yy acts on.
package transcript

import (
	"encoding/json"
	"os"
	"path/filepath"

	"yy/internal/applog"
	"yy/internal/seal"
)

// SetMeta changes the meta under the store's lock and writes meta.json.
func (s *Store) SetMeta(fn func(*Meta)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	fn(&s.Meta)
	s.saveMetaLocked()
}

// signMeta fills m.Sig with the HMAC of the meta without it.
func signMeta(m *Meta) error {
	sig := m.Sig
	m.Sig = ""
	raw, err := json.Marshal(m)
	if err != nil {
		return err
	}
	m.Sig = sig
	sig, err = seal.Sign(raw)
	if err != nil {
		return err
	}
	m.Sig = sig
	return nil
}

// verifyMeta reports whether m carries the signature yy writes. The signature
// is checked over the struct with Sig cleared, so formatting and key order
// do not matter but any changed field does.
func verifyMeta(m Meta) bool {
	sig := m.Sig
	m.Sig = ""
	raw, err := json.Marshal(m)
	if err != nil {
		return false
	}
	return seal.Verify(raw, sig)
}

// ReadMeta reads a session folder's meta.json and checks its signature. A
// meta.json yy did not sign (rewritten by a shell or left by an older
// version) keeps only the display fields: the worktree, trusted flag, project
// path and working folder are dropped, because acting on them could point
// yy at another folder.
func ReadMeta(dir string) (Meta, error) {
	var m Meta
	raw, err := os.ReadFile(filepath.Join(dir, metaFile))
	if err != nil {
		return m, err
	}
	if err := json.Unmarshal(raw, &m); err != nil {
		return Meta{}, err
	}
	if !verifyMeta(m) {
		applog.Printf("session %s: meta.json is not signed by yy; ignoring its path and trust fields", filepath.Base(dir))
		m.Worktree = ""
		m.WorktreeBranch = ""
		m.WorktreeBase = ""
		m.Side = false
		m.Trusted = false
		m.ProjectPath = ""
		m.Cwd = ""
		m.Sig = ""
	}
	return m, nil
}

// WriteMeta signs m and writes the session folder's meta.json.
func WriteMeta(dir string, m Meta) error {
	if err := signMeta(&m); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	return writeAtomic(filepath.Join(dir, metaFile), append(raw, '\n'))
}
