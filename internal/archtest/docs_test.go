package archtest

import (
	"encoding/json"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// Documentation gate D0–D7 + D9 + D12 + D13 + D14, modelled on TestStudio's
// docs registry (docs/registry.json + verify-docs-registry): the registry is
// the single source of truth, docs/README.md is the human view, and both
// directions are checked — registered files must exist, and existing files must
// be registered. D12 keeps top-level docs on YYYY-MM-DD-<kebab-name>.md and
// subdirectory docs on lowercase ASCII kebab-case. D14 keeps every archived doc
// under docs/_archive/{outdated,implemented,not-doing}/ and listed in
// docs/_archive/README.md. Design and P2/P3 rules (D8–D11) live in
// docs/2026-12-18-docs-governance.md.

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
	docBacktickRe    = regexp.MustCompile("`([^`\\n]+)`")
	docDateToken     = regexp.MustCompile(`20\d\d-\d\d`)
	docPureDate      = regexp.MustCompile(`^(\d{4}|\d{4}-\d{2}-\d{2})$`)
	docFileNameRe    = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*\.md$`)
	docTopFileNameRe = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}-[a-z0-9]+(-[a-z0-9]+)*\.md$`)
	docArchiveCats   = []string{"outdated", "implemented", "not-doing"}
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

// TestDocsFileNames covers D12: every top-level docs/*.md (README.md excepted)
// must be named YYYY-MM-DD-<kebab>.md; files in subdirectories (_archive/,
// reference/, auto-pr/, generated/) keep lowercase ASCII kebab-case names and
// are not forced to carry a date prefix.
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
		rel, relErr := filepath.Rel(root, path)
		if relErr != nil {
			rel = path
		}
		if filepath.Dir(path) == docsDir {
			if !docTopFileNameRe.MatchString(d.Name()) {
				t.Errorf("D12: %s: top-level doc name must be YYYY-MM-DD-<kebab-name>.md (lowercase ASCII)", filepath.ToSlash(rel))
			}
			return nil
		}
		if !docFileNameRe.MatchString(d.Name()) {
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

// isGitRepo reports whether root is inside a git work tree with the git
// binary available; D8's as_of and D10's history checks skip outside one.
func isGitRepo(root string) bool {
	out, err := exec.Command("git", "-C", root, "rev-parse", "--is-inside-work-tree").Output()
	return err == nil && strings.TrimSpace(string(out)) == "true"
}

// TestDocsTopicsAndAsOf covers D8: one active doc per topic, and every as_of
// must name a commit that exists in this repository.
func TestDocsTopicsAndAsOf(t *testing.T) {
	root := repoRoot(t)
	entries := loadDocRegistry(t, root)
	byTopic := map[string][]string{}
	for _, e := range entries {
		if e.Status == "active" && strings.TrimSpace(e.Topic) != "" {
			byTopic[e.Topic] = append(byTopic[e.Topic], e.Path)
		}
	}
	topics := make([]string, 0, len(byTopic))
	for topic := range byTopic {
		topics = append(topics, topic)
	}
	sort.Strings(topics)
	for _, topic := range topics {
		if paths := byTopic[topic]; len(paths) > 1 {
			sort.Strings(paths)
			t.Errorf("D8: topic %s has %d active docs: %s (keep one active and mark the others reference/todo)", topic, len(paths), strings.Join(paths, ", "))
		}
	}
	if !isGitRepo(root) {
		t.Log("D8: not a git checkout; skipping as_of commit check")
		return
	}
	for _, e := range entries {
		asOf := strings.TrimSpace(e.AsOf)
		if asOf == "" {
			continue
		}
		if err := exec.Command("git", "-C", root, "rev-parse", "--verify", asOf+"^{commit}").Run(); err != nil {
			t.Errorf("D8: %s: as_of %q is not a commit in this repository", e.Path, asOf)
		}
	}
}

var (
	docLinkRe = regexp.MustCompile(`\[[^\]]*\]\(([^)]+)\)`)
	fenceLine = "```"
)

// stripFenced removes fenced code blocks so links shown as examples do not
// count as real links.
func stripFenced(text string) string {
	var b strings.Builder
	inFence := false
	for _, line := range strings.Split(text, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), fenceLine) {
			inFence = !inFence
			continue
		}
		if !inFence {
			b.WriteString(line)
			b.WriteByte('\n')
		}
	}
	return b.String()
}

