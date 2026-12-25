// Write-before-archive: replacing or deleting a note first copies the old
// file under the scope's _archive/versions folder, so an overwrite is
// recoverable and the new note's supersedes frontmatter links the chain of
// versions. Nothing a model rewrites or forgets is gone for good.
package memory

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"time"
)

const (
	archiveDirName  = "_archive"
	versionsDirName = "versions"
)

// archiveVersion copies content to _archive/versions/<name>@<stamp>.md and
// returns its path relative to the scope folder, with forward slashes, for
// the new note's supersedes frontmatter. The file is created exclusively, so
// two versions written in the same second get distinct names.
func archiveVersion(dir, name, content string) (string, error) {
	vdir := filepath.Join(dir, archiveDirName, versionsDirName)
	if err := os.MkdirAll(vdir, 0o700); err != nil {
		return "", err
	}
	stamp := time.Now().Format("20060102-150405")
	for i := 0; i < 100; i++ {
		// The zero-padded index keeps the names in chronological order when
		// they are sorted as strings, even for two versions in one second.
		base := fmt.Sprintf("%s@%s-%03d", name, stamp, i)
		f, err := os.OpenFile(filepath.Join(vdir, base+".md"), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		_, werr := f.WriteString(content)
		cerr := f.Close()
		if werr != nil {
			return "", werr
		}
		if cerr != nil {
			return "", cerr
		}
		return path.Join(archiveDirName, versionsDirName, base+".md"), nil
	}
	return "", fmt.Errorf("could not pick an unused archive name for %q", name)
}

// Versions lists the archived versions of a note in the scope, oldest
// first, as paths relative to the scope folder ("_archive/versions/...").
// The chain is walked through each version's supersedes frontmatter.
func (s *Store) Versions(scope Scope, projectPath, name string) ([]string, error) {
	dir, err := s.Dir(scope, projectPath)
	if err != nil {
		return nil, err
	}
	key := NormalizeName(name)
	if key == "" {
		return nil, fmt.Errorf("invalid memory name %q", name)
	}
	matches, err := filepath.Glob(filepath.Join(dir, archiveDirName, versionsDirName, key+"@*.md"))
	if err != nil {
		return nil, err
	}
	sort.Strings(matches)
	out := make([]string, 0, len(matches))
	for _, m := range matches {
		if rel, err := filepath.Rel(dir, m); err == nil {
			out = append(out, filepath.ToSlash(rel))
		}
	}
	return out, nil
}
