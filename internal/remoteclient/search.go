package remoteclient

import (
	"context"
	"encoding/json"
	"strings"
)

// SearchSpan is a rune range [Start, End) in a hit's snippet to highlight.
type SearchSpan struct {
	Start int
	End   int
}

// SearchHit is one content match in a chat: the turn it is in, whether it is
// the reply or an artifact name, the snippet around the words and the rune
// spans of the snippet to highlight.
type SearchHit struct {
	Turn     int
	Reply    bool
	Artifact bool
	Archived bool
	Snippet  string
	Spans    []SearchSpan
}

// SearchSession is one chat with content matches.
type SearchSession struct {
	ID    string
	Title string
	Hits  []SearchHit
}

// SearchResult is what SearchSessions returns: content matches grouped by
// chat, the total number of matches found, how many chats could not be read
// and whether the hit limit dropped matches.
type SearchResult struct {
	Sessions  []SearchSession
	Total     int
	Skipped   int
	Truncated bool
}

// SearchSessions searches the text of chats in the remote workspace. It is
// read-only; an older desktop that does not offer yy_search_sessions answers
// an error, and the caller hides the content group.
func (c *Client) SearchSessions(ctx context.Context, query string, limit int) (SearchResult, error) {
	args := map[string]any{"query": query}
	if limit > 0 {
		args["limit"] = limit
	}
	text, err := c.Call(ctx, "yy_search_sessions", args)
	if err != nil {
		return SearchResult{}, err
	}
	return ParseSearchResult(text), nil
}

// ParseSearchResult reads yy_search_sessions' JSON answer. A malformed or
// empty answer yields an empty result so the content group stays hidden
// instead of failing the screen.
func ParseSearchResult(text string) SearchResult {
	text = strings.TrimSpace(text)
	if text == "" {
		return SearchResult{}
	}
	var raw struct {
		Sessions []struct {
			ID    string `json:"id"`
			Title string `json:"title"`
			Hits  []struct {
				Turn     int    `json:"turn"`
				Reply    bool   `json:"reply"`
				Artifact bool   `json:"artifact"`
				Archived bool   `json:"archived"`
				Snippet  string `json:"snippet"`
				Spans    []struct {
					Start int `json:"start"`
					End   int `json:"end"`
				} `json:"spans"`
			} `json:"hits"`
		} `json:"sessions"`
		Total     int  `json:"total"`
		Skipped   int  `json:"skipped"`
		Truncated bool `json:"truncated"`
	}
	if err := json.Unmarshal([]byte(text), &raw); err != nil {
		return SearchResult{}
	}
	out := SearchResult{Total: raw.Total, Skipped: raw.Skipped, Truncated: raw.Truncated}
	for _, s := range raw.Sessions {
		if s.ID == "" || len(s.Hits) == 0 {
			continue
		}
		ss := SearchSession{ID: s.ID, Title: s.Title}
		for _, h := range s.Hits {
			if h.Snippet == "" {
				continue
			}
			hit := SearchHit{Turn: h.Turn, Reply: h.Reply, Artifact: h.Artifact, Archived: h.Archived, Snippet: h.Snippet}
			for _, sp := range h.Spans {
				if sp.Start >= 0 && sp.End > sp.Start {
					hit.Spans = append(hit.Spans, SearchSpan{Start: sp.Start, End: sp.End})
				}
			}
			ss.Hits = append(ss.Hits, hit)
		}
		if len(ss.Hits) > 0 {
			out.Sessions = append(out.Sessions, ss)
		}
	}
	if out.Total < 0 {
		out.Total = 0
	}
	if out.Total == 0 {
		for _, s := range out.Sessions {
			out.Total += len(s.Hits)
		}
	}
	return out
}
