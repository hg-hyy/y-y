package library

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/text/encoding/simplifiedchinese"

	"yy/internal/webrobots"
)

func TestAddFileDedupesAndIndexes(t *testing.T) {
	ws := t.TempDir()
	s := Open(ws)
	md := "# Go Notes\n\nThe scheduler runs goroutines.\nSecond line.\n"
	it, added, err := s.AddFile("notes/go.md", []byte(md), AddOptions{Tags: []string{"Go", "go", "runtime"}, Summary: "scheduler"})
	if err != nil {
		t.Fatal(err)
	}
	if !added {
		t.Fatal("first add reported the item as already present")
	}
	if it.Title != "Go Notes" || it.Lines != 4 {
		t.Errorf("item = %+v, want title %q with 4 lines", it, "Go Notes")
	}
	if len(it.Tags) != 2 {
		t.Errorf("tags = %v, want Go and runtime once each", it.Tags)
	}
	for _, rel := range []string{it.Path, it.Raw} {
		if _, err := os.Stat(filepath.Join(s.Root(), filepath.FromSlash(rel))); err != nil {
			t.Errorf("missing %s: %v", rel, err)
		}
	}
	if !strings.HasPrefix(it.ID, "sha256:") || len(it.Short()) != 12 {
		t.Errorf("id = %q, want sha256 plus 12 hex digits", it.ID)
	}

	// The same bytes again change nothing but can add a tag and a summary.
	it2, added, err := s.AddFile("copy/go.md", []byte(md), AddOptions{Tags: []string{"docs"}, Summary: "ignored because one is set"})
	if err != nil || added {
		t.Fatalf("second add added=%v err=%v, want an existing item", added, err)
	}
	if it2.ID != it.ID || len(it2.Tags) != 3 || it2.Summary != "scheduler" {
		t.Errorf("merged item = %+v", it2)
	}
	items, err := s.Load()
	if err != nil || len(items) != 1 {
		t.Fatalf("index has %d items (err %v), want 1", len(items), err)
	}
	idx, _ := os.ReadFile(s.IndexPath())
	if strings.Count(string(idx), "\n") != 1 || !strings.Contains(string(idx), it.Short()) {
		t.Errorf("index.jsonl = %q", idx)
	}
	toc, _ := os.ReadFile(s.IndexMarkdown())
	for _, want := range []string{"lib:" + it.Short(), "items/" + it.Short() + ".md", "Go Notes"} {
		if !strings.Contains(string(toc), want) {
			t.Errorf("INDEX.md lacks %q:\n%s", want, toc)
		}
	}

	item, lines, err := s.ItemText("lib:" + it.Short())
	if err != nil {
		t.Fatal(err)
	}
	if item.Title != "Go Notes" || len(lines) != 4 || lines[3] != "Second line." {
		t.Errorf("ItemText = %q / %q", item.Title, lines)
	}
}

