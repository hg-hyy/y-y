package tools

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"yy/internal/sandbox"
	"yy/internal/seal"
	"yy/internal/yyhome"
)

// Entry is one saved copy of a file, taken before a tool overwrote it.
// Session and Turn say which chat and which turn of it made the change, so
// /undo can restore one turn's files; Undone marks copies an undo used.
type Entry struct {
	ID      string    `json:"id"`
	Path    string    `json:"path"`
	Session string    `json:"session,omitempty"`
	Turn    int       `json:"turn,omitempty"`
	At      time.Time `json:"at"`
	Existed bool      `json:"existed"`
	Size    int64     `json:"size"`
	Note    string    `json:"note,omitempty"`
	Undone  bool      `json:"undone,omitempty"`
	// Sig is the HMAC yy writes over the entry; a saved copy whose signature
	// does not verify is never restored.
	Sig string `json:"sig,omitempty"`
}

// History keeps a copy of a file before a tool overwrites it, one folder per
// save: <dir>/<id>/meta.json, plus content.bak when the file existed.
type History struct {
	Dir string
}

// NewHistory keeps backups under dir.
func NewHistory(dir string) *History { return &History{Dir: dir} }

// DefaultHistoryDir is where yy keeps its file backups:
// %USERPROFILE%\.yy\file-history. A folder still at the old <user config
// dir>/yy/file-history is moved over on first use.
func DefaultHistoryDir() string {
	dir, err := yyhome.ResolveDir("file-history")
	if err != nil {
		return ""
	}
	return dir
}

// Capture saves a copy of path before it is overwritten. A file that does not
// exist yet is recorded too (existed=false), so restoring it removes the file.
func (h *History) Capture(path, session, note string) (Entry, error) {
	return h.CaptureTurn(path, session, 0, note)
}

// CaptureTurn is Capture, tagged with the turn of the session that made the
// change so the turn's files can be restored together.
func (h *History) CaptureTurn(path, session string, turn int, note string) (Entry, error) {
	if h == nil || h.Dir == "" {
		return Entry{}, errors.New("no file history folder")
	}
	path = filepath.Clean(path)
	data, err := os.ReadFile(path)
	existed := err == nil
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return Entry{}, err
	}
	now := time.Now()
	id := now.Format("20060102-150405.000") + "-" + randomSuffix(4)
	dir := filepath.Join(h.Dir, id)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return Entry{}, err
	}
	e := Entry{ID: id, Path: path, Session: session, Turn: turn, At: now, Existed: existed, Size: int64(len(data)), Note: note}
	// Content first, meta last: an entry with meta.json is a complete one.
	if existed {
		if err := os.WriteFile(filepath.Join(dir, "content.bak"), data, 0o600); err != nil {
			return Entry{}, err
		}
	}
	if err := writeEntryMeta(dir, e); err != nil {
		return Entry{}, err
	}
	return e, nil
}

// signEntry fills e.Sig with the HMAC of the entry without it.
func signEntry(e *Entry) error {
	sig := e.Sig
	e.Sig = ""
	raw, err := json.Marshal(e)
	if err != nil {
		return err
	}
	e.Sig = sig
	sig, err = seal.Sign(raw)
	if err != nil {
		return err
	}
	e.Sig = sig
	return nil
}

// verifyEntry reports whether e carries the signature yy writes.
func verifyEntry(e Entry) bool {
	sig := e.Sig
	e.Sig = ""
	raw, err := json.Marshal(e)
	if err != nil {
		return false
	}
	return seal.Verify(raw, sig)
}

// writeEntryMeta signs e and writes the saved copy's meta.json.
func writeEntryMeta(dir string, e Entry) error {
	if err := signEntry(&e); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(e, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "meta.json"), raw, 0o600)
}

// listAll returns the saved copies: the ones yy signed, and the ones whose
// meta.json was rewritten (kept only so an undo can refuse them).
func (h *History) listAll() (valid, tampered []Entry) {
	if h == nil || h.Dir == "" {
		return nil, nil
	}
	dirs, err := os.ReadDir(h.Dir)
	if err != nil {
		return nil, nil
	}
	for _, de := range dirs {
		if !de.IsDir() {
			continue
		}
		data, err := os.ReadFile(filepath.Join(h.Dir, de.Name(), "meta.json"))
		if err != nil {
			continue
		}
		var e Entry
		if json.Unmarshal(data, &e) != nil || e.ID == "" {
			continue
		}
		if verifyEntry(e) {
			valid = append(valid, e)
		} else {
			tampered = append(tampered, e)
		}
	}
	sort.Slice(valid, func(i, j int) bool {
		if !valid[i].At.Equal(valid[j].At) {
			return valid[i].At.After(valid[j].At)
		}
		return valid[i].ID > valid[j].ID
	})
	return valid, tampered
}

