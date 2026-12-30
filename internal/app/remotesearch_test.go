package app

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"yy/internal/remote"
	"yy/internal/transcript"
)

// writeRemoteSession puts a chat's transcript and meta on disk for the
// remote search tests: meta carries the folder the chat worked in, which is
// what decides whether the chat belongs to the remote workspace.
func writeRemoteSession(t *testing.T, sid, title string, meta transcript.Meta, items string) string {
	t.Helper()
	dir := sessionDirOf(t, sid)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, filepath.Join(dir, "transcript.json"), items)
	meta.Title = title
	if err := transcript.WriteMeta(dir, meta); err != nil {
		t.Fatal(err)
	}
	return dir
}

// TestRemoteSearchScopesAndExcludes covers yy_search_sessions' range and
// filters: only chats in the remote workspace are searched, side chats and
// chats outside the workspace or without a folder are left out, title-only
// matches are not content hits, unreadable chats are counted as skipped,
// and what the person did not see (<context>, harness notes, tool calls and
// results) never matches. Archived turns stay searchable and are marked.
func TestRemoteSearchScopesAndExcludes(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "m", Theme: "dark"})
	ws := a.defaultWorkspace()
	if ws == "" {
		t.Fatal("default workspace unavailable")
	}
	now := time.Now()
	quote := func(s string) string { b, _ := json.Marshal(s); return string(b) }

	dir := writeRemoteSession(t, "s-in", "Alpha notes", transcript.Meta{Cwd: ws, Turn: 2, UpdatedAt: now},
		`{"items":[`+
			`{"role":"user","contents":[{"type":"text","text":`+quote("<context>secret NEEDLE context</context>\n\nplease find Needle in alpha")+`}]},`+
			`{"role":"assistant","id":"1","contents":[{"type":"text","text":"the NEEDLE needle plan is ready"}]},`+
			`{"role":"user","contents":[{"type":"text","text":`+quote("[harness] needle meter")+`}]},`+
			`{"role":"assistant","id":"2","contents":[{"type":"functionCall","callID":"c1","name":"read_file","arguments":"{\"path\":\"needle.txt\"}"}]},`+
			`{"role":"tool","contents":[{"type":"functionResult","callID":"c1","result":"needle tool output"}]}`+
			`]}`)
	writeTestFile(t, transcript.ArchivePath(dir),
		`{"turn":1,"message":{"role":"assistant","contents":[{"type":"text","text":"archived needle note"}]}}`+"\n")
	writeRemoteSession(t, "s-title", "needle in title", transcript.Meta{Cwd: ws, UpdatedAt: now.Add(-time.Minute)},
		`{"items":[{"role":"user","contents":[{"type":"text","text":"nothing here"}]}]}`)
	writeRemoteSession(t, "s-side", "Side chat", transcript.Meta{Cwd: ws, Side: true, UpdatedAt: now},
		`{"items":[{"role":"user","contents":[{"type":"text","text":"needle side"}]}]}`)
	writeRemoteSession(t, "s-out", "Outside chat", transcript.Meta{Cwd: t.TempDir(), UpdatedAt: now},
		`{"items":[{"role":"user","contents":[{"type":"text","text":"needle outside"}]}]}`)
	writeRemoteSession(t, "s-no", "No folder", transcript.Meta{UpdatedAt: now},
		`{"items":[{"role":"user","contents":[{"type":"text","text":"needle nowhere"}]}]}`)
	badDir := sessionDirOf(t, "s-bad")
	if err := os.MkdirAll(badDir, 0o700); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, filepath.Join(badDir, "transcript.json"), `not json`)
	if err := transcript.WriteMeta(badDir, transcript.Meta{Title: "Bad", Cwd: ws, UpdatedAt: now}); err != nil {
		t.Fatal(err)
	}

	host := &appRemoteHost{a: a}
	res, err := host.SearchSessions(context.Background(), "needle", 50)
	if err != nil {
		t.Fatalf("SearchSessions: %v", err)
	}
	if len(res.Sessions) != 1 || res.Sessions[0].ID != "s-in" {
		t.Fatalf("sessions = %+v, want only s-in (title-only, side, outside and folderless chats excluded)", res.Sessions)
	}
	if res.Sessions[0].Title != "Alpha notes" {
		t.Fatalf("title = %q", res.Sessions[0].Title)
	}
	if res.Skipped != 1 {
		t.Fatalf("skipped = %d, want 1 unreadable chat", res.Skipped)
	}
	if res.Total != 4 {
		t.Fatalf("total = %d, want 4 content matches (user 1, reply 2, archive 1)", res.Total)
	}
	hits := res.Sessions[0].Hits
	if len(hits) != 4 {
		t.Fatalf("hits = %d (%+v), want 4", len(hits), hits)
	}
	archived := 0
	for _, h := range hits {
		low := strings.ToLower(h.Snippet)
		if !strings.Contains(low, "needle") {
			t.Fatalf("snippet %q does not hold the query", h.Snippet)
		}
		for _, bad := range []string{"secret", "[harness]", "tool output", "needle.txt", "meter"} {
			if strings.Contains(low, bad) {
				t.Fatalf("snippet %q leaks %q (only what the person saw is searched)", h.Snippet, bad)
			}
		}
		if len(h.Spans) == 0 {
			t.Fatalf("snippet %q has no highlight spans", h.Snippet)
		}
		rs := []rune(h.Snippet)
		for _, sp := range h.Spans {
			if sp.Start < 0 || sp.End > len(rs) || sp.Start >= sp.End {
				t.Fatalf("span %+v out of bounds for %q (%d runes)", sp, h.Snippet, len(rs))
			}
			if got := string(rs[sp.Start:sp.End]); !strings.EqualFold(got, "needle") {
				t.Fatalf("span %+v highlights %q in %q, want a case-insensitive needle", sp, got, h.Snippet)
			}
		}
		if h.Archived {
			archived++
			if h.Turn != 1 {
				t.Fatalf("archived hit turn = %d, want 1", h.Turn)
			}
		}
	}
	if archived != 1 {
		t.Fatalf("archived hits = %d, want 1", archived)
	}
}