func TestAddFileHTMLAndBinary(t *testing.T) {
	s := Open(t.TempDir())
	html := `<!DOCTYPE html><html><head><title>Doc &amp; Demo</title><script>var x = 1;</script></head><body><h1>Head</h1><p>First paragraph.</p><p>Second with <b>bold</b>.</p></body></html>`
	it, _, err := s.AddFile("page.html", []byte(html), AddOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if it.Title != "Doc & Demo" || it.Lines != 3 {
		t.Errorf("html item = %+v", it)
	}
	_, lines, err := s.ItemText(it.Short())
	if err != nil {
		t.Fatal(err)
	}
	if len(lines) != 3 || lines[0] != "Head" || lines[1] != "First paragraph." || lines[2] != "Second with bold." {
		t.Errorf("html lines = %q", lines)
	}
	if strings.Contains(strings.Join(lines, "\n"), "var x") {
		t.Error("script text leaked into the item")
	}

	bin, _, err := s.AddFile("data.bin", []byte{0, 1, 2, 3}, AddOptions{})
	if err != nil {
		t.Fatal(err)
	}
	_, blines, err := s.ItemText(bin.Short())
	if err != nil || len(blines) != 1 || !strings.Contains(blines[0], "binary file data.bin, 4 bytes") {
		t.Errorf("binary item lines = %q (err %v)", blines, err)
	}
}

func TestRebuildFromItems(t *testing.T) {
	s := Open(t.TempDir())
	it, _, err := s.AddFile("a.md", []byte("# A\nbody"), AddOptions{Tags: []string{"x"}})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(s.IndexPath()); err != nil {
		t.Fatal(err)
	}
	items, err := s.Load()
	if err != nil || len(items) != 1 || items[0].ID != it.ID || items[0].Title != "A" {
		t.Fatalf("Load after deleting the index = %+v (err %v)", items, err)
	}
	if err := os.WriteFile(s.IndexPath(), []byte("{not json}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	items, err = s.Load()
	if err != nil || len(items) != 1 || items[0].ID != it.ID {
		t.Fatalf("Load after corrupting the index = %+v (err %v)", items, err)
	}
}

// newSite serves a small same-host site plus robots.txt and records requests.
func newSite(t *testing.T) (*httptest.Server, *[]string) {
	t.Helper()
	var reqs []string
	mux := http.NewServeMux()
	add := func(p, ctype, body string) {
		mux.HandleFunc(p, func(w http.ResponseWriter, r *http.Request) {
			reqs = append(reqs, r.URL.Path)
			w.Header().Set("Content-Type", ctype)
			fmt.Fprint(w, body)
		})
	}
	add("/", "text/html", `<html><head><title>Home</title></head><body><p>root text</p>
<a href="/a">A</a><a href="/b#frag">B</a><a href="/img.png">img</a><a href="https://other.example/x">ext</a><a href="/private/secret">P</a></body></html>`)
	add("/a", "text/html", `<html><head><title>Page A</title></head><body><p>A text</p><a href="/c">C</a><a href="/">home</a></body></html>`)
	add("/b", "text/plain", "B plain text\nsecond line")
	add("/c", "text/html", `<html><head><title>Page C</title></head><body><p>C text</p></body></html>`)
	add("/private/secret", "text/html", `<html><title>Private</title><body>no</body></html>`)
	add("/robots.txt", "text/plain", "User-agent: *\nDisallow: /private/\n")
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv, &reqs
}

func TestAddURLCrawlsDepthRobotAndDelay(t *testing.T) {
	srv, reqs := newSite(t)
	s := Open(t.TempDir())
	delay := 50 * time.Millisecond
	now := time.Unix(1000, 0)
	var slept []time.Duration
	opts := AddOptions{
		Tags:  []string{"site"},
		Depth: 1, MaxPages: 5, Delay: delay,
		Now: func() time.Time { return now },
		Sleep: func(_ context.Context, d time.Duration) error {
			slept = append(slept, d)
			return nil
		},
	}
	res, err := s.AddURL(context.Background(), srv.URL+"/", opts)
	if err != nil {
		t.Fatal(err)
	}
	if res.Pages != 3 {
		t.Fatalf("pages = %d, want 3 (root, a, b): %+v", res.Pages, res)
	}
	var titles []string
	for _, a := range res.Added {
		titles = append(titles, a.Item.Title)
	}
	if got := strings.Join(titles, "|"); !strings.Contains(got, "Home") || !strings.Contains(got, "Page A") {
		t.Errorf("titles = %q", got)
	}
	for _, r := range *reqs {
		if r == "/c" || r == "/img.png" || r == "/private/secret" {
			t.Errorf("depth 1 fetched %s", r)
		}
	}
	if len(slept) == 0 {
		t.Error("no delay was applied between requests to one host")
	}
	for _, d := range slept {
		if d != delay {
			t.Errorf("slept %s, want %s", d, delay)
		}
	}
	if len(res.Skipped) == 0 {
		t.Error("a link the crawl may not open was not reported in Skipped")
	}

	// Depth 2 reaches /c and honours robots.txt for /private/.
	s2 := Open(t.TempDir())
	res2, err := s2.AddURL(context.Background(), srv.URL+"/", AddOptions{Depth: 2, MaxPages: 10, Delay: 1, Sleep: func(context.Context, time.Duration) error { return nil }})
	if err != nil {
		t.Fatal(err)
	}
	if res2.Pages != 4 {
		t.Errorf("depth 2 pages = %d, want 4", res2.Pages)
	}
	for _, r := range *reqs {
		if r == "/private/secret" {
			t.Error("robots.txt Disallow was ignored")
		}
	}
	joined := ""
	for _, sk := range res2.Skipped {
		joined += sk + "\n"
	}
	if !strings.Contains(joined, "robots.txt") {
		t.Errorf("robots skip not reported: %q", res2.Skipped)
	}

	// Adding the same start page again stores nothing new.
	again, err := s.AddURL(context.Background(), srv.URL+"/", AddOptions{Sleep: func(context.Context, time.Duration) error { return nil }})
	if err != nil {
		t.Fatal(err)
	}
	if len(again.Added) != 1 || again.Added[0].New {
		t.Errorf("repeat add = %+v, want the existing item", again.Added)
	}
}

func TestAddURLRefuses(t *testing.T) {
	if _, err := Open(t.TempDir()).AddURL(context.Background(), "http://example.com/", AddOptions{}); err == nil || !strings.Contains(err.Error(), "plain http") {
		t.Errorf("plain http error = %v", err)
	}
	if _, err := Open(t.TempDir()).AddURL(context.Background(), "ftp://example.com/x", AddOptions{}); err == nil {
		t.Error("ftp URL was accepted")
	}
	if _, err := Open(t.TempDir()).AddURL(context.Background(), "https://example.com/", AddOptions{Depth: MaxDepth + 1}); err == nil {
		t.Error("depth over the limit was accepted")
	}
	if _, err := Open(t.TempDir()).AddURL(context.Background(), "https://example.com/", AddOptions{MaxPages: MaxPagesLimit + 1}); err == nil {
		t.Error("max_pages over the limit was accepted")
	}
	blocked := AddOptions{AllowHost: func(host string) error { return fmt.Errorf("host %s is blocked", host) }}
	if _, err := Open(t.TempDir()).AddURL(context.Background(), "https://example.com/", blocked); err == nil || !strings.Contains(err.Error(), "blocked") {
		t.Errorf("AllowHost error = %v", err)
	}

	big := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, strings.Repeat("x", 200))
	}))
	defer big.Close()
	if _, err := Open(t.TempDir()).AddURL(context.Background(), big.URL, AddOptions{MaxBytes: 50}); err == nil || !strings.Contains(err.Error(), "larger than") {
		t.Errorf("oversize error = %v", err)
	}
	missing := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	}))
	defer missing.Close()
	if _, err := Open(t.TempDir()).AddURL(context.Background(), missing.URL, AddOptions{MaxPages: 1}); err == nil || !strings.Contains(err.Error(), "404") {
		t.Errorf("status error = %v", err)
	}
}

