package archtest

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// Documentation gate D0–D7 + D12, modelled on TestStudio's docs registry
// (docs/registry.json + verify-docs-registry): the registry is the single
// source of truth, docs/README.md is the human view, and both directions are
// checked — registered files must exist, and existing files must be registered.
// D12 keeps every doc file name lowercase ASCII kebab-case. Design and P2/P3
// rules (D8–D11) live in docs/docs-governance.md.

const (
	docRegistryPath = "docs/registry.json"
	docReadmePath   = "docs/README.md"
	minDocEntries   = 25
)

var docStatuses = map[string]bool{
	"active":      true, // current, read before changing code
	"implemented": true, // design that has landed
	"todo":        true, // planned
	"reference":   true, // research / audit / frozen reference
	"log":         true, // append-only log
}

var (
	docBacktickRe = regexp.MustCompile("`([^`\\n]+)`")
	docDateToken  = regexp.MustCompile(`20\d\d-\d\d`)
	docPureDate   = regexp.MustCompile(`^(\d{4}|\d{4}-\d{2}-\d{2})$`)
	docFileNameRe = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*\.md$`)
)

type docEntry struct {
	Path   string `json:"path"`
	Status string `json:"status"`
	Title  string `json:"title"`
	Date   string `json:"date"`
	Topic  string `json:"topic"`
	AsOf   string `json:"as_of"`
	Note   string `json:"note"`
}

// loadDocRegistry implements D0: registry parses, has enough entries, and
// every entry carries path and date.
func loadDocRegistry(t *testing.T, root string) []docEntry {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, docRegistryPath))
	if err != nil {
		t.Fatalf("D0: read %s: %v", docRegistryPath, err)
	}
	var entries []docEntry
	if err := json.Unmarshal(data, &entries); err != nil {
		t.Fatalf("D0: %s is not a JSON array of entries: %v", docRegistryPath, err)
	}
	if len(entries) < minDocEntries {
		t.Errorf("D0: %s has %d entries, want at least %d (did a merge drop entries?)", docRegistryPath, len(entries), minDocEntries)
	}
	for i, e := range entries {
		if strings.TrimSpace(e.Path) == "" {
			t.Errorf("D0: %s entry %d has empty path", docRegistryPath, i)
		}
		if strings.TrimSpace(e.Date) == "" {
			t.Errorf("D0: %s entry %q has empty date", docRegistryPath, e.Path)
		}
	}
	return entries
}

// TestDocsRegistry covers D0–D5: parse, forward existence, status enum,
// non-empty title, no duplicate path, and no archived files in the registry.
func TestDocsRegistry(t *testing.T) {
	root := repoRoot(t)
	entries := loadDocRegistry(t, root)
	seen := map[string]bool{}
	for _, e := range entries {
		// D1: registered file exists.
		abs := filepath.Join(root, filepath.FromSlash(e.Path))
		info, err := os.Stat(abs)
		if err != nil || info.IsDir() {
			t.Errorf("D1: registry: %s does not exist", e.Path)
		}
		// D2: status is one of the five known values.
		if !docStatuses[e.Status] {
			t.Errorf("D2: %s: unknown status %q (want active/implemented/todo/reference/log)", e.Path, e.Status)
		}
		// D3: title is non-empty.
		if strings.TrimSpace(e.Title) == "" {
			t.Errorf("D3: %s: empty title", e.Path)
		}
		// D4: path is unique.
		if seen[e.Path] {
			t.Errorf("D4: registry: duplicate path %s", e.Path)
		}
		seen[e.Path] = true
		// D5: archived files must not be registered.
		if strings.HasPrefix(e.Path, "docs/_archive/") {
			t.Errorf("D5: registry: archived file must not be registered: %s", e.Path)
		}
	}
}

// docFiles walks docs/ for markdown files that must be registered: top-level
// docs/*.md plus docs/reference/**/*.md, excluding README.md, _archive/ and
// generated/.
func docFiles(t *testing.T, root string) []string {
	t.Helper()
	docsDir := filepath.Join(root, "docs")
	var out []string
	err := filepath.WalkDir(docsDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			name := d.Name()
			if path != docsDir && (name == "_archive" || name == "generated") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(d.Name(), ".md") || d.Name() == "README.md" {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		out = append(out, filepath.ToSlash(rel))
		return nil
	})
	if err != nil {
		t.Fatalf("walk docs: %v", err)
	}
	sort.Strings(out)
	return out
}

// TestDocsReverseCoverage covers D6: every doc on disk is registered, so a new
// file cannot silently become an orphan.
func TestDocsReverseCoverage(t *testing.T) {
	root := repoRoot(t)
	entries := loadDocRegistry(t, root)
	registered := map[string]bool{}
	for _, e := range entries {
		registered[e.Path] = true
	}
	for _, rel := range docFiles(t, root) {
		if !registered[rel] {
			t.Errorf("D6: %s: not in %s (add an entry with path/status/title/date, then list it in docs/README.md)", rel, docRegistryPath)
		}
	}
}

// TestDocsFileNames covers D12: every markdown file under docs/ (including
// _archive/, reference/ and generated/) must use a lowercase ASCII kebab-case
// name. Dates belong in registry.json, not in yy's own file names; frozen
// copies under reference/ keep their source name only when it is already ASCII.
func TestDocsFileNames(t *testing.T) {
	root := repoRoot(t)
	docsDir := filepath.Join(root, "docs")
	err := filepath.WalkDir(docsDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(d.Name(), ".md") || d.Name() == "README.md" {
			return nil
		}
		if !docFileNameRe.MatchString(d.Name()) {
			rel, relErr := filepath.Rel(root, path)
			if relErr != nil {
				rel = path
			}
			t.Errorf("D12: %s: file name must be lowercase kebab-case ASCII (.md)", filepath.ToSlash(rel))
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk docs: %v", err)
	}
}

// TestDocsReadmeIndex covers D7: every document name mentioned in backticks in
// docs/README.md must resolve to a registered doc or an archived doc stem.
// Table order and wording are deliberately not checked.
func TestDocsReadmeIndex(t *testing.T) {
	root := repoRoot(t)
	entries := loadDocRegistry(t, root)
	registered := map[string]bool{}
	for _, e := range entries {
		registered[e.Path] = true
	}
	archiveStems := map[string]bool{}
	archiveDir := filepath.Join(root, "docs", "_archive")
	if err := filepath.WalkDir(archiveDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() && strings.HasSuffix(d.Name(), ".md") && d.Name() != "README.md" {
			archiveStems[strings.TrimSuffix(d.Name(), ".md")] = true
		}
		return nil
	}); err != nil {
		t.Fatalf("walk %s: %v", filepath.ToSlash(archiveDir), err)
	}

	data, err := os.ReadFile(filepath.Join(root, docReadmePath))
	if err != nil {
		t.Fatalf("D7: read %s: %v", docReadmePath, err)
	}
	reported := map[string]bool{}
	for _, m := range docBacktickRe.FindAllStringSubmatch(string(data), -1) {
		token := strings.TrimSpace(m[1])
		if !strings.HasSuffix(token, ".md") && !docDateToken.MatchString(token) {
			continue
		}
		if docPureDate.MatchString(token) || strings.Contains(token, "://") {
			continue
		}
		if strings.ContainsAny(token, "<>") { // command template such as docs/_archive/<file>-<日期>.md
			continue
		}
		base := filepath.Base(filepath.FromSlash(token))
		if base == "README.md" || base == "MEMORY.md" {
			continue
		}
		if strings.Contains(token, "generated/") || strings.HasPrefix(token, "_archive/") {
			continue
		}
		rel := strings.TrimPrefix(strings.TrimPrefix(token, "./"), "docs/")
		if registered[rel] || registered["docs/"+rel] {
			continue
		}
		if archiveStems[strings.TrimSuffix(base, ".md")] {
			continue
		}
		if reported[token] {
			continue
		}
		reported[token] = true
		t.Errorf("D7: %s: mentions %q but no such registered doc (fix the name, register the doc, or archive it)", docReadmePath, token)
	}
}