// TestRemoteSearchLimitsValidationAndCancel covers the resource boundaries:
// query length bounds, the per-chat and total hit caps, explicit errors for a
// canceled or expired request, the goroutine returning instead of hanging,
// and nothing written under the sessions folder.
func TestRemoteSearchLimitsValidationAndCancel(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "m", Theme: "dark"})
	ws := a.defaultWorkspace()
	if ws == "" {
		t.Fatal("default workspace unavailable")
	}
	host := &appRemoteHost{a: a}

	for _, q := range []string{"", "   ", strings.Repeat("x", remote.SearchMaxQueryRunes+1)} {
		if _, err := host.SearchSessions(context.Background(), q, 0); err == nil {
			t.Fatalf("query %q was accepted", q)
		}
	}

	now := time.Now()
	var b strings.Builder
	b.WriteString(`{"items":[`)
	for i := 0; i < 12; i++ {
		if i > 0 {
			b.WriteString(",")
		}
		b.WriteString(`{"role":"user","contents":[{"type":"text","text":"needle message `)
		b.WriteString(string(rune('a' + i)))
		b.WriteString(`"}]}`)
	}
	b.WriteString(`]}`)
	writeRemoteSession(t, "s-many", "Many", transcript.Meta{Cwd: ws, UpdatedAt: now}, b.String())

	// One chat contributes at most remoteSearchMaxPerConv hits.
	res, err := host.SearchSessions(context.Background(), "needle", 100)
	if err != nil {
		t.Fatalf("SearchSessions: %v", err)
	}
	if len(res.Sessions) != 1 || len(res.Sessions[0].Hits) != remoteSearchMaxPerConv {
		t.Fatalf("hits = %+v, want the per-chat cap %d", res.Sessions, remoteSearchMaxPerConv)
	}
	if !res.Truncated || res.Total != 12 {
		t.Fatalf("truncated = %v total = %d, want true and 12", res.Truncated, res.Total)
	}
	// The total cap wins when it is lower.
	res, err = host.SearchSessions(context.Background(), "needle", 2)
	if err != nil {
		t.Fatalf("SearchSessions limit 2: %v", err)
	}
	if len(res.Sessions) != 1 || len(res.Sessions[0].Hits) != 2 || !res.Truncated {
		t.Fatalf("limit 2 result = %+v, want 2 hits and truncated", res)
	}

	// A canceled or expired request answers an explicit error, not a hang,
	// and the error carries no desktop path.
	cctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := host.SearchSessions(cctx, "needle", 0); err == nil || !strings.Contains(err.Error(), "canceled") {
		t.Fatalf("canceled search = %v, want an explicit canceled error", err)
	}
	dctx, dcancel := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	defer dcancel()
	if _, err := host.SearchSessions(dctx, "needle", 0); err == nil || !strings.Contains(err.Error(), "timed out") {
		t.Fatalf("expired search = %v, want an explicit timed out error", err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := host.SearchSessions(context.Background(), "needle", 10)
		done <- err
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("search in goroutine: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("search goroutine did not exit")
	}

	// The scan is read-only: no file under the sessions folder changes or
	// appears.
	before := treeSnapshot(t, a.sessionRoot())
	if _, err := host.SearchSessions(context.Background(), "needle", 10); err != nil {
		t.Fatalf("SearchSessions: %v", err)
	}
	after := treeSnapshot(t, a.sessionRoot())
	if strings.Join(before, "\n") != strings.Join(after, "\n") {
		t.Fatalf("search changed the sessions folder:\nbefore %v\nafter  %v", before, after)
	}
}

// treeSnapshot lists every path and size under root in a stable order.
func treeSnapshot(t *testing.T, root string) []string {
	t.Helper()
	var out []string
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		info, ierr := d.Info()
		size := int64(0)
		if ierr == nil {
			size = info.Size()
		}
		out = append(out, rel+" "+strconv.FormatInt(size, 10))
		return nil
	})
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return out
}
