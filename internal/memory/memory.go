// Package memory is yy's long-term memory: Markdown notes the model keeps
// between chats, in two scopes. Global notes belong to the person and apply
// to every chat; project notes are keyed by the project's folder, so every
// chat and worktree of that project shares them.
//
// Each note is one Markdown file with a small frontmatter block (type,
// description, created, updated). A MEMORY.md index beside the files lists
// one line per note; it is rebuilt on every write and read back into the
// chat's <context> block. Notes are plain files: the person can read and edit
// them, and no database or embedding index is needed.
package memory

import (
	"crypto/sha256"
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
)

// Scope is where a memory lives: global (the person, every project) or
// project (one project folder).
type Scope string

const (
	Global  Scope = "global"
	Project Scope = "project"
)

const (
	// MaxFileBytes is the largest one note file may be, frontmatter included.
	MaxFileBytes = 16 << 10
	// MaxEntries is how many notes one scope keeps; writing a new note past
	// it fails and asks the model to merge or delete instead of silently
	// dropping entries.
	MaxEntries = 100
	// MaxIndexBytes bounds one scope's MEMORY.md index: the first layer of
	// the context budget (4 KB per scope). Notes past it are not injected;
	// merge, delete or /memory retire keeps it useful.
	MaxIndexBytes = 4 << 10
	// MaxBlockBytes bounds the whole <memory> block (instructions, tags and
	// both scope indexes), so a long folder path cannot grow it without end.
	MaxBlockBytes = 2*MaxIndexBytes + 2<<10

	indexFile = "MEMORY.md"
	scopeFile = "scope.json"
)

// Entry is one note: its file name without .md, the frontmatter fields and
// the body.
type Entry struct {
	Name        string
	Type        string
	Description string
	Created     string
	Updated     string
	// Source is who stated the note: user, tool or assistant. The write gate
	// refuses a write whose source ranks below the note's current source, so
	// a model write never replaces a note the person stated.
	Source string
	// Supersedes is the archive path of the version this note replaced ("" for
	// a new note); it links the chain of versions kept in _archive/versions.
	Supersedes string
	Content    string
}

// Index is what the <context> block and MEMORY.md show of a scope.
type Index struct {
	Lines []string
	Total int
	Shown int
}

// Hit is one search result.
type Hit struct {
	Name        string
	Type        string
	Description string
	Snippet     string
}

// Store is the memory root: %USERPROFILE%\.yy\memories.
type Store struct {
	Root string
}

// New makes a store rooted at root.
func New(root string) *Store { return &Store{Root: root} }

// GlobalDir is the folder of the person's memories.
func (s *Store) GlobalDir() string { return filepath.Join(s.Root, "global") }

// ProjectDir is the folder of one project's memories.
func (s *Store) ProjectDir(projectPath string) string {
	return filepath.Join(s.Root, "projects", ProjectKey(projectPath))
}

// Dir is the folder of a scope. The project scope needs a project folder.
func (s *Store) Dir(scope Scope, projectPath string) (string, error) {
	switch scope {
	case Global:
		return s.GlobalDir(), nil
	case Project:
		if strings.TrimSpace(projectPath) == "" {
			return "", errors.New("this chat has no project folder, so it has no project memory; use scope \"global\"")
		}
		return s.ProjectDir(projectPath), nil
	}
	return "", fmt.Errorf("unknown memory scope %q: use \"global\" or \"project\"", scope)
}

// ProjectKey names a project's memory folder: its folder's base name plus
// the first eight hex digits of the hash of the normalized absolute path.
// The key comes from the project folder, not the chat's working folder, so a
// chat in a git worktree shares the project's memories.
func ProjectKey(projectPath string) string {
	clean := strings.TrimSpace(projectPath)
	if clean == "" {
		return ""
	}
	clean = filepath.Clean(clean)
	if abs, err := filepath.Abs(clean); err == nil {
		clean = abs
	}
	norm := clean
	if runtime.GOOS == "windows" {
		norm = strings.ToLower(norm)
	}
	sum := sha256.Sum256([]byte(norm))
	return slug(filepath.Base(clean)) + "-" + hex.EncodeToString(sum[:])[:8]
}

// slug makes a folder name from text: lower case letters, digits and single
// hyphens, at most 24 characters.
func slug(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case b.Len() > 0 && !strings.HasSuffix(b.String(), "-"):
			b.WriteByte('-')
		}
	}
	out := strings.Trim(b.String(), "-")
	if len(out) > 24 {
		out = strings.TrimRight(out[:24], "-")
	}
	if out == "" {
		return "project"
	}
	return out
}