func TestRobotsAndLinkRules(t *testing.T) {
	r := webrobots.Parse("User-agent: other\nDisallow: /\n\nUser-agent: *\nDisallow: /private/\nAllow: /private/ok\n")
	if !r.Disallowed("/private/x") || r.Disallowed("/private/ok/page") || r.Disallowed("/public") {
		t.Errorf("robots: disallowed(/private/x)=%v ok=%v public=%v", r.Disallowed("/private/x"), r.Disallowed("/private/ok/page"), r.Disallowed("/public"))
	}
	base := mustURL(t, "https://site.example/docs/a.html")
	if u, ok := resolveLink(base, "b.html#x", "site.example"); !ok || u.String() != "https://site.example/docs/b.html" {
		t.Errorf("relative link = %v %v", u, ok)
	}
	for _, bad := range []string{"mailto:a@b", "javascript:void(0)", "https://other.example/x", "/x.png", "/feed.xml", "#frag"} {
		if u, ok := resolveLink(base, bad, "site.example"); ok {
			t.Errorf("%q resolved to %v, want skipped", bad, u)
		}
	}
}

func TestSearchAndOpen(t *testing.T) {
	s := Open(t.TempDir())
	docA := "# Scheduler\n\nThe goroutine scheduler runs work. Scheduler picks a goroutine.\n"
	docB := "# HTTP Client\n\nA goroutine scheduler sends requests.\n"
	docC := "# 中文文档\n\n调度器管理 goroutine 的执行。\n"
	for name, body := range map[string]string{"a.md": docA, "b.md": docB, "c.md": docC} {
		tags := []string{"go"}
		if name == "c.md" {
			tags = []string{"go", "zh"}
		}
		if _, _, err := s.AddFile(name, []byte(body), AddOptions{Tags: tags, Summary: strings.Split(body, "\n")[0]}); err != nil {
			t.Fatal(err)
		}
	}
	hits, err := s.Search("scheduler goroutine", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(hits) != 2 || !strings.Contains(hits[0].Item.Title, "Scheduler") || !strings.Contains(hits[0].Snippet, "scheduler") {
		t.Fatalf("hits = %+v", hits)
	}
	if hits[0].Score <= hits[1].Score {
		t.Errorf("title match did not outrank body match: %d vs %d", hits[0].Score, hits[1].Score)
	}
	hits, _ = s.Search("调度器", []string{"zh"}, 0)
	if len(hits) != 1 || hits[0].Item.Title != "中文文档" {
		t.Errorf("chinese/tag search = %+v", hits)
	}
	hits, _ = s.Search("scheduler", []string{"zh"}, 0)
	if len(hits) != 0 {
		t.Errorf("tag filter let through %+v", hits)
	}
	hits, _ = s.Search("", nil, 2)
	if len(hits) != 2 {
		t.Errorf("browse returned %d hits, want 2", len(hits))
	}
	if _, _, err := s.ItemText("nope"); err == nil {
		t.Error("unknown id resolved")
	}
	items, _ := s.Load()
	if _, _, err := s.ItemText(items[0].Short()[:4]); err != nil {
		t.Errorf("unique 4-char prefix did not resolve: %v", err)
	}
}

// TestStripLinkBlocksDropsMenus checks an unscoped page drops a div whose
// text is almost all links (a menu) while keeping the content div, and a page
// that is only links is left alone.
func TestStripLinkBlocksDropsMenus(t *testing.T) {
	menu := `<div class="menu">` + strings.Repeat(`<a href="/m1">menu item</a>`, 12) + `</div>`
	content := `<div class="body"><p>` + strings.Repeat("real article text ", 20) + `</p><a href="/doc">a document link</a></div>`
	page := `<html><body>` + menu + content + `</body></html>`
	text, links := htmlText(page)
	if strings.Contains(text, "menu item") {
		t.Errorf("menu text kept: %q", text)
	}
	if !strings.Contains(text, "real article text") {
		t.Errorf("content text lost: %q", text)
	}
	if strings.Join(links, ",") != "/doc" {
		t.Errorf("links = %v, want only /doc", links)
	}
	onlyLinks := `<html><body><div>` + strings.Repeat(`<a href="/p">a page link</a>`, 20) + `</div></body></html>`
	text, _ = htmlText(onlyLinks)
	if !strings.Contains(text, "a page link") {
		t.Errorf("a page that is only links was wiped: %q", text)
	}
}

// TestIsListPath checks the URL shapes treated as listing pages.
func TestIsListPath(t *testing.T) {
	for _, p := range []string{"/club/bbs/", "/club/bbs/bbs_64.html", "/club/bbs/post_2043972_25_0_0.html", "/forum/", "/thread/12", "/topic/5", "/list/2"} {
		if !isListPath(p) {
			t.Errorf("isListPath(%q) = false, want true", p)
		}
	}
	for _, p := range []string{"/docs/intro", "/resources/articles/x", "/user/profile", "/club/bbs-news", "/"} {
		if isListPath(p) {
			t.Errorf("isListPath(%q) = true, want false", p)
		}
	}
}

// TestListPageRemovesChromeKeepsList checks a listing page drops header,
// breadcrumb and footer blocks by class/id while keeping a link-heavy thread
// list, and that the same page without the listing flag treats the list as a
// menu.
func TestListPageRemovesChromeKeepsList(t *testing.T) {
	menu := `<div id="header"><a href="/home">Home</a><a href="/aixiaoxi/">AI</a></div>`
	crumb := `<div class="Crumbs"><a href="/">Home</a></div>`
	list := `<div class="thread-list">` + strings.Repeat(`<a href="/thread/1">Thread title here</a>`, 10) + `</div>`
	prose := `<div class="post-body"><p>` + strings.Repeat("real article prose ", 20) + `</p></div>`
	footer := `<div class="footer ft-menu-box"><a href="/about">About</a></div>`
	page := `<html><body>` + menu + crumb + list + prose + footer + `</body></html>`

	text, links := htmlTextFor(page, true)
	for _, gone := range []string{"About", "Home", "AI"} {
		if strings.Contains(text, gone) {
			t.Errorf("list page kept chrome %q: %q", gone, text)
		}
	}
	if !strings.Contains(text, "Thread title here") || !strings.Contains(text, "real article prose") {
		t.Errorf("list page dropped content: %q", text)
	}
	if len(links) != 10 {
		t.Errorf("list page links = %d, want the 10 thread links", len(links))
	}

	text, _ = htmlTextFor(page, false)
	if strings.Contains(text, "Thread title here") {
		t.Errorf("non-list page kept the link-heavy block: %q", text)
	}
	if !strings.Contains(text, "real article prose") {
		t.Errorf("non-list page lost the prose: %q", text)
	}
}

func mustURL(t *testing.T, raw string) *url.URL {
	t.Helper()
	u, err := parseFetchURL(raw, nil)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

// TestAddURLDedupesSameOrigin checks a page whose bytes change between two
// fetches (a nonce, a rotating banner): the second add merges the tags and
// keeps the first body instead of storing a second item for the same URL.
func TestAddURLDedupesSameOrigin(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := hits.Add(1)
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprintf(w, `<html><head><title>Dynamic</title></head><body><main><p>body %d</p></main></body></html>`, n)
	}))
	defer srv.Close()
	s := Open(t.TempDir())
	fast := AddOptions{Delay: time.Nanosecond, Sleep: func(context.Context, time.Duration) error { return nil }}
	res1, err := s.AddURL(context.Background(), srv.URL, fast)
	if err != nil || len(res1.Added) != 1 || !res1.Added[0].New {
		t.Fatalf("first add = %+v (err %v)", res1, err)
	}
	opts := fast
	opts.Tags = []string{"second"}
	res2, err := s.AddURL(context.Background(), srv.URL, opts)
	if err != nil || len(res2.Added) != 1 {
		t.Fatalf("second add = %+v (err %v)", res2, err)
	}
	if res2.Added[0].New {
		t.Errorf("second add created a new item: %+v", res2.Added[0])
	}
	if res2.Added[0].Item.Short() != res1.Added[0].Item.Short() {
		t.Errorf("ids differ: %s vs %s", res1.Added[0].Item.ID, res2.Added[0].Item.ID)
	}
	items, _ := s.Load()
	if len(items) != 1 {
		t.Errorf("library has %d items, want 1", len(items))
	}
	it, lines, err := s.ItemText(items[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(lines, "\n"); !strings.Contains(got, "body 1") || strings.Contains(got, "body 2") {
		t.Errorf("stored body = %q, want the first version", got)
	}
	if len(it.Tags) != 1 || it.Tags[0] != "second" {
		t.Errorf("tags = %v, want the merged tag", it.Tags)
	}
}

// TestAddURLNotesAnEmptyPage checks a script-only shell is stored with an
// explicit note rather than zero lines.
func TestAddURLNotesAnEmptyPage(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprint(w, `<html><head><title>App</title></head><body><div id="root"></div><script>boot()</script></body></html>`)
	}))
	defer srv.Close()
	s := Open(t.TempDir())
	res, err := s.AddURL(context.Background(), srv.URL, AddOptions{Delay: time.Nanosecond})
	if err != nil {
		t.Fatal(err)
	}
	_, lines, err := s.ItemText(res.Added[0].Item.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(lines) != 1 || !strings.Contains(lines[0], "no readable text") {
		t.Errorf("empty page lines = %q, want a one-line note", lines)
	}
}

