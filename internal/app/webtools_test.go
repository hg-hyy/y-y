package app

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// duckPage is a small DuckDuckGo HTML results page: an ad, two organic
// results (one wrapped in the /l/?uddg= redirect, one with a div snippet),
// and a third result that max_results should cut off.
const duckPage = `<html><body>
<div class="result results_links result--ad">
  <h2 class="result__title"><a class="result__a" href="https://duckduckgo.com/y.js?ad_domain=ad.example">Buy ads</a></h2>
  <a class="result__snippet" href="https://duckduckgo.com/y.js?ad_domain=ad.example">An ad.</a>
</div>
<div class="result results_links">
  <h2 class="result__title"><a rel="nofollow" class="result__a" href="//duckduckgo.com/l/?uddg=https%3A%2F%2Fexample.com%2Fa%3Fx%3D1%26y%3D2&amp;rut=abc">Example <b>Title</b></a></h2>
  <a class="result__snippet" href="//duckduckgo.com/l/?uddg=https%3A%2F%2Fexample.com%2Fa">First <b>snippet</b> text &amp; more</a>
</div>
<div class="result results_links">
  <h2 class="result__title"><a rel="nofollow" class="result__a" href="https://go.dev/doc">Go docs</a></h2>
  <div class="result__snippet">Second snippet</div>
</div>
<div class="result results_links">
  <h2 class="result__title"><a class="result__a" href="https://third.example/">Third</a></h2>
</div>
</body></html>`

func TestWebSearchParsesDuckDuckGoHTML(t *testing.T) {
	var gotQuery, gotMethod string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		_ = r.ParseForm()
		gotQuery = r.FormValue("q")
		if gotQuery == "" {
			t.Error("the search sent no q field")
		}
		w.Header().Set("Content-Type", "text/html")
		_, _ = io.WriteString(w, duckPage)
	}))
	defer srv.Close()
	t.Setenv("YY_SEARCH_ENDPOINT", srv.URL)

	out, err := webSearch(context.Background(), "yy agent", 2)
	if err != nil {
		t.Fatalf("webSearch: %v", err)
	}
	if gotMethod != http.MethodPost || gotQuery != "yy agent" {
		t.Fatalf("request = %s q=%q, want POST q=%q", gotMethod, gotQuery, "yy agent")
	}
	want := "1. Example Title\nhttps://example.com/a?x=1&y=2\n   First snippet text & more\n" +
		"2. Go docs\nhttps://go.dev/doc\n   Second snippet"
	if out != want {
		t.Fatalf("output:\n%s\nwant:\n%s", out, want)
	}
}

func TestWebSearchHandlesNoResultsAndErrors(t *testing.T) {
	t.Run("no results", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = io.WriteString(w, "<html><body>nothing here</body></html>")
		}))
		defer srv.Close()
		t.Setenv("YY_SEARCH_ENDPOINT", srv.URL)
		out, err := webSearch(context.Background(), "zzzz", 0)
		if err != nil {
			t.Fatalf("webSearch: %v", err)
		}
		if !strings.Contains(out, "No results") || !strings.Contains(out, `"zzzz"`) {
			t.Fatalf("output = %q, want a no-results notice", out)
		}
	})
	t.Run("http error", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Error(w, "busy", http.StatusServiceUnavailable)
		}))
		defer srv.Close()
		t.Setenv("YY_SEARCH_ENDPOINT", srv.URL)
		if _, err := webSearch(context.Background(), "yy", 5); err == nil || !strings.Contains(err.Error(), "503") {
			t.Fatalf("err = %v, want the 503 status", err)
		}
	})
	t.Run("empty query", func(t *testing.T) {
		if _, err := webSearch(context.Background(), "  ", 5); err == nil {
			t.Fatal("an empty query should be rejected")
		}
	})
}

