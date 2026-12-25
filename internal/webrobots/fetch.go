package webrobots

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"sync"
	"time"
)

// DefaultDelay is the minimum pause between two page requests to one host.
const DefaultDelay = 1 * time.Second

// maxRobotsBytes bounds the robots.txt body read.
const maxRobotsBytes = 256 << 10

// Cache fetches a host's robots.txt once and keeps its rules for the rest of
// the process.
type Cache struct {
	mu    sync.Mutex
	rules map[string]*Rules
	ua    string
}

// NewCache returns a robots.txt cache whose requests identify as ua.
func NewCache(ua string) *Cache {
	return &Cache{rules: map[string]*Rules{}, ua: ua}
}

// Disallowed reports whether u is disallowed by its host's robots.txt.
// The first call for a host fetches scheme://host/robots.txt with client;
// a robots.txt that is missing, unreadable or answers anything but 200
// allows every path. A nil client uses http.DefaultClient.
func (c *Cache) Disallowed(ctx context.Context, client *http.Client, u *url.URL) bool {
	key := u.Scheme + "://" + u.Host
	c.mu.Lock()
	r, ok := c.rules[key]
	c.mu.Unlock()
	if !ok {
		r = c.fetch(ctx, client, key)
		c.mu.Lock()
		if prev, ok := c.rules[key]; ok {
			r = prev
		} else {
			c.rules[key] = r
		}
		c.mu.Unlock()
	}
	return r.Disallowed(u.Path)
}

// fetch reads one host's robots.txt; any failure yields rules that allow
// every path.
func (c *Cache) fetch(ctx context.Context, client *http.Client, base string) *Rules {
	if client == nil {
		client = http.DefaultClient
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/robots.txt", nil)
	if err != nil {
		return &Rules{}
	}
	req.Header.Set("User-Agent", c.ua)
	resp, err := client.Do(req)
	if err != nil {
		return &Rules{}
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return &Rules{}
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxRobotsBytes))
	if err != nil {
		return &Rules{}
	}
	return Parse(string(body))
}

// Limiter keeps at least gap between two page requests to one host.
type Limiter struct {
	mu   sync.Mutex
	gap  time.Duration
	last map[string]time.Time
}

// NewLimiter returns a limiter with the given minimum gap between two page
// requests to one host; a gap of zero or less allows back-to-back requests.
func NewLimiter(gap time.Duration) *Limiter {
	return &Limiter{gap: gap, last: map[string]time.Time{}}
}

// Wait blocks until the next request to host may be sent, reserving that
// slot for the caller. A canceled context returns its error.
func (l *Limiter) Wait(ctx context.Context, host string) error {
	if l.gap <= 0 {
		return nil
	}
	l.mu.Lock()
	now := time.Now()
	next := now
	if prev, ok := l.last[host]; ok {
		if t := prev.Add(l.gap); t.After(next) {
			next = t
		}
	}
	l.last[host] = next
	l.mu.Unlock()
	d := next.Sub(now)
	if d <= 0 {
		return nil
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}