// List returns the saved copies, newest first. An empty path lists every
// file; otherwise only the entries of that file.
func (h *History) List(path string) []Entry {
	entries, _ := h.listAll()
	var out []Entry
	for _, e := range entries {
		if path != "" && !samePath(e.Path, path) {
			continue
		}
		out = append(out, e)
	}
	return out
}

// Latest returns the newest saved copy of path.
func (h *History) Latest(path string) (Entry, bool) {
	list := h.List(path)
	if len(list) == 0 {
		return Entry{}, false
	}
	return list[0], true
}

// Restore puts a saved copy back. The file as it is now is captured first, so
// a restore can itself be taken back. A copy of a file that did not exist
// removes the file.
func (h *History) Restore(id string) error {
	return h.restoreIn(id, "")
}

// restoreIn is Restore with the workspace root the write must stay inside
// (empty falls back to the file's own folder): the write goes through the
// sandbox's handle-checked open, so a link or junction planted in the
// workspace cannot redirect it outside the root.
func (h *History) restoreIn(id, root string) error {
	if h == nil || h.Dir == "" {
		return errors.New("no file history folder")
	}
	e, err := h.readEntry(id)
	if err != nil {
		return err
	}
	dir := filepath.Join(h.Dir, id)
	var saved []byte
	if e.Existed {
		saved, err = os.ReadFile(filepath.Join(dir, "content.bak"))
		if err != nil {
			return fmt.Errorf("saved copy %s has no content: %w", id, err)
		}
	}
	if _, err := h.Capture(e.Path, e.Session, "before restore"); err != nil {
		return err
	}
	if !e.Existed {
		if err := os.Remove(e.Path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return nil
	}
	if root == "" {
		root = filepath.Dir(e.Path)
	}
	g := sandbox.Guard{Mode: sandbox.WorkspaceWrite, Root: root}
	if _, err := g.CheckWrite(e.Path); err != nil {
		return err
	}
	f, err := g.OpenWrite(e.Path, 0o644, true)
	if err != nil {
		return err
	}
	if err := f.Truncate(0); err != nil {
		_ = f.Close()
		return err
	}
	if _, err := f.WriteAt(saved, 0); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

// RestoreLatest puts back the newest saved copy of path.
func (h *History) RestoreLatest(path string) (Entry, error) {
	e, ok := h.Latest(path)
	if !ok {
		return Entry{}, fmt.Errorf("no saved copy of %s", path)
	}
	return e, h.Restore(e.ID)
}

// UndoOne takes back one saved copy by id: its file is put back as it was
// before the copy was taken, and the copy is marked undone. Unlike
// UndoLast it takes back only that copy, not the whole turn, so a change
// made after the turn, such as a hunk revert in the Diff tab, can be undone
// on its own. Root and the path rules are checked before anything is
// written, like UndoLast: a copy whose path falls outside the workspace or
// at a protected path is refused and nothing is changed.
func (h *History) UndoOne(id, root string) error {
	if h == nil || h.Dir == "" {
		return errors.New("no file history folder")
	}
	e, err := h.readEntry(id)
	if err != nil {
		return err
	}
	if !withinRoot(root, e.Path) || yyDataPath(e.Path) {
		return fmt.Errorf("saved copy %s points outside the workspace: %s", e.ID, e.Path)
	}
	rs := sandbox.NewRuleset(root)
	if d := rs.DecideForMode(sandbox.WorkspaceWrite, sandbox.OpWrite, e.Path); d.Verdict == sandbox.Deny {
		return fmt.Errorf("saved copy %s is blocked by sandbox rule %s: %s", e.ID, d.RuleID, d.Reason)
	}
	if err := h.restoreIn(id, root); err != nil {
		return err
	}
	return h.markUndone(id)
}

// UndoResult is what one undo restored: the turn whose changes were taken
// back, and the files put back, in the order they were restored.
type UndoResult struct {
	Turn     int
	Restored []string
}

// UndoLast takes back the file changes of a session's newest turn that has
// saved copies, newest change first, so a file changed twice in that turn
// ends as it was before the turn began. The copies it used are marked undone,
// so a second undo goes to the turn before it. Root is the session's current
// workspace: saved copies whose path falls outside it, or into yy's own data
// folder, are refused, because meta.json can be rewritten by any shell. It
// reports false when the session has nothing left to undo.
func (h *History) UndoLast(session, root string) (UndoResult, bool, error) {
	if h == nil || h.Dir == "" || session == "" {
		return UndoResult{}, false, nil
	}
	valid, tampered := h.listAll()
	// A saved copy whose meta.json was rewritten for this chat stops the undo
	// with an error instead of restoring anything else.
	for _, e := range tampered {
		if e.Session == session && !e.Undone && e.Turn > 0 {
			return UndoResult{}, true, fmt.Errorf("saved copy %s has a meta.json yy did not write", e.ID)
		}
	}
	var entries []Entry
	for _, e := range valid {
		if e.Session != session || e.Undone || e.Turn <= 0 {
			continue
		}
		entries = append(entries, e)
	}
	if len(entries) == 0 {
		return UndoResult{}, false, nil
	}
	turn := entries[0].Turn
	for _, e := range entries {
		if e.Turn > turn {
			turn = e.Turn
		}
	}
	res := UndoResult{Turn: turn}
	// Check every path of the turn before restoring any of them, so a
	// tampered entry leaves the whole turn untouched. Besides the workspace
	// boundary, the path rules apply: a restore may not write git hooks, yy's
	// own files or other floor-protected paths.
	rs := sandbox.NewRuleset(root)
	for _, e := range entries {
		if e.Turn != turn {
			continue
		}
		if !withinRoot(root, e.Path) || yyDataPath(e.Path) {
			return res, true, fmt.Errorf("saved copy %s points outside the workspace: %s", e.ID, e.Path)
		}
		if d := rs.DecideForMode(sandbox.WorkspaceWrite, sandbox.OpWrite, e.Path); d.Verdict == sandbox.Deny {
			return res, true, fmt.Errorf("saved copy %s is blocked by sandbox rule %s: %s", e.ID, d.RuleID, d.Reason)
		}
	}
	for _, e := range entries {
		if e.Turn != turn {
			continue
		}
		if err := h.restoreIn(e.ID, root); err != nil {
			return res, true, err
		}
		if err := h.markUndone(e.ID); err != nil {
			return res, true, err
		}
		res.Restored = append(res.Restored, e.Path)
	}
	return res, true, nil
}

// withinRoot reports whether p is root itself or inside it, comparing
// absolute clean paths. filepath.Rel ignores case on Windows where the file
// system does.
func withinRoot(root, p string) bool {
	if strings.TrimSpace(root) == "" || strings.TrimSpace(p) == "" {
		return false
	}
	rootAbs, err := filepath.Abs(root)
	if err != nil {
		return false
	}
	pAbs, err := filepath.Abs(p)
	if err != nil {
		return false
	}
	rel, err := filepath.Rel(rootAbs, pAbs)
	if err != nil {
		return false
	}
	if rel == "." {
		return true
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}

// yyDataPath reports whether p is inside yy's own data folder (~/.yy) and
// not inside one of the folders that are ordinary workspaces: the default
// workspace, the per-chat workspaces and the chats' worktrees.
func yyDataPath(p string) bool {
	home, err := yyhome.Dir()
	if err != nil || home == "" || !withinRoot(home, p) {
		return false
	}
	for _, ok := range []string{"workspace", "chatspace", "workspaces", "worktrees"} {
		if withinRoot(filepath.Join(home, ok), p) {
			return false
		}
	}
	return true
}

// MarkTurnUndone marks the saved copies of one turn as used by an undo
// without restoring them again: the workspace snapshot already put the turn's
// files back. /diff then shows them undone and a later /undo goes to the turn
// before.
func (h *History) MarkTurnUndone(session string, turn int) error {
	if h == nil || h.Dir == "" || session == "" || turn <= 0 {
		return nil
	}
	for _, e := range h.List("") {
		if e.Session != session || e.Turn != turn || e.Undone {
			continue
		}
		if err := h.markUndone(e.ID); err != nil {
			return err
		}
	}
	return nil
}

// markUndone writes the undone flag into a saved copy's meta.json.
func (h *History) markUndone(id string) error {
	dir := filepath.Join(h.Dir, id)
	data, err := os.ReadFile(filepath.Join(dir, "meta.json"))
	if err != nil {
		return err
	}
	var e Entry
	if err := json.Unmarshal(data, &e); err != nil {
		return err
	}
	if !verifyEntry(e) {
		return fmt.Errorf("saved copy %s has a meta.json yy did not write", id)
	}
	e.Undone = true
	return writeEntryMeta(dir, e)
}

func samePath(a, b string) bool {
	a, b = filepath.Clean(a), filepath.Clean(b)
	if runtime.GOOS == "windows" {
		return strings.EqualFold(a, b)
	}
	return a == b
}

func randomSuffix(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "0000"
	}
	return hex.EncodeToString(b)
}
