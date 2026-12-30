package main

import (
	"context"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo"

	"yy/internal/remote"
	"yy/internal/remoteclient"
)

// searchHost is a testHost that lists two chats and answers content
// searches with one match, recording the query the phone sent.
type searchHost struct {
	testHost
	mu    sync.Mutex
	query string
	limit int
}

func (h *searchHost) Sessions(context.Context) ([]remote.SessionInfo, error) {
	return []remote.SessionInfo{
		{ID: "s1", Title: "Alpha", Updated: "2026-12-29 20:01", Turns: 2},
		{ID: "s2", Title: "Beta", Updated: "2026-12-29 19:00", Turns: 1},
	}, nil
}

func (h *searchHost) SearchSessions(_ context.Context, query string, limit int) (remote.SearchResult, error) {
	h.mu.Lock()
	h.query, h.limit = query, limit
	h.mu.Unlock()
	return remote.SearchResult{
		Total: 3,
		Sessions: []remote.SearchSession{{
			ID: "s1", Title: "Alpha",
			Hits: []remote.SearchHit{{
				Turn: 2, Snippet: "find needle here", Spans: []remote.SearchSpan{{Start: 5, End: 11}},
			}},
		}},
	}, nil
}

// TestPhoneContentSearchCallsTool drives the phone against a real remote
// server: once paired and offered yy_search_sessions, scheduleSearch asks
// the desktop after its pause, stores the parsed hits, and resetSearchHits
// drops them.
func TestPhoneContentSearchCallsTool(t *testing.T) {
	mygo.App.SetPath(mygo.PathUserData, t.TempDir())
	host := &searchHost{}
	srv, err := remote.New(remote.Options{
		Listen:          "127.0.0.1:0",
		Workspace:       t.TempDir(),
		DevicesPath:     filepath.Join(t.TempDir(), "devices.json"),
		ApprovalTimeout: 3 * time.Second,
		Host:            host,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := srv.Start(); err != nil {
		t.Fatal(err)
	}
	defer srv.Stop()
	code, _, _ := srv.PairingInfo()

	a := newApp()
	a.fAddr.Set("http://" + srv.Listening())
	a.fCode.Set(code)
	a.fName.Set("test phone")
	a.doPair()
	waitFor(t, "pairing", func() bool { return a.client() != nil && a.screen.Peek() == "sessions" })
	waitFor(t, "capabilities", func() bool { return a.hasTool("yy_search_sessions") })
	a.sessions.Set([]remoteclient.Session{
		{ID: "s1", Title: "Alpha", Updated: "2026-12-29 20:01", Turns: "2 turns"},
		{ID: "s2", Title: "Beta", Updated: "2026-12-29 19:00", Turns: "1 turns"},
	})
	a.query.Set("needle")
	a.scheduleSearch("needle")
	waitFor(t, "search hits", func() bool { return a.searchHits.Peek() != nil })
	res := a.searchHits.Peek()
	if res.Total != 3 || len(res.Sessions) != 1 || len(res.Sessions[0].Hits) != 1 {
		t.Fatalf("search hits = %+v", res)
	}
	host.mu.Lock()
	q, l := host.query, host.limit
	host.mu.Unlock()
	if q != "needle" || l != remote.SearchDefaultLimit {
		t.Fatalf("host got query=%q limit=%d, want needle/%d", q, l, remote.SearchDefaultLimit)
	}
	total, hits := a.contentHits("needle")
	if total != 3 || len(hits) != 1 || hits[0].Session.ID != "s1" || hits[0].Session.Title != "Alpha" {
		t.Fatalf("contentHits = %d %+v", total, hits)
	}
	if got := hits[0].Snippet; got != "find needle here" {
		t.Fatalf("snippet = %q", got)
	}

	// A newer query supersedes the answer in flight and a cleared query
	// hides the group.
	a.query.Set("other")
	a.scheduleSearch("other")
	a.resetSearchHits()
	if a.searchHits.Peek() != nil {
		t.Fatal("resetSearchHits kept the old hits")
	}
	if total, hits := a.contentHits("other"); total != 0 || len(hits) != 0 {
		t.Fatalf("contentHits after reset = %d %+v", total, hits)
	}
}

// TestPhoneContentSearchHiddenWithoutCapability pins the hidden state: a
// desktop that does not offer yy_search_sessions never starts a search and
// never shows the content group.
func TestPhoneContentSearchHiddenWithoutCapability(t *testing.T) {
	a := newApp()
	a.caps.Set([]string{"yy_ask", "yy_list_sessions"})
	a.searchHits.Set(&remoteclient.SearchResult{
		Total: 1,
		Sessions: []remoteclient.SearchSession{{
			ID: "s1", Title: "Alpha",
			Hits: []remoteclient.SearchHit{{Snippet: "needle"}},
		}},
	})
	if total, hits := a.contentHits("needle"); total != 0 || len(hits) != 0 {
		t.Fatalf("contentHits without capability = %d %+v", total, hits)
	}
	a.scheduleSearch("needle")
	if a.searchHits.Peek() != nil {
		t.Fatal("scheduleSearch kept hits without the capability")
	}
}
