package webrobots

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestParseKeepsStarAndYYGroups(t *testing.T) {
	r := Parse("User-agent: other\nDisallow: /\n\nUser-agent: *\nDisallow: /private/\nAllow: /private/ok\n")
	if !r.Disallowed("/private/x") {
		t.Error("Disallow /private/ did not block /private/x")
	}
	if r.Disallowed("/private/ok/page") {
		t.Error("a longer Allow did not win over Disallow /private/")
	}
	if r.Disallowed("/public") {
		t.Error("a path matching no rule was blocked")
	}
	// The yy group is honoured even beside a "*" group that allows everything.
	yy := Parse("User-agent: *\nDisallow:\n\nUser-agent: yy\nDisallow: /secret\n")
	if !yy.Disallowed("/secret/page") {
		t.Error("User-agent: yy Disallow /secret was ignored")
	}
	if yy.Disallowed("/open") {
		t.Error("yy group blocked a path it does not name")
	}
	// A comment after a rule is not part of the prefix.
	c := Parse("User-agent: *\nDisallow: /tmp/ # scratch\n")
	if !c.Disallowed("/tmp/a") || c.Disallowed("/tmp") {
		t.Errorf("comment parsed as rule: /tmp/a=%v /tmp=%v", c.Disallowed("/tmp/a"), c.Disallowed("/tmp"))
	}
}

func TestCacheFetchesRobotsOncePerHost(t *testing.T) {
	var robotsHits, pageHits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/robots.txt" {
			robotsHits.Add(1)
			_, _ = io.WriteString(w, "User-agent: *\nDisallow: /private/\n")
			return
		}
		pageHits.Add(1)
	}))
	defer srv.Close()
	u, _ := url.Parse(srv.URL + "/private/x")
	c := NewCache("yy-test/0.1")
	if !c.Disallowed(context.Background(), srv.Client(), u) {
		t.Fatal("Disallowed(/private/x) = false, want true")
	}
	u2, _ := url.Parse(srv.URL + "/public")
	if c.Disallowed(context.Background(), srv.Client(), u2) {
		t.Fatal("Disallowed(/public) = true, want false")
	}
	if got := robotsHits.Load(); got != 1 {
		t.Errorf("robots.txt fetched %d times, want 1 (cached per host)", got)
	}
	if got := pageHits.Load(); got != 0 {
		t.Errorf("the cache requested the page %d times, want 0", got)
	}
}

func TestCacheAllowsWhenRobotsUnavailable(t *testing.T) {
	for _, tc := range []struct {
		name string
		code int
		body string
	}{
		{"404", http.StatusNotFound, "not found"},
		{"503", http.StatusServiceUnavailable, "busy"},
		{"empty", http.StatusOK, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tc.code)
				_, _ = io.WriteString(w, tc.body)
			}))
			defer srv.Close()
			u, _ := url.Parse(srv.URL + "/page")
			if NewCache("yy-test/0.1").Disallowed(context.Background(), srv.Client(), u) {
				t.Fatalf("robots answering %d blocked /page, want allow", tc.code)
			}
		})
	}
}

func TestCacheHonorsDisallowFromClosedServerOnlyAsAllow(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	u, _ := url.Parse(srv.URL + "/page")
	srv.Close()
	if NewCache("yy-test/0.1").Disallowed(context.Background(), nil, u) {
		t.Fatal("an unreachable robots.txt blocked /page, want allow")
	}
}

func TestLimiterSpacesRequestsToSameHost(t *testing.T) {
	l := NewLimiter(80 * time.Millisecond)
	ctx := context.Background()
	if err := l.Wait(ctx, "a.test"); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	if err := l.Wait(ctx, "a.test"); err != nil {
		t.Fatal(err)
	}
	if elapsed := time.Since(start); elapsed < 60*time.Millisecond {
		t.Errorf("second request to the same host waited %v, want about 80ms", elapsed)
	}
	start = time.Now()
	if err := l.Wait(ctx, "b.test"); err != nil {
		t.Fatal(err)
	}
	if elapsed := time.Since(start); elapsed > 40*time.Millisecond {
		t.Errorf("first request to another host waited %v, want no wait", elapsed)
	}
	if err := NewLimiter(0).Wait(ctx, "a.test"); err != nil {
		t.Errorf("zero-gap limiter waited: %v", err)
	}
}

func TestLimiterStopsWaitingWhenContextCanceled(t *testing.T) {
	l := NewLimiter(time.Second)
	if err := l.Wait(context.Background(), "a.test"); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	start := time.Now()
	err := l.Wait(ctx, "a.test")
	if err == nil || !strings.Contains(err.Error(), "canceled") {
		t.Fatalf("Wait on a canceled context = %v, want context canceled", err)
	}
	if elapsed := time.Since(start); elapsed > 200*time.Millisecond {
		t.Errorf("canceled Wait took %v, want an immediate return", elapsed)
	}
}
