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
	"unicode/utf8"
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
	Content     string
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
// an entry to a silent cap.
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
		if prev := parseEntry(e.Name, string(old)); prev.Created != "" {
			e.Created = prev.Created
		}
	} else if errors.Is(err, fs.ErrNotExist) {
		entries, _ := s.List(scope, projectPath)
		if len(entries) >= MaxEntries {
			return Entry{}, fmt.Errorf("the %s memory already has %d entries (limit %d); merge or delete some with memory_write and memory_delete before adding more", scope, len(entries), MaxEntries)
		}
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

// Delete removes a note and rebuilds the index.
func (s *Store) Delete(scope Scope, projectPath, name string) error {
	dir, err := s.Dir(scope, projectPath)
	if err != nil {
		return err
	}
	key := NormalizeName(name)
	if key == "" {
		return fmt.Errorf("invalid memory name %q", name)
	}
	if err := os.Remove(filepath.Join(dir, key+".md")); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("no memory named %q in the %s scope", key, scope)
		}
		return err
	}
	return s.rebuildIndex(scope, projectPath)
}

// Replace makes the scope hold exactly entries: notes not named there are
// deleted, the others written. It is the offline tidy's write path. Notes
// keep their created date and get today's updated date.
func (s *Store) Replace(scope Scope, projectPath string, entries []Entry) (int, error) {
	dir, err := s.ensureDir(scope, projectPath)
	if err != nil {
		return 0, err
	}
	if len(entries) > MaxEntries {
		return 0, fmt.Errorf("tidy produced %d entries, over the %d-entry limit", len(entries), MaxEntries)
	}
	seen := map[string]bool{}
	clean := make([]Entry, 0, len(entries))
	for _, e := range entries {
		valid, err := validate(e)
		if err != nil {
			return 0, err
		}
		if seen[valid.Name] {
			return 0, fmt.Errorf("duplicate memory name %q", valid.Name)
		}
		seen[valid.Name] = true
		clean = append(clean, valid)
	}
	old, _ := s.List(scope, projectPath)
	for _, o := range old {
		if !seen[o.Name] {
			_ = os.Remove(filepath.Join(dir, o.Name+".md"))
		}
	}
	today := time.Now().Format("2006-01-02")
	created := map[string]string{}
	for _, o := range old {
		created[o.Name] = o.Created
	}
	for _, e := range clean {
		if c := created[e.Name]; c != "" {
			e.Created = c
		}
		if e.Created == "" {
			e.Created = today
		}
		e.Updated = today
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
	return len(clean), nil
}

// validate checks and normalizes an entry for writing.
func validate(e Entry) (Entry, error) {
	e.Name = NormalizeName(e.Name)
	if e.Name == "" {
		return Entry{}, errors.New("memory name must contain letters or digits (at most 64 characters, not \"memory\")")
	}
	e.Type = strings.ToLower(strings.TrimSpace(e.Type))
	if e.Type == "" {
		e.Type = "project"
	}
	if !ValidType(e.Type) {
		return Entry{}, fmt.Errorf("memory type %q is not one of %s", e.Type, strings.Join(Types, ", "))
	}
	e.Description = strings.Join(strings.Fields(e.Description), " ")
	if e.Description == "" {
		return Entry{}, errors.New("memory description is required: one short line saying what the note holds")
	}
	if utf8.RuneCountInString(e.Description) > 200 {
		e.Description = string([]rune(e.Description)[:199]) + "…"
	}
	e.Content = strings.TrimSpace(e.Content)
	if e.Content == "" {
		return Entry{}, errors.New("memory content is required")
	}
	return e, nil
}

// render writes an entry as a Markdown file with frontmatter.
func render(e Entry) string {
	var b strings.Builder
	b.WriteString("---\n")
	fmt.Fprintf(&b, "type: %s\n", e.Type)
	fmt.Fprintf(&b, "description: %s\n", e.Description)
	fmt.Fprintf(&b, "created: %s\n", e.Created)
	fmt.Fprintf(&b, "updated: %s\n", e.Updated)
	b.WriteString("---\n\n")
	b.WriteString(e.Content)
	b.WriteString("\n")
	return b.String()
}

// parseEntry reads a note file; a file without frontmatter is kept as body
// with the defaults, so a hand-written note still works.
func parseEntry(name, data string) Entry {
	e := Entry{Name: name, Type: "project"}
	text := strings.ReplaceAll(data, "\r\n", "\n")
	if !strings.HasPrefix(text, "---\n") {
		e.Content = strings.TrimSpace(text)
		return e
	}
	rest := text[len("---\n"):]
	end := strings.Index(rest, "\n---")
	if end < 0 {
		e.Content = strings.TrimSpace(text)
		return e
	}
	head := rest[:end]
	e.Content = strings.TrimSpace(strings.TrimPrefix(rest[end+len("\n---"):], "\n"))
	for _, line := range strings.Split(head, "\n") {
		key, val, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		val = strings.TrimSpace(val)
		switch strings.TrimSpace(key) {
		case "type":
			if ValidType(strings.ToLower(val)) {
				e.Type = strings.ToLower(val)
			}
		case "description":
			e.Description = val
		case "created":
			e.Created = val
		case "updated":
			e.Updated = val
		}
	}
	return e
}
