package app

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/microsoft/agent-framework-go/tool"

	"yy/internal/approval"
	"yy/internal/sandbox"
	"yy/internal/tools"
	"yy/internal/toolsurface"
)

// TestLibraryToolsRoundTrip drives library_add, library_search, library_open
// and library_index against a temporary workspace: one local file twice (the
// second add dedupes), a search, a windowed open and an index rebuild.
func TestLibraryToolsRoundTrip(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{})
	ctx := sandbox.WithWorkspace(context.Background(), t.TempDir(), sandbox.WorkspaceWrite)
	dir := a.workspace(ctx).Root
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "notes.md"), []byte("# Notes\n\nScheduler notes here.\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	out, err := a.libraryAdd(ctx, tools.LibraryAddInput{Path: "notes.md", Tags: []string{"go", "go"}, Summary: "scheduler"})
	if err != nil {
		t.Fatal(err)
	}
	id := between(out, "lib:", " ·")
	if id == "" || !strings.Contains(out, "added lib:") || !strings.Contains(out, "Notes") || !strings.Contains(out, "3 lines") {
		t.Fatalf("add = %q", out)
	}
	again, err := a.libraryAdd(ctx, tools.LibraryAddInput{Path: "notes.md"})
	if err != nil || !strings.Contains(again, "already in the library as lib:"+id) {
		t.Fatalf("second add = %q (err %v)", again, err)
	}

	search, err := a.librarySearch(ctx, tools.LibrarySearchInput{Query: "scheduler"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(search, "lib:"+id+" · Notes") || !strings.Contains(strings.ToLower(search), "scheduler") {
		t.Errorf("search = %q", search)
	}
	if empty, _ := a.librarySearch(ctx, tools.LibrarySearchInput{Query: "nothing-matches-this"}); !strings.Contains(empty, "No library item matches") {
		t.Errorf("empty search = %q", empty)
	}

	open, err := a.libraryOpen(ctx, tools.LibraryOpenInput{ID: "lib:" + id, From: 2, Lines: 1})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"lib:" + id + " · Notes · 3 lines", "   2: ", "1 more line(s); call library_open with from=3"} {
		if !strings.Contains(open, want) {
			t.Errorf("open lacks %q:\n%s", want, open)
		}
		if strings.Contains(open, "Scheduler notes here") {
			t.Errorf("window after line 2 showed line 3:\n%s", open)
		}
	}
	if _, err := a.libraryOpen(ctx, tools.LibraryOpenInput{ID: "lib:" + id, From: 9}); err == nil {
		t.Error("from past the end was accepted")
	}

	// A missing index is rebuilt from items/*.md by library_index.
	if err := os.Remove(filepath.Join(dir, ".yy", "library", "index.jsonl")); err != nil {
		t.Fatal(err)
	}
	idx, err := a.libraryIndex(ctx)
	if err != nil || !strings.Contains(idx, "1 item(s)") {
		t.Fatalf("index = %q (err %v)", idx, err)
	}
}

// TestLibraryAddURL checks the URL path through the app: a same-host crawl
// stores both pages, and the sandbox-refused and malformed calls fail before
// any write.
func TestLibraryAddURL(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		if r.URL.Path == "/two" {
			fmt.Fprint(w, `<html><head><title>Two</title></head><body><p>second page</p></body></html>`)
			return
		}
		fmt.Fprint(w, `<html><head><title>One</title></head><body><p>first page</p><a href="/two">two</a></body></html>`)
	}))
	defer srv.Close()
	ctx := sandbox.WithWorkspace(context.Background(), t.TempDir(), sandbox.WorkspaceWrite)
	out, err := a.libraryAdd(ctx, tools.LibraryAddInput{URL: srv.URL + "/", Depth: 1, MaxPages: 3, Tags: []string{"site"}})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"fetched 2 page(s), 2 new item(s)", "One", "Two", "lib:"} {
		if !strings.Contains(out, want) {
			t.Errorf("crawl output lacks %q:\n%s", want, out)
		}
	}

	if _, err := a.libraryAdd(ctx, tools.LibraryAddInput{}); err == nil {
		t.Error("an add with neither url nor path was accepted")
	}
	if _, err := a.libraryAdd(ctx, tools.LibraryAddInput{URL: srv.URL, Path: "notes.md"}); err == nil {
		t.Error("an add with both url and path was accepted")
	}
	if _, err := a.libraryAdd(ctx, tools.LibraryAddInput{Path: "../outside.txt"}); err == nil {
		t.Error("a path outside the workspace was read")
	}
}

// TestLibrarySurface pins the group's place in the surface and the approval
// answers a library call gets in each mode.
func TestLibrarySurface(t *testing.T) {
	off := toolsurface.Enabled(config{}.surfaceOptions(false, false))
	for _, n := range off {
		if strings.HasPrefix(n, "library_") {
			t.Errorf("default surface mounts %s; the library group must be opt-in", n)
		}
	}
	on := config{Tools: toolConfig{Library: boolPtr(true)}}
	var names []string
	for _, tl := range (&app{cfg: on}).tools() {
		names = append(names, tl.Name())
	}
	// The framework-level approval marker follows the same split as the caps:
	// add and index ask, search and open do not.
	needApproval := map[string]bool{"library_add": true, "library_search": false, "library_open": false, "library_index": true}
	for _, tl := range (&app{cfg: on}).tools() {
		n := tl.Name()
		if !strings.HasPrefix(n, "library_") {
			continue
		}
		req, ok := tl.(tool.ApprovalRequiredTool)
		got := ok && req.ApprovalRequired()
		if want, known := needApproval[n]; known && got != want {
			t.Errorf("%s ApprovalRequired = %v, want %v", n, got, want)
		}
	}
	for _, n := range []string{"library_add", "library_search", "library_open", "library_index"} {
		if !strings.Contains(strings.Join(names, ","), n) {
			t.Errorf("library group on does not mount %s: %v", n, names)
		}
	}
	ws := sandbox.WorkspaceInfo{Root: t.TempDir(), Mode: sandbox.WorkspaceWrite}
	cases := []struct {
		mode approval.Mode
		tool string
		args string
		want approval.Verdict
	}{
		{approval.Auto, "library_add", `{"url":"https://example.com/a"}`, approval.Allow},
		{approval.AskAll, "library_add", `{"url":"https://example.com/a"}`, approval.Ask},
		{approval.Auto, "library_add", `{"url":"https://example.com/?token=abc"}`, approval.Ask},
		{approval.AskAll, "library_search", `{"query":"x"}`, approval.Allow},
		{approval.AskAll, "library_open", `{"id":"lib:abcd1234ef56"}`, approval.Allow},
		{approval.AskAll, "library_index", `{}`, approval.Ask},
		{approval.Unsafe, "library_index", `{}`, approval.Allow},
	}
	for _, c := range cases {
		if d := approval.DecideCall(c.mode, c.tool, c.args, ws); d.Verdict != c.want {
			t.Errorf("DecideCall(%v, %s, %s) = %v (%s), want %v", c.mode, c.tool, c.args, d.Verdict, d.Reason, c.want)
		}
	}
}

func between(s, start, end string) string {
	i := strings.Index(s, start)
	if i < 0 {
		return ""
	}
	rest := s[i+len(start):]
	if j := strings.Index(rest, end); j >= 0 {
		rest = rest[:j]
	}
	return strings.TrimSpace(rest)
}
