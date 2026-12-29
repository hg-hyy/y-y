// Remote chat search: yy_search_sessions runs the same read-only scan as
// /search over the chats of the remote workspace, so the phone's content
// group and the desktop panel can never drift apart. It reads only chat
// transcripts and writes nothing.
package app

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"yy/internal/mcp"
	"yy/internal/remote"
	"yy/internal/transcript"
)

// remoteSearchTimeout bounds one remote scan: the tool answers an explicit
// error instead of holding the phone's request open.
const remoteSearchTimeout = 5 * time.Second

// remoteSearchMaxPerConv caps the hits one chat contributes to a remote
// result, so one long chat cannot crowd out the rest.
const remoteSearchMaxPerConv = 5

// SearchSessions scans the text of chats in the remote workspace for query:
// user messages, replies, artifact names and archived turns, the same scan
// /search runs, read-only and with no index. Side chats and chats outside
// the remote workspace are never searched; title matches are left out
// because the clients filter titles locally.
func (h *appRemoteHost) SearchSessions(ctx context.Context, query string, limit int) (remote.SearchResult, error) {
	q := strings.TrimSpace(query)
	if q == "" {
		return remote.SearchResult{}, errors.New("query is required")
	}
	if utf8.RuneCountInString(q) > remote.SearchMaxQueryRunes {
		return remote.SearchResult{}, errors.New("query is too long")
	}
	if limit <= 0 {
		limit = remote.SearchDefaultLimit
	}
	if limit > remote.SearchMaxLimit {
		limit = remote.SearchMaxLimit
	}
	a := h.a
	var snap searchSnapshot
	var ws string
	a.onUI(func() {
		snap = a.searchSnapshot()
		ws = a.remoteWorkspaceRoot(a.cfgCopy())
	})
	ctx, cancel := context.WithTimeout(ctx, remoteSearchTimeout)
	defer cancel()
	opt := searchOptions{
		skipTitle:  true,
		maxHits:    limit,
		maxPerConv: remoteSearchMaxPerConv,
		scope: func(id string, meta transcript.Meta) bool {
			if ws == "" {
				return false
			}
			return mcp.SessionInWorkspace(id, meta, ws)
		},
	}
	res, err := a.runSearch(ctx, q, opt, snap)
	if err != nil {
		switch {
		case errors.Is(err, context.DeadlineExceeded):
			return remote.SearchResult{}, errors.New("search timed out")
		case errors.Is(err, context.Canceled):
			return remote.SearchResult{}, errors.New("search canceled")
		default:
			return remote.SearchResult{}, errors.New("search failed")
		}
	}
	out := remote.SearchResult{Total: res.total, Skipped: res.skipped, Truncated: res.truncated}
	idx := map[string]int{}
	for _, hit := range res.hits {
		if hit.titleHit {
			continue
		}
		i, ok := idx[hit.sid]
		if !ok {
			i = len(out.Sessions)
			idx[hit.sid] = i
			out.Sessions = append(out.Sessions, remote.SearchSession{ID: hit.sid, Title: hit.title})
		}
		out.Sessions[i].Hits = append(out.Sessions[i].Hits, remote.SearchHit{
			Turn:     hit.turn,
			Reply:    hit.reply,
			Artifact: hit.artifact,
			Archived: hit.archived,
			Snippet:  hit.snippet,
			Spans:    remoteSpans(hit.spans),
		})
	}
	return out, nil
}

// remoteSpans converts the scan's rune spans to the wire type.
func remoteSpans(in []textSpan) []remote.SearchSpan {
	if len(in) == 0 {
		return nil
	}
	out := make([]remote.SearchSpan, len(in))
	for i, sp := range in {
		out[i] = remote.SearchSpan{Start: sp.start, End: sp.end}
	}
	return out
}