func TestCleanSearchURL(t *testing.T) {
	cases := map[string]string{
		"https://duckduckgo.com/l/?uddg=https%3A%2F%2Fexample.com%2Fp%3Fq%3D1&rut=x": "https://example.com/p?q=1",
		"//duckduckgo.com/l/?uddg=https%3A%2F%2Fexample.org%2F":                      "https://example.org/",
		"https://duckduckgo.com/y.js?ad_domain=ad.example":                           "",
		"https://go.dev/doc": "https://go.dev/doc",
		"javascript:void(0)": "",
	}
	for in, want := range cases {
		if got := cleanSearchURL(in); got != want {
			t.Errorf("cleanSearchURL(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestNowText(t *testing.T) {
	plus8 := time.FixedZone("CST", 8*3600)
	got := nowText(time.Date(2026, 12, 16, 14, 47, 55, 0, plus8))
	if want := "2026-12-16 14:47:55 Wednesday (UTC+08:00)"; got != want {
		t.Fatalf("nowText = %q, want %q", got, want)
	}
	minus5 := time.FixedZone("EST", -5*3600)
	got = nowText(time.Date(2026, 12, 16, 1, 2, 3, 0, minus5))
	if want := "2026-12-16 01:02:03 Wednesday (UTC-05:00)"; got != want {
		t.Fatalf("nowText = %q, want %q", got, want)
	}
	half := time.FixedZone("IST", 5*3600+30*60)
	got = nowText(time.Date(2026, 12, 16, 1, 2, 3, 0, half))
	if want := "2026-12-16 01:02:03 Wednesday (UTC+05:30)"; got != want {
		t.Fatalf("nowText = %q, want %q", got, want)
	}
}

// TestNewToolsRegistered checks now, ssh and web_search are mounted in the
// full tool set, listed in the instructions in the same order, and that
// tools.web=false drops both web tools.
func TestNewToolsRegistered(t *testing.T) {
	a := &app{cfg: fullToolConfig()}
	list := a.tools()
	var names []string
	for _, tl := range list {
		names = append(names, tl.Name())
	}
	if got, want := strings.Join(names, ","), strings.Join(a.toolNames(), ","); got != want {
		t.Fatalf("mounted tools = %s, toolNames = %s", got, want)
	}
	for _, want := range []string{"web_search", "now", "ssh", "ssh_file"} {
		if !strings.Contains(strings.Join(names, ","), want) {
			t.Errorf("tool %q is not mounted with every group on: %v", want, names)
		}
	}
	sys := a.instructions(`C:\tmp\transcript.json`)
	if line := "Tools: " + strings.Join(a.toolNames(), ", ") + "."; !strings.Contains(sys, line) {
		t.Errorf("instructions do not list the mounted tools as %q", line)
	}

	off := false
	noWeb := &app{cfg: config{Tools: toolConfig{Web: &off}}}
	for _, tl := range noWeb.tools() {
		if name := tl.Name(); name == "fetch_url" || name == "web_search" {
			t.Errorf("%s is mounted with tools.web=false", name)
		}
	}
	sys = noWeb.instructions(`C:\tmp\transcript.json`)
	if strings.Contains(sys, "fetch_url") || strings.Contains(sys, "web_search") {
		t.Errorf("instructions mention a web tool with tools.web=false:\n%s", sys)
	}
	if line := "Tools: " + strings.Join(noWeb.toolNames(), ", ") + "."; !strings.Contains(sys, line) {
		t.Errorf("instructions do not list the web-less tools as %q", line)
	}
}

// TestNewToolsCallable calls the now tool through its schema, so an empty
// argument object is accepted.
func TestNowToolCallable(t *testing.T) {
	a := &app{cfg: config{}}
	for _, tl := range a.tools() {
		if tl.Name() != "now" {
			continue
		}
		caller, ok := tl.(interface {
			Call(ctx context.Context, args string) (any, error)
		})
		if !ok {
			t.Fatal("the now tool cannot be called")
		}
		out, err := caller.Call(context.Background(), "{}")
		if err != nil {
			t.Fatalf("now: %v", err)
		}
		if s, _ := out.(string); !strings.Contains(s, "UTC") {
			t.Fatalf("now returned %v, want a date with a UTC offset", out)
		}
		return
	}
	t.Fatal("the now tool is not mounted")
}
