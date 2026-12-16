// Package session keeps the folders under yy's sessions directory: one
// folder per chat holding transcript.json, meta.json and journal.jsonl. It
// lists them for the sidebar, copies one for a fork, moves deleted ones to
// the trash (or removes them), and repairs a transcript left half-written by
// a crash before it is sent to the model again.
package session

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"yy/internal/transcript"
)

const (
	// trashDirName is the folder under the sessions root that keeps deleted
	// chats when the trash is on. Its leading dot keeps it out of List.
	trashDirName = ".trash"
	// journalFile is the append-only log of what happened in a chat.
	journalFile = "journal.jsonl"
)

// Info is one session as the list shows it: its folder name and the meta it
// wrote.
type Info struct {
	ID   string
	Dir  string
	Meta transcript.Meta
}

// RootDir is where sessions live: %USERPROFILE%\.yy\sessions.
func RootDir() (string, error) {
	return transcript.RootDir()
}

// TrashDir is where deleted sessions go when the trash is on.
func TrashDir(root string) string {
	return filepath.Join(root, trashDirName)
}

// Read reads a session folder's meta.json.
func Read(dir string) (transcript.Meta, error) {
	var m transcript.Meta
	raw, err := os.ReadFile(filepath.Join(dir, "meta.json"))
	if err != nil {
		return m, err
	}
	if err := json.Unmarshal(raw, &m); err != nil {
		return m, err
	}
	return m, nil
}

// List returns the sessions under root, the most recently updated first. A
// folder without a readable meta.json is listed only when it still holds a
// transcript, dated by that file; a folder with neither is skipped.
func List(root string) ([]Info, error) {
	if root == "" {
		return nil, nil
	}
	entries, err := os.ReadDir(root)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []Info
	for _, de := range entries {
		name := de.Name()
		if !de.IsDir() || strings.HasPrefix(name, ".") {
			continue
		}
		dir := filepath.Join(root, name)
		meta, merr := Read(dir)
		if merr != nil {
			info, serr := os.Stat(filepath.Join(dir, "transcript.json"))
			if serr != nil {
				continue
			}
			meta.CreatedAt = info.ModTime()
			meta.UpdatedAt = info.ModTime()
		}
		out = append(out, Info{ID: name, Dir: dir, Meta: meta})
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i].Meta, out[j].Meta
		at, bt := a.UpdatedAt, b.UpdatedAt
		if at.IsZero() {
			at = a.CreatedAt
		}
		if bt.IsZero() {
			bt = b.CreatedAt
		}
		if !at.Equal(bt) {
			return at.After(bt)
		}
		if !a.CreatedAt.Equal(b.CreatedAt) {
			return a.CreatedAt.After(b.CreatedAt)
		}
		return out[i].ID > out[j].ID
	})
	return out, nil
}

// Fork copies the session srcID to a new folder newID under root: the copy
// has the same transcript, its title gets a " (fork)" suffix, and its times
// start now. Changing either chat afterwards leaves the other alone.
func Fork(root, srcID, newID string) (Info, error) {
	if err := checkID(srcID); err != nil {
		return Info{}, err
	}
	if err := checkID(newID); err != nil {
		return Info{}, err
	}
	src := filepath.Join(root, srcID)
	st, err := os.Stat(src)
	if err != nil {
		return Info{}, fmt.Errorf("session %s not found: %w", srcID, err)
	}
	if !st.IsDir() {
		return Info{}, fmt.Errorf("session %s is not a folder", srcID)
	}
	dst := filepath.Join(root, newID)
	if _, err := os.Stat(dst); err == nil {
		return Info{}, fmt.Errorf("session %s already exists", newID)
	}
	if err := copyDir(src, dst); err != nil {
		_ = os.RemoveAll(dst)
		return Info{}, err
	}
	now := time.Now()
	meta, err := Read(dst)
	if err != nil {
		// A folder without meta.json still forks: start a fresh meta.
		meta = transcript.Meta{CreatedAt: now, UpdatedAt: now}
	}
	if meta.Title != "" && !strings.HasSuffix(meta.Title, " (fork)") {
		meta.Title += " (fork)"
	}
	meta.Pinned = false
	meta.CreatedAt = now
	meta.UpdatedAt = now
	if err := writeMeta(dst, meta); err != nil {
		_ = os.RemoveAll(dst)
		return Info{}, err
	}
	_ = AppendEvent(dst, Event{Type: "fork", Text: srcID})
	_ = AppendEvent(src, Event{Type: "forked", Text: newID})
	return Info{ID: newID, Dir: dst, Meta: meta}, nil
}

// Delete takes a session away. With trash on the folder is moved under the
// sessions root's .trash folder, so it can still be recovered by hand; with
// it off the folder is removed. A missing session is not an error.
func Delete(root, id string, trash bool) error {
	if root == "" || id == "" {
		return nil
	}
	if err := checkID(id); err != nil {
		return err
	}
	dir := filepath.Join(root, id)
	if _, err := os.Stat(dir); errors.Is(err, fs.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	if !trash {
		return os.RemoveAll(dir)
	}
	td := TrashDir(root)
	if err := os.MkdirAll(td, 0o700); err != nil {
		return err
	}
	dst := filepath.Join(td, id)
	if _, err := os.Stat(dst); err == nil {
		dst = filepath.Join(td, fmt.Sprintf("%s-%d", id, time.Now().UnixNano()))
	}
	return os.Rename(dir, dst)
}

// NewID makes a folder name that is unique across runs and chats.
func NewID(seq int) string {
	return fmt.Sprintf("%d-%d", time.Now().UnixNano(), seq)
}

func checkID(id string) error {
	if id == "" || id == "." || id == ".." || strings.ContainsAny(id, `/\:`) {
		return fmt.Errorf("bad session id %q", id)
	}
	return nil
}

func copyDir(src, dst string) error {
	if err := os.MkdirAll(dst, 0o700); err != nil {
		return err
	}
	entries, err := os.ReadDir(src)
	if err != nil {
		return err
	}
	for _, de := range entries {
		if de.IsDir() {
			continue
		}
		name := de.Name()
		// .lock is the source chat's process lock (locked while it is open);
		// .tmp-* are half-written files. Neither belongs in a copy.
		if strings.HasPrefix(name, ".tmp-") || name == ".lock" {
			continue
		}
		if err := copyFile(filepath.Join(src, name), filepath.Join(dst, name)); err != nil {
			return err
		}
	}
	return nil
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

func writeMeta(dir string, m transcript.Meta) error {
	raw, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	return writeAtomic(filepath.Join(dir, "meta.json"), append(raw, '\n'))
}

// writeAtomic writes data to a temporary file beside path and renames it over
// path, so a crash leaves either the old file or the new one.
func writeAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	if _, err := f.Write(data); err != nil {
		f.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}
