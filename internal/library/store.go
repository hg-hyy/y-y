// Package library keeps a project's collected sources in .yy/library: the
// original bytes under raw/, one Markdown item per source under items/, a
// JSONL index beside them and a human-readable INDEX.md.
//
// An item is named by the first 12 hex digits of its content hash, so the
// same bytes always land on the same item and adding a source twice changes
// nothing. Citations use that id and a line range: lib:8f3c1a2b9d0e #L12-L20.
package library

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	// MaxItems caps the library: adding a new item past this asks the person
	// to remove old ones rather than growing without bound.
	MaxItems = 500
	// MaxTextBytes caps the text kept in an item; the original bytes stay in
	// raw/ and a note in the item says the text was cut.
	MaxTextBytes = 400_000
	// MaxTags and MaxTagRunes bound an item's tags.
	MaxTags     = 8
	MaxTagRunes = 32
)

// Store is one project's library folder.
type Store struct {
	root string
}

// Open returns the library under a workspace folder.
func Open(workspaceRoot string) *Store {
	return &Store{root: filepath.Join(workspaceRoot, ".yy", "library")}
}

// Root is the library folder.
func (s *Store) Root() string { return s.root }

// IndexPath is the JSONL index.
func (s *Store) IndexPath() string { return filepath.Join(s.root, "index.jsonl") }

// IndexMarkdown is the readable table of contents.
func (s *Store) IndexMarkdown() string { return filepath.Join(s.root, "INDEX.md") }

func (s *Store) itemsDir() string { return filepath.Join(s.root, "items") }
func (s *Store) rawDir() string   { return filepath.Join(s.root, "raw") }

// Load reads index.jsonl; a missing index is rebuilt from items/*.md.
func (s *Store) Load() ([]Item, error) {
	f, err := os.Open(s.IndexPath())
	if errors.Is(err, os.ErrNotExist) {
		return s.Rebuild()
	}
	if err != nil {
		return nil, err
	}
	items, rerr := readIndex(f)
	f.Close()
	if rerr != nil {
		// A damaged index is derived data: rebuild it from items/*.md.
		return s.Rebuild()
	}
	return items, nil
}

// Rebuild rescans items/*.md, rewrites index.jsonl and INDEX.md, and returns
// the items. It is also how a hand-edited item gets back into the index.
func (s *Store) Rebuild() ([]Item, error) {
	entries, err := os.ReadDir(s.itemsDir())
	if errors.Is(err, os.ErrNotExist) {
		return []Item{}, s.WriteIndex(nil)
	}
	if err != nil {
		return nil, err
	}
	items := make([]Item, 0, len(entries))
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(strings.ToLower(e.Name()), ".md") {
			continue
		}
		b, err := os.ReadFile(filepath.Join(s.itemsDir(), e.Name()))
		if err != nil {
			continue
		}
		if it, _, ok := parseItem(string(b)); ok {
			items = append(items, it)
		}
	}
	sortItems(items)
	if err := s.WriteIndex(items); err != nil {
		return nil, err
	}
	return items, nil
}

// WriteIndex writes index.jsonl and INDEX.md for items.
func (s *Store) WriteIndex(items []Item) error {
	sortItems(items)
	if err := os.MkdirAll(s.root, 0o755); err != nil {
		return err
	}
	var b strings.Builder
	for _, it := range items {
		line, err := json.Marshal(it)
		if err != nil {
			return err
		}
		b.Write(line)
		b.WriteByte('\n')
	}
	if err := writeFileAtomic(s.IndexPath(), []byte(b.String())); err != nil {
		return err
	}
	return writeFileAtomic(s.IndexMarkdown(), []byte(indexMarkdown(items)))
}

func readIndex(f *os.File) ([]Item, error) {
	items := []Item{}
	dec := json.NewDecoder(f)
	for {
		var it Item
		if err := dec.Decode(&it); err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			return nil, fmt.Errorf("index.jsonl: %v", err)
		}
		if it.ID != "" {
			items = append(items, it)
		}
	}
	return items, nil
}

func sortItems(items []Item) {
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].FetchedAt != items[j].FetchedAt {
			return items[i].FetchedAt < items[j].FetchedAt
		}
		return items[i].ID < items[j].ID
	})
}

