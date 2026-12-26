package tools

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// readEntry reads and verifies the meta of one saved copy.
func (h *History) readEntry(id string) (Entry, error) {
	if id == "" || strings.ContainsAny(id, `/\`) {
		return Entry{}, fmt.Errorf("bad saved-copy id %q", id)
	}
	data, err := os.ReadFile(filepath.Join(h.Dir, id, "meta.json"))
	if err != nil {
		return Entry{}, fmt.Errorf("saved copy %s not found: %w", id, err)
	}
	var e Entry
	if err := json.Unmarshal(data, &e); err != nil {
		return Entry{}, fmt.Errorf("saved copy %s has a broken meta.json: %w", id, err)
	}
	if !verifyEntry(e) {
		return Entry{}, fmt.Errorf("saved copy %s has a meta.json yy did not write", id)
	}
	return e, nil
}

// LatestOpen returns the session's newest saved copy that is still open:
// not undone and tagged with a turn. It restores nothing.
func (h *History) LatestOpen(session string) (Entry, bool) {
	if h == nil || h.Dir == "" || session == "" {
		return Entry{}, false
	}
	valid, _ := h.listAll()
	for _, e := range valid {
		if e.Session == session && !e.Undone && e.Turn > 0 {
			return e, true
		}
	}
	return Entry{}, false
}

// MarkUndone marks one saved copy as used by an undo without restoring it:
// the workspace snapshot already put its file back, so /diff shows it undone
// and a later /undo does not take it up again.
func (h *History) MarkUndone(id string) error {
	if h == nil || h.Dir == "" || id == "" {
		return nil
	}
	return h.markUndone(id)
}

// Discard removes a saved copy yy took and then did not use, as when a
// write the copy was taken for failed before the file changed. A copy an
// undo already used is left alone.
func (h *History) Discard(id string) error {
	if h == nil || h.Dir == "" {
		return errors.New("no file history folder")
	}
	e, err := h.readEntry(id)
	if err != nil {
		return err
	}
	if e.Undone {
		return nil
	}
	return os.RemoveAll(filepath.Join(h.Dir, id))
}