// ParseScope reads a scope argument: "" picks project when the chat has a
// project folder and global otherwise.
func ParseScope(arg string, hasProject bool) (Scope, error) {
	switch strings.ToLower(strings.TrimSpace(arg)) {
	case "":
		if hasProject {
			return Project, nil
		}
		return Global, nil
	case string(Global):
		return Global, nil
	case string(Project):
		if !hasProject {
			return "", errors.New("this chat has no project folder, so it has no project memory; use scope \"global\"")
		}
		return Project, nil
	}
	return "", fmt.Errorf("unknown memory scope %q: use \"global\" or \"project\"", arg)
}

// Types are the kinds of note the frontmatter accepts.
var Types = []string{"user", "feedback", "project", "reference"}

// ValidType reports whether t is a known note type.
func ValidType(t string) bool {
	for _, k := range Types {
		if t == k {
			return true
		}
	}
	return false
}

// NormalizeName turns a note name into its file name: lower case letters,
// digits, dots, underscores and hyphens, at most 64 characters. It returns ""
// when nothing usable is left.
func NormalizeName(name string) string {
	var b strings.Builder
	lastDash := false
	for _, r := range strings.ToLower(strings.TrimSpace(name)) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '.', r == '_':
			b.WriteRune(r)
			lastDash = false
		case r == '-' || r == ' ' || r == '/':
			if b.Len() > 0 && !lastDash {
				b.WriteByte('-')
				lastDash = true
			}
		}
	}
	out := strings.Trim(b.String(), "-")
	if len(out) > 64 {
		out = strings.TrimRight(out[:64], "-")
	}
	if strings.EqualFold(out, "memory") {
		return ""
	}
	return out
}

// ensureDir makes the scope folder and records the project path beside it.
func (s *Store) ensureDir(scope Scope, projectPath string) (string, error) {
	dir, err := s.Dir(scope, projectPath)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	if scope == Project {
		if data, err := json.MarshalIndent(map[string]string{"path": projectPath}, "", "  "); err == nil {
			_ = os.WriteFile(filepath.Join(dir, scopeFile), append(data, '\n'), 0o600)
		}
	}
	return dir, nil
}

// List reads every note of a scope, newest first. A missing folder is an
// empty list.
func (s *Store) List(scope Scope, projectPath string) ([]Entry, error) {
	dir, err := s.Dir(scope, projectPath)
	if err != nil {
		return nil, err
	}
	des, err := os.ReadDir(dir)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	var out []Entry
	for _, de := range des {
		if de.IsDir() || !strings.HasSuffix(strings.ToLower(de.Name()), ".md") {
			continue
		}
		if strings.EqualFold(de.Name(), indexFile) {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, de.Name()))
		if err != nil {
			continue
		}
		e := parseEntry(strings.TrimSuffix(de.Name(), filepath.Ext(de.Name())), string(data))
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Updated != out[j].Updated {
			return out[i].Updated > out[j].Updated
		}
		return out[i].Name < out[j].Name
	})
	return out, nil
}

// Read returns one note. The name is normalized first.
func (s *Store) Read(scope Scope, projectPath, name string) (Entry, error) {
	dir, err := s.Dir(scope, projectPath)
	if err != nil {
		return Entry{}, err
	}
	key := NormalizeName(name)
	if key == "" {
		return Entry{}, fmt.Errorf("invalid memory name %q", name)
	}
	data, err := os.ReadFile(filepath.Join(dir, key+".md"))
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return Entry{}, fmt.Errorf("no memory named %q in the %s scope", key, scope)
		}
		return Entry{}, err
	}
	return parseEntry(key, string(data)), nil
}

// Write creates or updates a note and rebuilds the index. A new note past
// MaxEntries fails: the model is told to merge or delete rather than losing
// an entry to a silent cap. Updating an existing note is a write gate: a
// write whose source ranks below the note's source is refused, and the old
// version is archived before the new one replaces it.
func (s *Store) Write(scope Scope, projectPath string, e Entry) (Entry, error) {
	dir, err := s.ensureDir(scope, projectPath)
	if err != nil {
		return Entry{}, err
	}
	e, err = validate(e)
	if err != nil {
		return Entry{}, err
	}
	path := filepath.Join(dir, e.Name+".md")
	today := time.Now().Format("2006-01-02")
	if old, err := os.ReadFile(path); err == nil {
		prev := parseEntry(e.Name, string(old))
		if err := checkSource(prev, e.Source); err != nil {
			return Entry{}, err
		}
		if prev.Created != "" {
			e.Created = prev.Created
		}
		// Write before archive: the old version is copied aside before the
		// new one replaces it, and the new note links back to it.
		sup, err := archiveVersion(dir, e.Name, string(old))
		if err != nil {
			return Entry{}, fmt.Errorf("could not archive the previous version of %q, so the note was left as it was: %w", e.Name, err)
		}
		e.Supersedes = sup
	} else if errors.Is(err, fs.ErrNotExist) {
		entries, _ := s.List(scope, projectPath)
		if len(entries) >= MaxEntries {
			return Entry{}, fmt.Errorf("the %s memory already has %d entries (limit %d); merge or delete some with memory_write and memory_delete before adding more", scope, len(entries), MaxEntries)
		}
		e.Supersedes = ""
	}
	if e.Created == "" {
		e.Created = today
	}
	e.Updated = today
	rendered := render(e)
	if len(rendered) > MaxFileBytes {
		return Entry{}, fmt.Errorf("the note would be %d bytes, over the %d-byte limit; keep one fact per note and split long content", len(rendered), MaxFileBytes)
	}
	if err := os.WriteFile(path, []byte(rendered), 0o600); err != nil {
		return Entry{}, err
	}
	if err := s.rebuildIndex(scope, projectPath); err != nil {
		return Entry{}, err
	}
	return e, nil
}

