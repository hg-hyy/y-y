// Retirement of old notes: the first layer (MEMORY.md) has a hard 4 KB
// budget, so notes that stopped changing long ago are moved out of the
// index into the scope's _archive folder instead of being deleted. Archived
// files stay on disk for the person to read or move back by hand.
package memory

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

// Retire moves every note whose updated date is before before into the
// scope's _archive folder and rebuilds the index. It returns the names it
// moved. A note without an updated date is left alone.
func (s *Store) Retire(scope Scope, projectPath string, before time.Time) ([]string, error) {
	dir, err := s.Dir(scope, projectPath)
	if err != nil {
		return nil, err
	}
	entries, err := s.List(scope, projectPath)
	if err != nil {
		return nil, err
	}
	cutoff := before.Format("2006-01-02")
	archive := filepath.Join(dir, "_archive")
	var moved []string
	for _, e := range entries {
		if e.Updated == "" || e.Updated >= cutoff {
			continue
		}
		if err := os.MkdirAll(archive, 0o700); err != nil {
			return moved, err
		}
		src := filepath.Join(dir, e.Name+".md")
		dst := filepath.Join(archive, e.Name+".md")
		if _, statErr := os.Stat(dst); statErr == nil {
			// An earlier retire already archived a note of this name: keep
			// both by moving this one into the versions folder instead of
			// overwriting the old archive.
			raw, rerr := os.ReadFile(src)
			if rerr != nil {
				return moved, rerr
			}
			if _, aerr := archiveVersion(dir, e.Name, string(raw)); aerr != nil {
				return moved, aerr
			}
			if rerr := os.Remove(src); rerr != nil && !errors.Is(rerr, fs.ErrNotExist) {
				return moved, rerr
			}
			moved = append(moved, e.Name)
			continue
		}
		if err := os.Rename(src, dst); err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			return moved, err
		}
		moved = append(moved, e.Name)
	}
	if len(moved) > 0 {
		if err := s.rebuildIndex(scope, projectPath); err != nil {
			return moved, err
		}
	}
	return moved, nil
}

// Archived returns the names of the notes retired into the scope's _archive
// folder, sorted by name.
func (s *Store) Archived(scope Scope, projectPath string) ([]string, error) {
	dir, err := s.Dir(scope, projectPath)
	if err != nil {
		return nil, err
	}
	des, err := os.ReadDir(filepath.Join(dir, "_archive"))
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	var names []string
	for _, de := range des {
		if de.IsDir() || filepath.Ext(de.Name()) != ".md" {
			continue
		}
		names = append(names, de.Name()[:len(de.Name())-len(".md")])
	}
	return names, nil
}