// TestDocsLinks covers D9: relative .md links in registered docs (and the two
// index files) must resolve. Logs are append-only history and are skipped; an
// archived file with the same stem anywhere under docs/_archive/ counts as
// present (archives live in _archive/<category>/).
func TestDocsLinks(t *testing.T) {
	root := repoRoot(t)
	entries := loadDocRegistry(t, root)
	archiveStems := map[string]bool{}
	if err := filepath.WalkDir(filepath.Join(root, "docs", "_archive"), func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() && strings.HasSuffix(d.Name(), ".md") && d.Name() != "README.md" {
			archiveStems[strings.TrimSuffix(d.Name(), ".md")] = true
		}
		return nil
	}); err != nil {
		t.Fatalf("walk docs/_archive: %v", err)
	}
	check := func(rel string, data []byte) {
		for _, m := range docLinkRe.FindAllStringSubmatch(stripFenced(string(data)), -1) {
			target := strings.TrimSpace(m[1])
			if i := strings.IndexAny(target, " \t"); i >= 0 {
				target = target[:i]
			}
			target = strings.Trim(target, "<>")
			if target == "" || strings.HasPrefix(target, "#") || strings.HasPrefix(target, "/") || strings.Contains(target, "://") || strings.HasPrefix(target, "mailto:") {
				continue
			}
			if i := strings.IndexByte(target, '#'); i >= 0 {
				target = target[:i]
			}
			if !strings.HasSuffix(target, ".md") {
				continue
			}
			resolved := filepath.Clean(filepath.Join(filepath.Dir(filepath.FromSlash(rel)), filepath.FromSlash(target)))
			if info, err := os.Stat(filepath.Join(root, resolved)); err == nil && !info.IsDir() {
				continue
			}
			stem := strings.TrimSuffix(filepath.Base(target), ".md")
			if archiveStems[stem] {
				continue
			}
			t.Errorf("D9: %s -> %s: no such file", rel, target)
		}
	}
	for _, e := range entries {
		if e.Status == "log" {
			continue
		}
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(e.Path)))
		if err != nil {
			continue // D1 reports a missing registered file
		}
		check(e.Path, data)
	}
	for _, rel := range []string{docReadmePath, "docs/reference/README.md"} {
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			continue
		}
		check(rel, data)
	}
}

// TestDocsAppendOnly covers D10: a log doc may only grow. The committed
// version (HEAD, CRLF-normalized) must be a prefix of the working copy, so
// rewriting history fails. A log that is not in HEAD yet (new file) is fine.
func TestDocsAppendOnly(t *testing.T) {
	root := repoRoot(t)
	if !isGitRepo(root) {
		t.Log("D10: not a git checkout; skipping append-only check")
		return
	}
	entries := loadDocRegistry(t, root)
	for _, e := range entries {
		if e.Status != "log" {
			continue
		}
		if err := exec.Command("git", "-C", root, "cat-file", "-e", "HEAD:"+e.Path).Run(); err != nil {
			continue // new log, not committed yet
		}
		old, err := exec.Command("git", "-C", root, "show", "HEAD:"+e.Path).Output()
		if err != nil {
			t.Errorf("D10: %s: read HEAD version: %v", e.Path, err)
			continue
		}
		cur, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(e.Path)))
		if err != nil {
			t.Errorf("D10: %s: %v", e.Path, err)
			continue
		}
		oldText := strings.ReplaceAll(string(old), "\r\n", "\n")
		curText := strings.ReplaceAll(string(cur), "\r\n", "\n")
		if !strings.HasPrefix(curText, oldText) {
			t.Errorf("D10: %s: history was rewritten (a log may only append; the committed text must stay a prefix)", e.Path)
		}
	}
}

// TestDocsFacts covers D11: docs/generated/facts.md matches a fresh
// computation. With YY_FACTS_UPDATE=1 the file is regenerated first. The
// commit.* keys record the HEAD at generation time and are not checked.
func TestDocsFacts(t *testing.T) {
	root := repoRoot(t)
	facts, err := computeFacts(root)
	if err != nil {
		t.Fatalf("compute facts: %v", err)
	}
	if os.Getenv(factsUpdateEnv) == "1" {
		if err := writeFacts(root, facts); err != nil {
			t.Fatalf("write %s: %v", factsPath, err)
		}
	}
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(factsPath)))
	if err != nil {
		t.Fatalf("D11: read %s: %v (generate it with %s=1 go test ./internal/archtest -run TestDocsFacts -count=1)", factsPath, err, factsUpdateEnv)
	}
	got, _, err := parseFacts(string(data))
	if err != nil {
		t.Fatalf("D11: %s: %v", factsPath, err)
	}
	for _, key := range facts.Keys {
		if strings.HasPrefix(key, "commit.") {
			continue
		}
		want := facts.Values[key]
		have, ok := got[key]
		if !ok {
			t.Errorf("D11: %s: missing %s (want %s; run %s=1 go test ./internal/archtest -run TestDocsFacts -count=1)", factsPath, key, want, factsUpdateEnv)
			continue
		}
		if have != want {
			t.Errorf("D11: %s: %s = %q, want %q (run %s=1 go test ./internal/archtest -run TestDocsFacts -count=1)", factsPath, key, have, want, factsUpdateEnv)
		}
	}
	for key := range got {
		if strings.HasPrefix(key, "commit.") {
			continue
		}
		if _, ok := facts.Values[key]; !ok {
			t.Errorf("D11: %s: unexpected key %s", factsPath, key)
		}
	}
}

