// Session metadata: meta.json beside the transcript, signed with yy's seal
// key so a shell cannot rewrite the worktree, trust flag or folder yy acts on.
package transcript

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"

	"yy/internal/applog"
	"yy/internal/seal"
)

type Meta struct {
	TranscriptSHA         string  `json:"transcript_sha"`
	TranscriptEditPending bool    `json:"transcript_edit_pending"`
	TranscriptEdits       int     `json:"transcript_edits"`
	Turn                  int     `json:"turn"`
	ModelCalls            int     `json:"model_calls"`
	InputTokens           int64   `json:"input_tokens"`
	OutputTokens          int64   `json:"output_tokens"`
	CachedTokens          int64   `json:"cached_tokens"`
	ReasoningTokens       int64   `json:"reasoning_tokens"`
	LastContextTokens     int64   `json:"last_context_tokens"`
	CostUSD               float64 `json:"cost_usd"`
	CostMicros            int64   `json:"cost_micros,omitempty"`
	CostKnown             bool    `json:"cost_known"`
	ElapsedSeconds        float64 `json:"elapsed_s"`

	// Session metadata, filled by the app when a chat is created or changed,
	// so the list of chats comes back after a restart.
	Title       string `json:"title,omitempty"`
	ProjectPath string `json:"project_path,omitempty"`
	Pinned      bool   `json:"pinned,omitempty"`
	Provider    string `json:"provider,omitempty"`
	Model       string `json:"model,omitempty"`
	ModelID     string `json:"model_id,omitempty"` // configured model entry the chat talks to
	Cwd         string `json:"cwd,omitempty"`
	Trusted     bool   `json:"trusted"`
	// Worktree is the git worktree this chat works in, when /worktree made
	// one, WorktreeBranch the branch yy created for it and WorktreeBase the
	// base it was created from (HEAD when none was named).
	Worktree       string `json:"worktree,omitempty"`
	WorktreeBranch string `json:"worktree_branch,omitempty"`
	WorktreeBase   string `json:"worktree_base,omitempty"`
	// Side marks a side chat: an ephemeral read-only conversation beside a
	// main chat, deleted when it closes and never restored after a restart.
	Side      bool      `json:"side,omitempty"`
	CreatedAt time.Time `json:"created_at,omitempty"`
	UpdatedAt time.Time `json:"updated_at,omitempty"`
	// Sig is the HMAC yy writes over the meta. A meta.json without a valid
	// signature was rewritten by something other than yy: its path and trust
	// fields are dropped on read.
	Sig string `json:"sig,omitempty"`
}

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