// TestHTMLLinksStayInContent pins the crawl scope: with a <main> (or only an
// <article>) links outside it are dropped, except rel="next"; without either
// region every anchor stays.
func TestHTMLLinksStayInContent(t *testing.T) {
	page := `<html><body>
<nav><a href="/nav">nav</a><a rel="next" href="/page2">next</a></nav>
<main><p>text</p><a href="/inside">in</a><a href="/inside2">in2</a></main>
<footer><a href="/foot">foot</a></footer></body></html>`
	_, links := htmlText(page)
	if got := strings.Join(links, ","); got != "/page2,/inside,/inside2" {
		t.Errorf("main links = %q, want /page2,/inside,/inside2 (document order)", got)
	}
	art := `<html><body><div><a href="/nav">nav</a></div><article><a href="/art">a</a></article></body></html>`
	if _, links := htmlText(art); strings.Join(links, ",") != "/art" {
		t.Errorf("article links = %q, want /art", links)
	}
	plain := `<html><body><nav><a href="/one">1</a></nav><p><a href="/two">2</a></p></body></html>`
	if _, links := htmlText(plain); strings.Join(links, ",") != "/one,/two" {
		t.Errorf("plain links = %q, want /one,/two", links)
	}
}

func TestNormalizeOrigin(t *testing.T) {
	cases := map[string]string{
		"HTTPS://Example.COM":          "https://example.com/",
		" https://example.com/path#x ": "https://example.com/path",
		"not a url":                    "not a url",
	}
	for in, want := range cases {
		if got := normalizeOrigin(in); got != want {
			t.Errorf("normalizeOrigin(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestHTMLTextDropsChromeAndHidden checks nav/header/footer/aside and hidden
// elements (hidden attribute, aria-hidden, inline display:none) stay out of
// the text, and a page with <main> is read from its main only.
func TestHTMLTextDropsChromeAndHidden(t *testing.T) {
	page := `<html><body><header>HEADER</header><nav>NAV</nav>
<main><p>KEEP one</p><div hidden>SECRET</div><div style="display: none">HIDE2</div>
<span aria-hidden="true">ARIA</span><section><p>KEEP two</p></section></main>
<footer>FOOT</footer></body></html>`
	text, _ := htmlText(page)
	if got := strings.Join(strings.Fields(text), " "); got != "KEEP one KEEP two" {
		t.Errorf("main page text = %q, want the main paragraphs only", got)
	}
	plain := `<html><body><header>H</header><nav>N</nav><div><p>BODY</p><div hidden>X</div></div><footer>F</footer></body></html>`
	text, _ = htmlText(plain)
	if got := strings.Join(strings.Fields(text), " "); got != "BODY" {
		t.Errorf("plain page text = %q, want BODY", got)
	}
}

// TestMainLinksSkipRootAndHome checks links to "/" and rel="home" are not
// offered, even inside main.
func TestMainLinksSkipRootAndHome(t *testing.T) {
	page := `<html><body><main><a href="/">home</a><a rel="home" href="/landing">land</a><a href="/keep">keep</a></main></body></html>`
	if _, links := htmlText(page); strings.Join(links, ",") != "/keep" {
		t.Errorf("links = %q, want only /keep", links)
	}
}

// TestGBKPagesDecode checks GBK bytes become readable UTF-8 both when the
// charset is only in the Content-Type header and when it is only a meta tag.
func TestGBKPagesDecode(t *testing.T) {
	for _, headerOnly := range []bool{true, false} {
		headerOnly := headerOnly
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			meta := `<meta charset="gbk">`
			if headerOnly {
				meta = ""
				w.Header().Set("Content-Type", "text/html; charset=gbk")
			} else {
				w.Header().Set("Content-Type", "text/html")
			}
			page := `<html><head>` + meta + `<title>中文标题</title></head><body><main><p>调度器与资料库</p></main></body></html>`
			gbk, err := simplifiedchinese.GBK.NewEncoder().Bytes([]byte(page))
			if err != nil {
				t.Errorf("encode GBK: %v", err)
				return
			}
			w.Write(gbk)
		}))
		s := Open(t.TempDir())
		res, err := s.AddURL(context.Background(), srv.URL, AddOptions{Delay: time.Nanosecond})
		srv.Close()
		if err != nil {
			t.Fatalf("headerOnly=%v: %v", headerOnly, err)
		}
		it, lines, err := s.ItemText(res.Added[0].Item.ID)
		if err != nil {
			t.Fatal(err)
		}
		if it.Title != "中文标题" || strings.Join(lines, "\n") != "调度器与资料库" {
			t.Errorf("headerOnly=%v: title=%q lines=%q, want 中文标题 / 调度器与资料库", headerOnly, it.Title, lines)
		}
	}
}

// TestUnscopedCrawlStaysInFolder checks a page with no main/article only
// follows links under its own folder, so sibling sections are not crawled.
func TestUnscopedCrawlStaysInFolder(t *testing.T) {
	var reqs []string
	page := func(path, body string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			reqs = append(reqs, path)
			w.Header().Set("Content-Type", "text/html")
			fmt.Fprint(w, body)
		}
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/sub/", page("/sub/", `<html><body><p>sub home</p><a href="/sub/a">a</a><a href="/other/b">b</a><a href="/">root</a></body></html>`))
	mux.HandleFunc("/sub/a", page("/sub/a", `<html><body><p>a page</p></body></html>`))
	mux.HandleFunc("/other/b", page("/other/b", `<html><body><p>b page</p></body></html>`))
	srv := httptest.NewServer(mux)
	defer srv.Close()
	s := Open(t.TempDir())
	res, err := s.AddURL(context.Background(), srv.URL+"/sub/", AddOptions{
		Depth: 1, MaxPages: 5, Delay: time.Nanosecond,
		Sleep: func(context.Context, time.Duration) error { return nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Pages != 2 {
		t.Errorf("pages = %d, want 2 (root and /sub/a)", res.Pages)
	}
	for _, r := range reqs {
		if r == "/other/b" {
			t.Error("crawl followed a link outside the start page's folder")
		}
	}
}
