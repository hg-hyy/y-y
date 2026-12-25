package memory

import (
	"sort"
	"strings"
)

// idfStop adds CJK function bigrams and extra English filler to the gate's
// stop list when scoring explicit search queries.
var extraQueryStops = map[string]bool{
	"ing": true, "ion": true, "ers": true, "可以": true, "什么": true, "怎么": true, "这个": true, "那个": true,
}

// queryTerms splits a search query into lower-case lexical terms (ASCII words
// and CJK bigrams plus single non-stop CJK chars for short queries).
func queryTerms(q string) []string {
	terms := gateTerms(q)
	if len(terms) == 0 {
		return []string{q}
	}
	out := terms[:0]
	for _, t := range terms {
		if extraQueryStops[t] {
			continue
		}
		out = append(out, t)
	}
	if len(out) == 0 {
		return []string{q}
	}
	return out
}

// termScore weights a term hit by field and applies a simple inverse-
// document-frequency boost computed over the candidate notes.
func termScore(name, desc, body string, term string, df, total int) (score int, matched bool) {
	nName, nDesc, nBody := strings.Count(name, term), strings.Count(desc, term), strings.Count(body, term)
	if nName == 0 && nDesc == 0 && nBody == 0 {
		return 0, false
	}
	// Rarer terms across the notes weigh more (2 to 8 base multiplier).
	mult := 2
	if df > 0 && total > 0 {
		// Integer approximation of 2 * (total / df), bounded 2..8.
		mult = min(8, max(2, (2*total)/df))
	}
	return (nName*4 + nDesc*3 + nBody) * mult, true
}

type rankedHit struct {
	e        Entry
	score    int
	snippetQ string
	exact    bool
}

// rankSearchHits scores entries by whole-phrase match first and lexical term
// coverage second, then sorts by score and recency and caps at limit.
func rankSearchHits(entries []Entry, q string, limit int) []Hit {
	terms := queryTerms(q)
	lower := make([]string, len(entries))
	for i, e := range entries {
		lower[i] = strings.ToLower(e.Name + "\n" + e.Description + "\n" + e.Content)
	}
	// Document frequency per term for IDF-like weighting.
	df := make(map[string]int, len(terms))
	for _, t := range terms {
		for i := range lower {
			if strings.Contains(lower[i], t) {
				df[t]++
			}
		}
	}
	var ranked []rankedHit
	for i, e := range entries {
		name, desc, body := strings.ToLower(e.Name), strings.ToLower(e.Description), strings.ToLower(e.Content)
		exact := strings.Contains(lower[i], q)
		score, matched := 0, 0
		bestTerm := q
		for ti, t := range terms {
			s, ok := termScore(name, desc, body, t, df[t], len(entries))
			if ok {
				matched++
				score += s
				if ti == 0 {
					bestTerm = t
				}
			}
		}
		eligible := exact
		if len(terms) == 1 {
			eligible = eligible || matched == 1
		} else if matched >= 2 && matched*5 >= len(terms)*3 { // >= 60% term coverage, at least 2 terms
			eligible = true
		}
		if !eligible {
			continue
		}
		if exact {
			score += 40
			if strings.Contains(name, q) {
				score += 20
			}
		}
		if matched == len(terms) {
			score += 15
		}
		ranked = append(ranked, rankedHit{e: e, score: score, snippetQ: bestTerm, exact: exact})
	}
	sort.SliceStable(ranked, func(i, j int) bool {
		if ranked[i].score != ranked[j].score {
			return ranked[i].score > ranked[j].score
		}
		if ranked[i].e.Updated != ranked[j].e.Updated {
			return ranked[i].e.Updated > ranked[j].e.Updated
		}
		return ranked[i].e.Name < ranked[j].e.Name
	})
	if limit <= 0 {
		limit = 20
	}
	if len(ranked) > limit {
		ranked = ranked[:limit]
	}
	hits := make([]Hit, 0, len(ranked))
	for _, r := range ranked {
		sq := q
		if !strings.Contains(strings.ToLower(r.e.Content), strings.ToLower(q)) {
			sq = r.snippetQ
		}
		hits = append(hits, Hit{Name: r.e.Name, Type: r.e.Type, Description: r.e.Description, Snippet: snippet(r.e.Content, sq)})
	}
	return hits
}