// indexMarkdown renders the human table of contents: newest first, one line
// per item, with the id a report cites and the tags it belongs to.
func indexMarkdown(items []Item) string {
	var b strings.Builder
	b.WriteString("# Library\n\n")
	fmt.Fprintf(&b, "%d items. Cite an item as `lib:<id> #L<first>-<last>`.\n", len(items))
	for i := len(items) - 1; i >= 0; i-- {
		it := items[i]
		title := it.Title
		if title == "" {
			title = it.Short()
		}
		line := fmt.Sprintf("- [%s](items/%s.md) — `lib:%s` · %d lines", title, it.Short(), it.Short(), it.Lines)
		if len(it.Tags) > 0 {
			line += " · " + strings.Join(it.Tags, ", ")
		}
		if it.Origin != "" {
			line += " · " + it.Origin
		}
		b.WriteString(line)
		b.WriteByte('\n')
	}
	return b.String()
}

// store writes one source and returns its item, whether it was new, and an
// error. Identical bytes hit the existing item: tags and summary merge, the
// earlier fetched_at and body stay.
func (s *Store) store(m meta, raw []byte, text string) (Item, bool, error) {
	sum := sha256.Sum256(raw)
	short := hex.EncodeToString(sum[:])[:12]
	id := "sha256:" + short
	items, err := s.Load()
	if err != nil {
		return Item{}, false, err
	}
	existing := -1
	for i := range items {
		if items[i].Short() == short {
			existing = i
			break
		}
	}
	// The same page fetched again may come back byte-different (nonces,
	// rotating banners): a URL item is matched by its origin too, so a
	// re-add merges tags and keeps the body it stored first.
	if existing < 0 && m.source == "url" {
		if origin := normalizeOrigin(m.origin); origin != "" {
			for i := range items {
				if items[i].Source == "url" && normalizeOrigin(items[i].Origin) == origin {
					existing = i
					break
				}
			}
		}
	}
	if existing >= 0 {
		it := items[existing]
		before := tagsKey(it.Tags) + "\x00" + it.Summary
		it.Tags = mergeTags(it.Tags, m.tags)
		if it.Summary == "" {
			it.Summary = cleanLine(m.summary)
		}
		if tagsKey(it.Tags)+"\x00"+it.Summary == before {
			return it, false, nil
		}
		items[existing] = it
		body := text
		if it.Short() != short {
			if b, err := os.ReadFile(filepath.Join(s.itemsDir(), it.Short()+".md")); err == nil {
				if _, old, ok := parseItem(string(b)); ok {
					body = old
				}
			}
		}
		if err := s.writeItem(it, body); err != nil {
			return Item{}, false, err
		}
		return it, false, s.WriteIndex(items)
	}
	if len(items) >= MaxItems {
		return Item{}, false, fmt.Errorf("the library already has %d items (limit %d); remove old files under .yy/library/items and raw, then index again", len(items), MaxItems)
	}

	text = cleanBody(text)
	note := false
	if len(text) > MaxTextBytes {
		text = clipText(text, MaxTextBytes)
		note = true
	}
	now := m.fetched
	if now.IsZero() {
		now = time.Now()
	}
	ext := cleanExt(m.rawExt)
	rawRel := "raw/" + short + ext
	it := Item{
		ID:        id,
		Title:     firstNonEmpty(cleanLine(m.title), short),
		Source:    firstNonEmpty(cleanLine(m.source), "file"),
		Origin:    cleanLine(m.origin),
		FetchedAt: now.Format(time.RFC3339),
		Tags:      mergeTags(nil, m.tags),
		Summary:   cleanLine(m.summary),
		Path:      "items/" + short + ".md",
		Raw:       rawRel,
	}
	if note {
		text += fmt.Sprintf("\n[text stopped at %d characters; the original is %s]", MaxTextBytes, rawRel)
	}
	it.Lines = countLines(text)
	it.Chars = utf8.RuneCountInString(text)

	if err := os.MkdirAll(s.rawDir(), 0o755); err != nil {
		return Item{}, false, err
	}
	if err := writeFileAtomic(filepath.Join(s.root, filepath.FromSlash(rawRel)), raw); err != nil {
		return Item{}, false, err
	}
	if err := s.writeItem(it, text); err != nil {
		return Item{}, false, err
	}
	items = append(items, it)
	if err := s.WriteIndex(items); err != nil {
		return Item{}, false, err
	}
	return it, true, nil
}

func writeFileAtomic(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(name)
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(name)
		return err
	}
	if err := os.Rename(name, path); err != nil {
		os.Remove(name)
		return err
	}
	return nil
}
