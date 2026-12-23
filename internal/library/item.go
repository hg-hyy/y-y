package library

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// Item is one entry of the library: a row of index.jsonl and the front
// matter of items/<id>.md.
type Item struct {
	ID        string   `json:"id"`
	Title     string   `json:"title"`
	Source    string   `json:"source"` // url or file
	Origin    string   `json:"origin,omitempty"`
	FetchedAt string   `json:"fetched_at"`
	Tags      []string `json:"tags,omitempty"`
	Summary   string   `json:"summary,omitempty"`
	Lines     int      `json:"lines"`
	Path      string   `json:"path"`
	Raw       string   `json:"raw,omitempty"`
	Chars     int      `json:"chars,omitempty"`
}

// Short is the id without its "sha256:" prefix: the part a citation shows.
func (it Item) Short() string { return strings.TrimPrefix(it.ID, "sha256:") }

// meta is what a caller supplies about a source before it is stored.
type meta struct {
	title   string
	source  string
	origin  string
	tags    []string
	summary string
	fetched time.Time
	rawExt  string
}

// writeItem writes items/<short>.md: the front matter then the body.
func (s *Store) writeItem(it Item, text string) error {
	if err := os.MkdirAll(s.itemsDir(), 0o755); err != nil {
		return err
	}
	var b strings.Builder
	b.WriteString("---\n")
	fmt.Fprintf(&b, "id: %s\n", it.ID)
	fmt.Fprintf(&b, "title: %s\n", oneLine(it.Title))
	fmt.Fprintf(&b, "source: %s\n", oneLine(it.Source))
	if it.Origin != "" {
		fmt.Fprintf(&b, "origin: %s\n", oneLine(it.Origin))
	}
	fmt.Fprintf(&b, "fetched_at: %s\n", it.FetchedAt)
	if len(it.Tags) > 0 {
		fmt.Fprintf(&b, "tags: [%s]\n", strings.Join(it.Tags, ", "))
	}
	if it.Summary != "" {
		fmt.Fprintf(&b, "summary: %s\n", oneLine(it.Summary))
	}
	fmt.Fprintf(&b, "lines: %d\n", it.Lines)
	if it.Raw != "" {
		fmt.Fprintf(&b, "raw: %s\n", it.Raw)
	}
	fmt.Fprintf(&b, "chars: %d\n", it.Chars)
	b.WriteString("---\n\n")
	b.WriteString(text)
	if !strings.HasSuffix(text, "\n") {
		b.WriteByte('\n')
	}
	return writeFileAtomic(filepath.Join(s.itemsDir(), it.Short()+".md"), []byte(b.String()))
}

// parseItem reads items/<id>.md back into an item and its body text.
func parseItem(md string) (Item, string, bool) {
	md = strings.ReplaceAll(md, "\r\n", "\n")
	if !strings.HasPrefix(md, "---\n") {
		return Item{}, "", false
	}
	rest := md[4:]
	end := strings.Index(rest, "\n---\n")
	if end < 0 {
		return Item{}, "", false
	}
	head, body := rest[:end], rest[end+5:]
	body = strings.TrimPrefix(body, "\n")
	var it Item
	for _, line := range strings.Split(head, "\n") {
		k, v, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		k, v = strings.TrimSpace(k), strings.TrimSpace(v)
		switch k {
		case "id":
			it.ID = v
		case "title":
			it.Title = v
		case "source":
			it.Source = v
		case "origin":
			it.Origin = v
		case "fetched_at":
			it.FetchedAt = v
		case "tags":
			it.Tags = parseTags(v)
		case "summary":
			it.Summary = v
		case "lines":
			it.Lines, _ = strconv.Atoi(v)
		case "raw":
			it.Raw = v
		case "chars":
			it.Chars, _ = strconv.Atoi(v)
		}
	}
	if it.ID == "" {
		return Item{}, "", false
	}
	short := strings.TrimPrefix(it.ID, "sha256:")
	it.Path = "items/" + short + ".md"
	if it.Lines == 0 {
		it.Lines = countLines(cleanBody(body))
	}
	return it, body, true
}

