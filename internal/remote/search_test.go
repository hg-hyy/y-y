package remote

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"
)

func TestSearchSessionsToolValidationAndOutput(t *testing.T) {
	var mu sync.Mutex
	var gotQuery string
	var gotLimit int
	var calls int
	host := &fakeHost{}
	host.searchFn = func(_ context.Context, query string, limit int) (SearchResult, error) {
		mu.Lock()
		gotQuery, gotLimit = query, limit
		calls++
		mu.Unlock()
		if query == "boom" {
			return SearchResult{}, errors.New("search timed out")
		}
		return SearchResult{
			Sessions: []SearchSession{{
				ID:    "s1",
				Title: "Alpha",
				Hits: []SearchHit{{
					Turn:    2,
					Snippet: "find needle here",
					Spans:   []SearchSpan{{Start: 5, End: 11}},
				}},
			}},
			Total:     3,
			Skipped:   1,
			Truncated: true,
		}, nil
	}
	s, _, rt := newTestServer(t, host, nil)
	addr := s.Listening()
	dev, tok, _ := pairDevice(t, s, rt, addr, "phone")
	cs := connect(t, addr, rt, dev.ID, tok)

	// Query is trimmed; a missing limit falls back to the default.
	out, err := callText(t, cs, "yy_search_sessions", map[string]any{"query": "  needle  "})
	if err != nil {
		t.Fatalf("yy_search_sessions: %v", err)
	}
	mu.Lock()
	q, l := gotQuery, gotLimit
	mu.Unlock()
	if q != "needle" || l != SearchDefaultLimit {
		t.Fatalf("host got query=%q limit=%d, want needle/%d", q, l, SearchDefaultLimit)
	}
	var res SearchResult
	if err := json.Unmarshal([]byte(out), &res); err != nil {
		t.Fatalf("result %s: %v", out, err)
	}
	if res.Total != 3 || res.Skipped != 1 || !res.Truncated || len(res.Sessions) != 1 {
		t.Fatalf("result = %+v", res)
	}
	hit := res.Sessions[0].Hits[0]
	if res.Sessions[0].ID != "s1" || res.Sessions[0].Title != "Alpha" || hit.Turn != 2 ||
		hit.Snippet != "find needle here" || len(hit.Spans) != 1 || hit.Spans[0] != (SearchSpan{Start: 5, End: 11}) {
		t.Fatalf("session/hit = %+v / %+v", res.Sessions[0], hit)
	}

	// Limit is clamped to the maximum and passed through when in range.
	for _, tc := range []struct {
		in   int
		want int
	}{{in: SearchMaxLimit + 50, want: SearchMaxLimit}, {in: 7, want: 7}} {
		if _, err := callText(t, cs, "yy_search_sessions", map[string]any{"query": "needle", "limit": tc.in}); err != nil {
			t.Fatalf("limit %d: %v", tc.in, err)
		}
		mu.Lock()
		l := gotLimit
		mu.Unlock()
		if l != tc.want {
			t.Fatalf("limit %d reached host as %d, want %d", tc.in, l, tc.want)
		}
	}

	// Invalid queries never reach the host.
	before := calls
	for _, args := range []map[string]any{
		{},
		{"query": "   "},
		{"query": strings.Repeat("x", SearchMaxQueryRunes+1)},
	} {
		if _, err := callText(t, cs, "yy_search_sessions", args); err == nil ||
			(!strings.Contains(err.Error(), "query is required") && !strings.Contains(err.Error(), "query is too long")) {
			t.Fatalf("args %v = %v, want query validation error", args, err)
		}
	}
	if calls != before {
		t.Fatalf("invalid queries reached the host %d times", calls-before)
	}

	// A host error is returned as the tool error.
	if _, err := callText(t, cs, "yy_search_sessions", map[string]any{"query": "boom"}); err == nil || !strings.Contains(err.Error(), "search timed out") {
		t.Fatalf("host error = %v, want search timed out", err)
	}
}

func TestSearchSessionsRequiresReadScope(t *testing.T) {
	host := &fakeHost{}
	host.searchFn = func(context.Context, string, int) (SearchResult, error) {
		return SearchResult{}, nil
	}
	var mu sync.Mutex
	var audits []string
	s, _, rt := newTestServer(t, host, func(o *Options) {
		o.Audit = func(kind, detail string) {
			mu.Lock()
			audits = append(audits, kind+" "+detail)
			mu.Unlock()
		}
	})
	addr := s.Listening()
	dev, tok, _ := pairDevice(t, s, rt, addr, "phone")
	cs := connect(t, addr, rt, dev.ID, tok)

	if _, err := callText(t, cs, "yy_search_sessions", map[string]any{"query": "needle"}); err != nil {
		t.Fatalf("read scope call: %v", err)
	}
	if ok, err := s.SetScopes(dev.ID, []string{ScopeChat}); err != nil || !ok {
		t.Fatalf("SetScopes: %v %v", ok, err)
	}
	if _, err := callText(t, cs, "yy_search_sessions", map[string]any{"query": "needle"}); err == nil || !strings.Contains(err.Error(), "forbidden") {
		t.Fatalf("chat-only call = %v, want forbidden", err)
	}
	mu.Lock()
	all := append([]string(nil), audits...)
	mu.Unlock()
	wantOK := "remote.call device " + dev.ID + " yy_search_sessions"
	wantRefused := wantOK + " refused (scope)"
	foundOK, foundRefused := false, false
	for _, a := range all {
		if a == wantOK {
			foundOK = true
		}
		if a == wantRefused {
			foundRefused = true
		}
	}
	if !foundOK || !foundRefused {
		t.Fatalf("audits = %v, want %q and %q", all, wantOK, wantRefused)
	}
}