// docHandNumberRe matches hand-written "current" numbers in active docs:
// tool counts, golden counts, Test* counts, file/line totals and package
// counts. Those drift with every code change, so active docs should cite
// generated/facts.md instead. D13 flags every match not exempted on the
// same line.
var docHandNumberRe = regexp.MustCompile(`\b\d+\s*(?:个(?:原生)?工具|个包|条\s*golden|个\s*` + "`" + `?Test\*?` + "`" + `?|(?:个)?\s*(?:生产|测试)?文件\s*/\s*[\d,]+\s*行)`)

// docFactsExempt lists the tokens that exempt a line from D13: a citation of
// facts.md, an explicit measurement or history marker, a budget/threshold,
// or the explicit end-of-line marker.
var docFactsExempt = []string{
	"facts.md", "实测", "历史", "目标", "≤", "≥", "当时", "取代", "后改为", "原为", "快照", "<!-- facts:ignore -->",
}

// TestDocsNoHandNumbers covers D13: active docs must not state current tool,
// golden, Test*, file/line or package counts by hand; cite
// docs/generated/facts.md instead. Historical snapshots and measurements are
// exempt when the line says so (see docFactsExempt).
func TestDocsNoHandNumbers(t *testing.T) {
	root := repoRoot(t)
	entries := loadDocRegistry(t, root)
	for _, e := range entries {
		if e.Status != "active" {
			continue
		}
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(e.Path)))
		if err != nil {
			continue // D1 reports a missing registered file
		}
		inFence := false
		for i, line := range strings.Split(string(data), "\n") {
			if strings.HasPrefix(strings.TrimSpace(line), fenceLine) {
				inFence = !inFence
				continue
			}
			if inFence {
				continue
			}
			exempt := false
			for _, tok := range docFactsExempt {
				if strings.Contains(line, tok) {
					exempt = true
					break
				}
			}
			if exempt {
				continue
			}
			for _, m := range docHandNumberRe.FindAllString(line, -1) {
				t.Errorf("D13: %s:%d: hand-written current number %q in an active doc; cite generated/facts.md instead (or mark the line as history with 历史/实测/快照, or append <!-- facts:ignore -->)", e.Path, i+1, strings.TrimSpace(m))
			}
		}
	}
}

// TestDocsArchiveCategories covers D14: archived markdown must live in one of
// the three category dirs under docs/_archive/ (outdated/implemented/not-doing),
// and every archived file must be listed in docs/_archive/README.md by
// "<category>/<file>".
func TestDocsArchiveCategories(t *testing.T) {
	root := repoRoot(t)
	archiveDir := filepath.Join(root, "docs", "_archive")
	allowed := map[string]bool{}
	for _, c := range docArchiveCats {
		allowed[c] = true
	}
	readme, err := os.ReadFile(filepath.Join(archiveDir, "README.md"))
	if err != nil {
		t.Fatalf("D14: read docs/_archive/README.md: %v", err)
	}
	readmeText := string(readme)
	err = filepath.WalkDir(archiveDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if path == archiveDir {
				return nil
			}
			if filepath.Dir(path) == archiveDir && !allowed[d.Name()] {
				t.Errorf("D14: docs/_archive/%s: unknown archive category (want one of %s)", d.Name(), strings.Join(docArchiveCats, ", "))
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(d.Name(), ".md") || d.Name() == "README.md" {
			return nil
		}
		rel, relErr := filepath.Rel(archiveDir, path)
		if relErr != nil {
			rel = path
		}
		rel = filepath.ToSlash(rel)
		parts := strings.Split(rel, "/")
		if len(parts) != 2 || !allowed[parts[0]] {
			t.Errorf("D14: docs/_archive/%s: archived file must sit directly under outdated/, implemented/ or not-doing/", rel)
			return nil
		}
		if !strings.Contains(readmeText, rel) {
			t.Errorf("D14: docs/_archive/%s: not listed in docs/_archive/README.md (add a row with %q)", rel, rel)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk docs/_archive: %v", err)
	}
}