// Delete removes a note and rebuilds the index. The note is archived under
// _archive/versions first, so a delete stays recoverable; when the archive
// cannot be written the note is left in place.
func (s *Store) Delete(scope Scope, projectPath, name string) error {
	dir, err := s.Dir(scope, projectPath)
	if err != nil {
		return err
	}
	key := NormalizeName(name)
	if key == "" {
		return fmt.Errorf("invalid memory name %q", name)
	}
	path := filepath.Join(dir, key+".md")
	old, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("no memory named %q in the %s scope", key, scope)
		}
		return err
	}
	if _, err := archiveVersion(dir, key, string(old)); err != nil {
		return fmt.Errorf("could not archive %q, so it was not deleted: %w", key, err)
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return s.rebuildIndex(scope, projectPath)
}

// Replace makes the scope hold the tidied entries: model-written notes not
// named there are archived and deleted, the named ones written. Notes the
// person stated (source: user) and notes distilled from a tool result
// (source: tool) are kept as they are and are never merged or overwritten,
// because a tidy is a model write; a new entry that reuses one of their
// names is ignored. Notes keep their created date and get today's updated
// date. It returns how many notes the scope holds afterwards.
func (s *Store) Replace(scope Scope, projectPath string, entries []Entry) (int, error) {
	dir, err := s.ensureDir(scope, projectPath)
	if err != nil {
		return 0, err
	}
	if len(entries) > MaxEntries {
		return 0, fmt.Errorf("tidy produced %d entries, over the %d-entry limit", len(entries), MaxEntries)
	}
	old, _ := s.List(scope, projectPath)
	kept := map[string]bool{}
	for _, o := range old {
		if o.Source != SourceAssistant {
			kept[o.Name] = true
		}
	}
	seen := map[string]bool{}
	clean := make([]Entry, 0, len(entries))
	for _, e := range entries {
		valid, err := validate(e)
		if err != nil {
			return 0, err
		}
		valid.Source = SourceAssistant
		valid.Supersedes = ""
		if kept[valid.Name] || seen[valid.Name] {
			continue
		}
		seen[valid.Name] = true
		clean = append(clean, valid)
	}
	created := map[string]string{}
	oldRaw := map[string]string{}
	for _, o := range old {
		created[o.Name] = o.Created
		if raw, err := os.ReadFile(filepath.Join(dir, o.Name+".md")); err == nil {
			oldRaw[o.Name] = string(raw)
		}
	}
	for _, o := range old {
		if kept[o.Name] || seen[o.Name] {
			continue
		}
		if raw, ok := oldRaw[o.Name]; ok {
			if _, err := archiveVersion(dir, o.Name, raw); err != nil {
				return 0, fmt.Errorf("could not archive %q, so the tidy was not saved: %w", o.Name, err)
			}
		}
		_ = os.Remove(filepath.Join(dir, o.Name+".md"))
	}
	today := time.Now().Format("2006-01-02")
	for _, e := range clean {
		if c := created[e.Name]; c != "" {
			e.Created = c
		}
		if e.Created == "" {
			e.Created = today
		}
		e.Updated = today
		if raw, ok := oldRaw[e.Name]; ok {
			if _, ok := kept[e.Name]; !ok {
				sup, err := archiveVersion(dir, e.Name, raw)
				if err != nil {
					return 0, fmt.Errorf("could not archive %q, so the tidy was not saved: %w", e.Name, err)
				}
				e.Supersedes = sup
			}
		}
		rendered := render(e)
		if len(rendered) > MaxFileBytes {
			return 0, fmt.Errorf("the note %q would be %d bytes, over the %d-byte limit", e.Name, len(rendered), MaxFileBytes)
		}
		if err := os.WriteFile(filepath.Join(dir, e.Name+".md"), []byte(rendered), 0o600); err != nil {
			return 0, err
		}
	}
	if err := s.rebuildIndex(scope, projectPath); err != nil {
		return 0, err
	}
	return len(clean) + len(kept), nil
}
