package runtime

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"yy/internal/webrobots"
)

// freshFetchPolicy installs a fresh robots.txt cache and a limiter with gap
// for one test, restoring the process-wide ones afterwards.
func freshFetchPolicy(t *testing.T, gap time.Duration) {
	t.Helper()
	oldRobots, oldLimiter := fetchRobots, fetchLimiter
	fetchRobots = webrobots.NewCache(fetchUserAgent)
	fetchLimiter = webrobots.NewLimiter(gap)
	t.Cleanup(func() { fetchRobots, fetchLimiter = oldRobots, oldLimiter })
}

// TestFetchTextHonorsRobotsDisallow checks a path a site's robots.txt
// disallows is refused with the host named and never requested, while an
// allowed path on the same host is still fetched.
func TestFetchTextHonorsRobotsDisallow(t *testing.T) {
	freshFetchPolicy(t, 0)
	var robotsHits, pageHits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/robots.txt" {
			robotsHits.Add(1)
			_, _ = io.WriteString(w, "User-agent: *\nDisallow: /private/\n")
			return
		}
		pageHits.Add(1)
		w.Header().Set("Content-Type", "text/plain")
		_, _ = io.WriteString(w, "PAGE_BODY")
	}))
	defer srv.Close()

	_, err := FetchText(context.Background(), srv.URL+"/private/x")
	if err == nil || !strings.Contains(err.Error(), "robots.txt") || !strings.Contains(err.Error(), "127.0.0.1") {
		t.Fatalf("FetchText on a disallowed path: err = %v, want a robots.txt refusal naming the host", err)
	}
	if got := pageHits.Load(); got != 0 {
		t.Fatalf("the disallowed page was requested %d times, want 0", got)
	}
	out, err := FetchText(context.Background(), srv.URL+"/public")
	if err != nil || !strings.Contains(out, "PAGE_BODY") {
		t.Fatalf("FetchText on an allowed path: out=%q err=%v", out, err)
	}
	if got := robotsHits.Load(); got != 1 {
		t.Errorf("robots.txt fetched %d times, want 1 (cached for the host)", got)
	}
	if got := pageHits.Load(); got != 1 {
		t.Errorf("page requests = %d, want 1", got)
	}
}

// TestFetchTextRobotsAllowRuleWins checks the longest-prefix rule on a real
// fetch: a longer Allow lets the page through even though a shorter
// Disallow covers it.
func TestFetchTextRobotsAllowRuleWins(t *testing.T) {
	freshFetchPolicy(t, 0)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/robots.txt" {
			_, _ = io.WriteString(w, "User-agent: *\nDisallow: /private/\nAllow: /private/public\n")
			return
		}
		w.Header().Set("Content-Type", "text/plain")
		_, _ = io.WriteString(w, "PUBLIC_BODY")
	}))
	defer srv.Close()
	out, err := FetchText(context.Background(), srv.URL+"/private/public/page")
	if err != nil || !strings.Contains(out, "PUBLIC_BODY") {
		t.Fatalf("FetchText on a longer-Allow path: out=%q err=%v", out, err)
	}
}

// TestFetchTextRobotsUnavailableAllows checks a site without a usable
// robots.txt (404 here) is read normally: robots.txt is etiquette, not a
// gate that breaks on a missing file.
func TestFetchTextRobotsUnavailableAllows(t *testing.T) {
	freshFetchPolicy(t, 0)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/robots.txt" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/plain")
		_, _ = io.WriteString(w, "NO_ROBOTS_BODY")
	}))
	defer srv.Close()
	out, err := FetchText(context.Background(), srv.URL+"/page")
	if err != nil || !strings.Contains(out, "NO_ROBOTS_BODY") {
		t.Fatalf("FetchText without a robots.txt: out=%q err=%v", out, err)
	}
}

// TestFetchTextSpacesRequestsToSameHost checks two fetches to one host are
// kept apart by the per-host gap, while the first one is not delayed.
func TestFetchTextSpacesRequestsToSameHost(t *testing.T) {
	const gap = 90 * time.Millisecond
	freshFetchPolicy(t, gap)
	times := make(chan time.Time, 4)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/robots.txt" {
			http.NotFound(w, r)
			return
		}
		times <- time.Now()
		w.Header().Set("Content-Type", "text/plain")
		_, _ = io.WriteString(w, "BODY")
	}))
	defer srv.Close()

	if _, err := FetchText(context.Background(), srv.URL+"/one"); err != nil {
		t.Fatal(err)
	}
	if _, err := FetchText(context.Background(), srv.URL+"/two"); err != nil {
		t.Fatal(err)
	}
	first, second := <-times, <-times
	if wait := second.Sub(first); wait < gap-20*time.Millisecond {
		t.Errorf("two page requests to one host were %v apart, want at least about %v", wait, gap)
	}
}