// ItemText returns the stored item and its body lines.
func (s *Store) ItemText(id string) (Item, []string, error) {
	items, err := s.Load()
	if err != nil {
		return Item{}, nil, err
	}
	it, ok := findItem(items, id)
	if !ok {
		return Item{}, nil, fmt.Errorf("no library item matches %q", id)
	}
	b, err := os.ReadFile(filepath.Join(s.itemsDir(), it.Short()+".md"))
	if err != nil {
		return Item{}, nil, err
	}
	parsed, body, ok := parseItem(string(b))
	if !ok {
		return Item{}, nil, fmt.Errorf("item %s is not a library item", it.Short())
	}
	if parsed.Lines > 0 {
		it = parsed
	}
	body = strings.TrimRight(cleanBody(body), "\n")
	lines := strings.Split(body, "\n")
	if body == "" {
		lines = []string{}
	}
	return it, lines, nil
}

// findItem looks an item up by id, "sha256:<hex>" or "lib:<hex>" and by a
// unique hex prefix of at least four characters.
func findItem(items []Item, id string) (Item, bool) {
	q := strings.ToLower(strings.TrimSpace(id))
	q = strings.TrimPrefix(q, "lib:")
	q = strings.TrimPrefix(q, "sha256:")
	q = strings.TrimPrefix(q, "#")
	q = strings.TrimSpace(q)
	if q == "" {
		return Item{}, false
	}
	var hit Item
	found := false
	for _, it := range items {
		short := strings.ToLower(it.Short())
		if short == q || strings.ToLower(it.ID) == "sha256:"+q {
			return it, true
		}
		if len(q) >= 4 && strings.HasPrefix(short, q) {
			if found {
				return Item{}, false
			}
			hit, found = it, true
		}
	}
	return hit, found
}

func parseTags(v string) []string {
	v = strings.TrimSpace(v)
	v = strings.TrimPrefix(v, "[")
	v = strings.TrimSuffix(v, "]")
	var out []string
	for _, t := range strings.Split(v, ",") {
		if t = cleanLine(t); t != "" {
			out = append(out, t)
		}
	}
	return mergeTags(nil, out)
}

// mergeTags appends new tags in order, case-insensitively unique, bounded by
// MaxTags and MaxTagRunes.
func mergeTags(have, add []string) []string {
	out := append([]string(nil), have...)
	seen := map[string]bool{}
	for _, t := range out {
		seen[strings.ToLower(t)] = true
	}
	for _, t := range add {
		t = cleanLine(t)
		if t == "" || seen[strings.ToLower(t)] {
			continue
		}
		if r := []rune(t); len(r) > MaxTagRunes {
			t = string(r[:MaxTagRunes])
		}
		if len(out) >= MaxTags {
			break
		}
		seen[strings.ToLower(t)] = true
		out = append(out, t)
	}
	return out
}

func tagsKey(tags []string) string { return strings.Join(tags, ",") }

// cleanLine folds a value onto one line: front matter is one key per line.
func cleanLine(s string) string { return strings.Join(strings.Fields(s), " ") }

func oneLine(s string) string { return cleanLine(s) }

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

// cleanBody normalizes line endings, drops a BOM and trims blank edges.
func cleanBody(s string) string {
	s = strings.TrimPrefix(s, "\ufeff")
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	return strings.TrimSpace(s)
}

// clipText cuts text to at most n bytes without splitting a rune.
func clipText(s string, n int) string {
	if len(s) <= n {
		return s
	}
	cut := n
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut]
}

func countLines(s string) int {
	if strings.TrimSpace(s) == "" {
		return 0
	}
	return strings.Count(s, "\n") + 1
}

// cleanExt keeps a short alphanumeric extension with its dot, or "".
func cleanExt(ext string) string {
	ext = strings.ToLower(strings.TrimSpace(ext))
	if !strings.HasPrefix(ext, ".") {
		ext = "." + ext
	}
	if ext == "." || len(ext) > 9 {
		return ""
	}
	for _, r := range ext[1:] {
		if (r < 'a' || r > 'z') && (r < '0' || r > '9') {
			return ""
		}
	}
	return ext
}
