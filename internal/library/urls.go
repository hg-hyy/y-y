package library

import (
	"fmt"
	"net"
	"net/url"
	"path"
	"strings"
)

// parseFetchURL accepts http and https only; plain http is refused for
// anything but this computer, like fetch_url, and AllowHost is asked.
func parseFetchURL(raw string, allowHost func(string) error) (*url.URL, error) {
	raw = strings.TrimSpace(raw)
	u, err := url.Parse(raw)
	if err != nil {
		return nil, err
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return nil, fmt.Errorf("%q is not an http or https address", raw)
	}
	if u.Hostname() == "" {
		return nil, fmt.Errorf("%q has no host", raw)
	}
	if u.Scheme == "http" && !isLoopback(u.Hostname()) {
		return nil, fmt.Errorf("plain http is not allowed for %s; use https", u.Hostname())
	}
	if allowHost != nil {
		if err := allowHost(u.Hostname()); err != nil {
			return nil, err
		}
	}
	u.Fragment = ""
	return u, nil
}

func withoutFragment(u *url.URL) string {
	c := *u
	c.Fragment = ""
	return c.String()
}

// isListPath reports whether a URL path looks like a forum or listing page:
// a folder segment named bbs, forum, board, thread, topic or list, or a file
// name starting with bbs_, post_, thread_, topic_ or list_. Such pages keep
// their link-heavy blocks; only their page chrome is removed.
func isListPath(p string) bool {
	p = strings.ToLower(path.Clean("/" + p))
	for _, seg := range strings.Split(strings.Trim(p, "/"), "/") {
		if seg == "" {
			continue
		}
		base := seg
		if i := strings.IndexByte(base, '.'); i >= 0 {
			base = base[:i]
		}
		switch base {
		case "bbs", "forum", "forums", "board", "boards", "thread", "threads", "topic", "topics", "list":
			return true
		}
		for _, pre := range []string{"bbs_", "post_", "thread_", "topic_", "list_"} {
			if strings.HasPrefix(base, pre) {
				return true
			}
		}
	}
	return false
}

// dirPrefix is the folder of u's path, with its trailing slash: "/club/bbs/"
// for both "/club/bbs/" and "/club/bbs/post.html", "/" for "/foo".
func dirPrefix(u *url.URL) string {
	p := u.Path
	if p == "" {
		return "/"
	}
	if strings.HasSuffix(p, "/") {
		return p
	}
	if i := strings.LastIndexByte(p, '/'); i >= 0 {
		return p[:i+1]
	}
	return "/"
}

// normalizeOrigin is the URL an item is deduplicated on: lower-case scheme
// and host, an empty path as "/", no fragment. A non-URL value is returned
// trimmed as it came.
func normalizeOrigin(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return raw
	}
	u.Scheme = strings.ToLower(u.Scheme)
	u.Host = strings.ToLower(u.Host)
	if u.Path == "" {
		u.Path = "/"
	}
	u.Fragment = ""
	return u.String()
}

// resolveLink turns an href into a crawlable URL on the same host, or false
// for assets, other hosts and non-http schemes.
func resolveLink(base *url.URL, href string, startHost string) (*url.URL, bool) {
	href = strings.TrimSpace(href)
	if href == "" || strings.HasPrefix(href, "#") {
		return nil, false
	}
	low := strings.ToLower(href)
	for _, bad := range []string{"mailto:", "tel:", "javascript:", "data:", "blob:"} {
		if strings.HasPrefix(low, bad) {
			return nil, false
		}
	}
	u, err := base.Parse(href)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return nil, false
	}
	if !strings.EqualFold(u.Hostname(), startHost) {
		return nil, false
	}
	if u.Scheme == "http" && !isLoopback(u.Hostname()) {
		return nil, false
	}
	if skipCrawlExt[strings.ToLower(path.Ext(u.Path))] {
		return nil, false
	}
	u.Fragment = ""
	return u, true
}

var skipCrawlExt = map[string]bool{
	".png": true, ".jpg": true, ".jpeg": true, ".gif": true, ".svg": true, ".webp": true, ".ico": true,
	".css": true, ".js": true, ".mjs": true, ".zip": true, ".gz": true, ".tar": true, ".rar": true, ".7z": true,
	".exe": true, ".dmg": true, ".pdf": true, ".mp3": true, ".mp4": true, ".mov": true, ".woff": true,
	".woff2": true, ".ttf": true, ".eot": true, ".xml": true, ".rss": true, ".atom": true,
}

func extFor(u *url.URL, ctype string) string {
	if e := strings.ToLower(path.Ext(u.Path)); e != "" && len(e) <= 9 {
		return e
	}
	switch {
	case strings.Contains(ctype, "html"):
		return ".html"
	case strings.Contains(ctype, "json"):
		return ".json"
	case strings.Contains(ctype, "markdown"):
		return ".md"
	case strings.HasPrefix(ctype, "text/plain"):
		return ".txt"
	}
	return ""
}

func looksLikeHTML(body []byte) bool {
	s := strings.ToLower(strings.TrimSpace(string(body[:min(len(body), 256)])))
	return strings.HasPrefix(s, "<!doctype html") || strings.HasPrefix(s, "<html")
}

func isLoopback(host string) bool {
	h := strings.ToLower(strings.TrimSpace(host))
	if h == "localhost" || strings.HasSuffix(h, ".localhost") {
		return true
	}
	if ip := net.ParseIP(strings.Trim(h, "[]")); ip != nil {
		return ip.IsLoopback()
	}
	return false
}
