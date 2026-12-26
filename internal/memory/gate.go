// Zero-injection gate: the <memory> block of a chat's first message lists
// only the notes that match what the person asked. When nothing matches, the
// block keeps the instructions and says so, instead of spending up to 8 KB
// on an index nobody asked for.
package memory

import (
	"sort"
	"strings"
)

const (
	// gateMinScore is how relevant a note must be to be listed: one hit in
	// its name (3), one hit in its description (2) or two hits in its body.
	gateMinScore = 2
	// gateMinTermLen is the shortest ASCII word the gate matches on.
	gateMinTermLen = 2
)

// gateStopTerms are words too common to mean anything about a note.
var gateStopTerms = map[string]bool{
	"the": true, "and": true, "for": true, "are": true, "but": true, "not": true,
	"you": true, "all": true, "any": true, "can": true, "had": true, "her": true,
	"was": true, "one": true, "our": true, "out": true, "has": true, "his": true,
	"how": true, "its": true, "may": true, "new": true, "now": true, "old": true,
	"see": true, "two": true, "way": true, "who": true, "did": true, "get": true,
	"let": true, "put": true, "say": true, "she": true, "too": true, "use": true,
	"what": true, "when": true, "where": true, "which": true, "while": true,
	"this": true, "that": true, "these": true, "those": true, "with": true,
	"from": true, "into": true, "onto": true, "over": true, "under": true,
	"about": true, "after": true, "before": true, "again": true, "also": true,
	"been": true, "being": true, "both": true, "each": true, "more": true,
	"most": true, "some": true, "such": true, "than": true, "then": true,
	"there": true, "here": true, "they": true, "them": true, "their": true,
	"have": true, "will": true, "would": true, "could": true, "should": true,
	"please": true, "thanks": true, "thank": true, "hello": true, "help": true,
	"just": true, "like": true, "make": true, "need": true, "want": true,
	"does": true, "doing": true, "done": true, "your": true, "yours": true,
	"mine": true, "very": true, "really": true, "thing": true, "things": true,
	"something": true, "anything": true, "everything": true, "nothing": true,
}

// gateTerms splits a message into the terms the gate matches on: lower-case
// ASCII words of two or more characters that are not stop words, and the
// character bigrams of each run of Chinese characters. A blank message
// returns nil, which turns the gate off (every note is listed).
func gateTerms(q string) []string {
	if strings.TrimSpace(q) == "" {
		return nil
	}
	seen := map[string]bool{}
	out := make([]string, 0, 8)
	add := func(t string) {
		if t == "" || seen[t] {
			return
		}
		seen[t] = true
		out = append(out, t)
	}
	var han []rune
	var word []rune
	flushHan := func() {
		for i := 0; i+1 < len(han); i++ {
			add(string(han[i : i+2]))
		}
		han = han[:0]
	}
	flushWord := func() {
		if len(word) == 0 {
			return
		}
		w := strings.ToLower(string(word))
		word = word[:0]
		if len(w) >= gateMinTermLen && !gateStopTerms[w] {
			add(w)
		}
	}
	for _, r := range q {
		switch {
		case r >= 0x4E00 && r <= 0x9FFF:
			flushWord()
			han = append(han, r)
		case r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_' || r == '-':
			flushHan()
			word = append(word, r)
		default:
			flushWord()
			flushHan()
		}
	}
	flushWord()
	flushHan()
	return out
}

// noteRelevance scores how well a note matches the query terms: a term in
// the name counts 3, in the description 2, in the body 1.
func noteRelevance(e Entry, terms []string) int {
	if len(terms) == 0 {
		return 0
	}
	name := strings.ToLower(e.Name)
	desc := strings.ToLower(e.Description)
	body := strings.ToLower(e.Content)
	score := 0
	for _, t := range terms {
		switch {
		case strings.Contains(name, t):
			score += 3
		case strings.Contains(desc, t):
			score += 2
		case strings.Contains(body, t):
			score++
		}
	}
	return score
}

// indexFor is indexLimited with the zero-injection gate: when terms is not
// nil, only notes whose relevance reaches gateMinScore are listed, and Total
// is how many matched.
func (s *Store) indexFor(scope Scope, projectPath string, limit int, terms []string) (Index, error) {
	if terms == nil {
		return s.indexLimited(scope, projectPath, limit)
	}
	entries, err := s.List(scope, projectPath)
	if err != nil {
		return Index{}, err
	}
	idx := Index{}
	if limit <= 0 {
		return idx, nil
	}
	type scored struct {
		e     Entry
		score int
	}
	var ranked []scored
	for _, e := range entries {
		if sc := noteRelevance(e, terms); sc >= gateMinScore {
			ranked = append(ranked, scored{e: e, score: sc})
		}
	}
	// Rank by relevance before applying the byte budget so marginal matches
	// listed early cannot crowd out the strongest notes.
	sort.SliceStable(ranked, func(i, j int) bool {
		if ranked[i].score != ranked[j].score {
			return ranked[i].score > ranked[j].score
		}
		if ranked[i].e.Updated != ranked[j].e.Updated {
			return ranked[i].e.Updated > ranked[j].e.Updated
		}
		return ranked[i].e.Name < ranked[j].e.Name
	})
	for _, item := range ranked {
		e := item.e
		idx.Total++
		line := indexLine(e)
		if idx.Shown > 0 && usedBytes(idx.Lines)+len(line)+1+120 > limit {
			continue
		}
		if idx.Shown == 0 && len(line) > limit {
			line = line[:limit]
		}
		idx.Lines = append(idx.Lines, line)
		idx.Shown++
	}
	return idx, nil
}
