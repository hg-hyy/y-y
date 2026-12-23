package library

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Hit is one search result: the item, its score and a short body excerpt
// around the first matched term.
type Hit struct {
	Item    Item
	Score   int
	Snippet string
}

// Search finds items that contain every term of query (case-insensitive),
// optionally restricted to items carrying every listed tag. A match in the
// title counts more than one in the body. An empty query lists the newest
// items, so the index can be browsed by calling search with no words.
func (s *Store) Search(query string, tags []string, limit int) ([]Hit, error) {
	items, err := s.Load()
	if err != nil {
		return nil, err
	}
	if limit <= 0 {
		limit = 10
	}
	if limit > 50 {
		limit = 50
	}
	terms := strings.Fields(strings.ToLower(query))
	var wantTags []string
	for _, t := range tags {
		if t = strings.ToLower(strings.TrimSpace(t)); t != "" {
			wantTags = append(wantTags, t)
		}
	}
	var hits []Hit
	// Newest first when browsing; scored results sort below.
	for i := len(items) - 1; i >= 0; i-- {
		it := items[i]
		if !hasTags(it, wantTags) {
			continue
		}
		if len(terms) == 0 {
			hits = append(hits, Hit{Item: it, Snippet: snippetOf(it.Summary, 160)})
			continue
		}
		body := s.readBody(it)
		title := strings.ToLower(it.Title)
		tagText := strings.ToLower(strings.Join(it.Tags, " "))
		summary := strings.ToLower(it.Summary)
		lowerBody := strings.ToLower(body)
		score := 0
		ok := true
		for _, term := range terms {
			wt := countCapped(strings.ToLower(title), term, 8)
			gt := countCapped(tagText, term, 4)
			st := countCapped(summary, term, 3)
			bt := countCapped(lowerBody, term, 1)
			if wt+gt+st+bt == 0 {
				ok = false
				break
			}
			score += wt + gt + st + bt
		}
		if !ok {
			continue
		}
		hits = append(hits, Hit{Item: it, Score: score, Snippet: bodySnippet(body, terms)})
	}
	if len(terms) > 0 {
		sort.SliceStable(hits, func(i, j int) bool {
			if hits[i].Score != hits[j].Score {
				return hits[i].Score > hits[j].Score
			}
			return hits[i].Item.FetchedAt > hits[j].Item.FetchedAt
		})
	}
	if len(hits) > limit {
		hits = hits[:limit]
	}
	return hits, nil
}

func (s *Store) readBody(it Item) string {
	short := it.Short()
	if it.Path != "" {
		short = strings.TrimSuffix(filepath.Base(it.Path), ".md")
	}
	b, err := os.ReadFile(filepath.Join(s.itemsDir(), short+".md"))
	if err != nil {
		return ""
	}
	_, body, ok := parseItem(string(b))
	if !ok {
		return ""
	}
	return body
}

func hasTags(it Item, want []string) bool {
	for _, w := range want {
		found := false
		for _, have := range it.Tags {
			if strings.EqualFold(have, w) {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

func countCapped(haystack, needle string, weight int) int {
	if needle == "" || haystack == "" {
		return 0
	}
	n := strings.Count(haystack, needle)
	if n > 10 {
		n = 10
	}
	return n * weight
}

// bodySnippet returns a one-line excerpt around the first term found.
func bodySnippet(body string, terms []string) string {
	lower := strings.ToLower(body)
	at := -1
	hitLen := 0
	for _, term := range terms {
		if i := strings.Index(lower, term); i >= 0 && (at < 0 || i < at) {
			at, hitLen = i, len(term)
		}
	}
	if at < 0 {
		return ""
	}
	from := at - 40
	if from < 0 {
		from = 0
	}
	to := at + hitLen + 100
	if to > len(body) {
		to = len(body)
	}
	// Keep the window on rune boundaries.
	for from > 0 && body[from]&0xC0 == 0x80 {
		from--
	}
	for to < len(body) && body[to]&0xC0 == 0x80 {
		to++
	}
	out := strings.Join(strings.Fields(body[from:to]), " ")
	if from > 0 {
		out = "…" + out
	}
	if to < len(body) {
		out += "…"
	}
	return out
}

func snippetOf(s string, max int) string {
	s = strings.Join(strings.Fields(s), " ")
	r := []rune(s)
	if len(r) > max {
		return string(r[:max]) + "…"
	}
	return s
}
