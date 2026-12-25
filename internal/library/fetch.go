package library

import (
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"path"
	"path/filepath"
	"strings"
	"time"

	"yy/internal/webclient"
	"yy/internal/webrobots"
)

const (
	// MaxDepth is how many link hops a URL add may follow: the page, links
	// on it, and links on those.
	MaxDepth = 2
	// MaxPagesLimit caps one URL add's fetches, whatever max_pages says.
	MaxPagesLimit = 20
	// DefaultMaxPages is the page cap when depth is above zero and
	// max_pages is unset.
	DefaultMaxPages = 5
	// DefaultDelay is the pause between two requests to the same host.
	DefaultDelay = time.Second
	// DefaultTimeout bounds one request, and DefaultMaxBytes one response.
	DefaultTimeout  = 20 * time.Second
	DefaultMaxBytes = 4 << 20
)

// AddOptions controls how a source is fetched and stored.
type AddOptions struct {
	Tags     []string
	Summary  string
	Title    string // optional title for a local file
	Depth    int    // 0 fetches the page only; 1..MaxDepth follows same-host links
	MaxPages int    // default 1 at depth 0, DefaultMaxPages otherwise
	Delay    time.Duration
	MaxBytes int64
	Timeout  time.Duration
	// AllowHost is asked before every request (the start page, links and
	// redirects); a non-nil error refuses the host.
	AllowHost func(host string) error
	// Client, Now and Sleep are for tests; nil takes the defaults.
	Client *http.Client
	Now    func() time.Time
	Sleep  func(ctx context.Context, d time.Duration) error
}

// Added is one source an add stored or found already present.
type Added struct {
	Item Item
	New  bool
}

// AddResult reports what a URL add stored.
type AddResult struct {
	Added   []Added
	Pages   int
	Skipped []string
}

// AddFile stores a local file: HTML is read as a page, text and Markdown are
// kept as they are, and any other bytes are kept raw with a one-line note.
func (s *Store) AddFile(rel string, raw []byte, opts AddOptions) (Item, bool, error) {
	ext := strings.ToLower(filepath.Ext(rel))
	text := ""
	title := opts.Title
	switch {
	case ext == ".html" || ext == ".htm" || ext == ".xhtml":
		src := string(raw)
		text, _ = htmlTextFor(src, isListPath(rel))
		if title == "" {
			title = htmlTitle(src)
		}
	case isTextExt(ext):
		text = string(raw)
		if title == "" {
			title = firstHeading(text)
		}
	default:
		text = fmt.Sprintf("[binary file %s, %d bytes; kept in %s]", filepath.Base(rel), len(raw), "raw/")
	}
	if title == "" {
		title = filepath.Base(rel)
	}
	return s.store(meta{
		title:   title,
		source:  "file",
		origin:  rel,
		tags:    opts.Tags,
		summary: opts.Summary,
		fetched: nowOf(opts),
		rawExt:  ext,
	}, raw, text)
}

// AddURL fetches a URL, follows same-host links up to opts.Depth, honours
// robots.txt while crawling, waits opts.Delay between requests to one host
// and stores every page it gets as an item.
func (s *Store) AddURL(ctx context.Context, rawURL string, opts AddOptions) (*AddResult, error) {
	start, err := parseFetchURL(rawURL, opts.AllowHost)
	if err != nil {
		return nil, err
	}
	if opts.Depth < 0 || opts.Depth > MaxDepth {
		return nil, fmt.Errorf("depth is %d; it must be 0..%d", opts.Depth, MaxDepth)
	}
	if opts.MaxPages == 0 {
		opts.MaxPages = 1
		if opts.Depth > 0 {
			opts.MaxPages = DefaultMaxPages
		}
	}
	if opts.MaxPages < 1 || opts.MaxPages > MaxPagesLimit {
		return nil, fmt.Errorf("max_pages is %d; it must be 1..%d", opts.MaxPages, MaxPagesLimit)
	}
	if opts.Delay == 0 {
		opts.Delay = DefaultDelay
	}
	if opts.Delay < 0 {
		return nil, fmt.Errorf("delay must not be negative")
	}
	if opts.Timeout <= 0 {
		opts.Timeout = DefaultTimeout
	}
	if opts.MaxBytes <= 0 {
		opts.MaxBytes = DefaultMaxBytes
	}
	now := opts.Now
	if now == nil {
		now = time.Now
	}
	f := &fetcher{
		store: s, opts: opts, last: map[string]time.Time{},
		robots: map[string]*webrobots.Rules{},
		now:    now,
		sleep:  opts.Sleep,
	}
	if f.sleep == nil {
		f.sleep = sleepCtx
	}
	redirect := func(req *http.Request, via []*http.Request) error {
		if len(via) >= 5 {
			return errors.New("stopped after 5 redirects")
		}
		_, err := parseFetchURL(req.URL.String(), opts.AllowHost)
		return err
	}
	var client *http.Client
	if opts.Client != nil {
		c := *opts.Client
		client = &c
		client.Timeout = opts.Timeout
		client.CheckRedirect = redirect
	} else {
		client = webclient.New(opts.Timeout, redirect)
	}
	f.client = client

	res := &AddResult{}
	type node struct {
		u     *url.URL
		depth int
	}
	seen := map[string]bool{}
	queue := []node{{start, 0}}
	for len(queue) > 0 && res.Pages < opts.MaxPages {
		n := queue[0]
		queue = queue[1:]
		key := withoutFragment(n.u)
		if seen[key] {
			continue
		}
		seen[key] = true
		if n.depth > 0 && f.disallowed(ctx, n.u) {
			res.Skipped = append(res.Skipped, key+" (robots.txt)")
			continue
		}
		p, err := f.page(ctx, n.u)
		if err != nil {
			if res.Pages == 0 && n.depth == 0 {
				return nil, err
			}
			res.Skipped = append(res.Skipped, fmt.Sprintf("%s (%v)", key, err))
			continue
		}
		res.Pages++
		it, added, err := s.store(meta{
			title:   firstNonEmpty(p.title, n.u.Hostname()+n.u.Path),
			source:  "url",
			origin:  key,
			tags:    opts.Tags,
			summary: opts.Summary,
			fetched: f.now(),
			rawExt:  p.ext,
		}, p.raw, p.text)
		if err != nil {
			return nil, err
		}
		res.Added = append(res.Added, Added{Item: it, New: added})
		if n.depth >= opts.Depth {
			continue
		}
		// A page with no main/article cannot say which links are content, so
		// only links under its own folder are followed (the site root and
		// sibling sections are chrome).
		prefix := ""
		if !p.scoped {
			prefix = dirPrefix(n.u)
			if prefix == "/" {
				prefix = ""
			}
		}
		for _, link := range p.links {
			if u, ok := resolveLink(n.u, link, start.Hostname()); ok {
				if prefix != "" && !strings.HasPrefix(u.Path, prefix) {
					continue
				}
				queue = append(queue, node{u, n.depth + 1})
			}
		}
	}
	return res, nil
}

type page struct {
	url    string
	title  string
	text   string
	raw    []byte
	ext    string
	links  []string
	scoped bool // the page marks its content with main or article
}

type fetcher struct {
	store  *Store
	opts   AddOptions
	client *http.Client
	now    func() time.Time
	sleep  func(context.Context, time.Duration) error
	last   map[string]time.Time
	robots map[string]*webrobots.Rules
}

// page fetches one URL and turns the body into text, a title and links.
func (f *fetcher) page(ctx context.Context, u *url.URL) (*page, error) {
	if err := f.wait(ctx, u.Host); err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "yy-library/0.1 (desktop agent)")
	req.Header.Set("Accept", "text/html,application/xhtml+xml,text/plain;q=0.9,*/*;q=0.5")
	resp, err := f.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return nil, fmt.Errorf("the page answered %s", resp.Status)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, f.opts.MaxBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(body)) > f.opts.MaxBytes {
		return nil, fmt.Errorf("the page is larger than %d KB", f.opts.MaxBytes/1024)
	}
	ctype := strings.ToLower(resp.Header.Get("Content-Type"))
	isHTML := strings.Contains(ctype, "html") || (ctype == "" && looksLikeHTML(body))
	p := &page{url: u.String(), raw: body, ext: extFor(u, ctype), scoped: true}
	switch {
	case isHTML:
		src := decodePage(body, resp.Header.Get("Content-Type"))
		p.text, p.links = htmlTextFor(src, isListPath(u.Path))
		p.title = htmlTitle(src)
		p.scoped = hasContentRegion(src)
	case strings.HasPrefix(ctype, "text/") || strings.Contains(ctype, "json") || ctype == "":
		p.text = decodePage(body, resp.Header.Get("Content-Type"))
	default:
		p.text = fmt.Sprintf("[binary content %s, %d bytes; kept raw]", firstNonEmpty(mime.TypeByExtension(path.Ext(u.Path)), "application/octet-stream"), len(body))
	}
	if strings.TrimSpace(p.text) == "" {
		p.text = "[no readable text: the page may be a JavaScript app or need a login]"
	}
	return p, nil
}

// wait keeps at least opts.Delay between two requests to the same host.
func (f *fetcher) wait(ctx context.Context, host string) error {
	if f.opts.Delay <= 0 {
		return nil
	}
	if prev, ok := f.last[host]; ok {
		if d := f.opts.Delay - f.now().Sub(prev); d > 0 {
			if err := f.sleep(ctx, d); err != nil {
				return err
			}
		}
	}
	f.last[host] = f.now()
	return nil
}

// disallowed asks the host's robots.txt once whether path may be crawled.
func (f *fetcher) disallowed(ctx context.Context, u *url.URL) bool {
	host := u.Host
	rules, ok := f.robots[host]
	if !ok {
		rules = &webrobots.Rules{}
		robotsURL := u.Scheme + "://" + host + "/robots.txt"
		if err := f.wait(ctx, host); err == nil {
			req, err := http.NewRequestWithContext(ctx, http.MethodGet, robotsURL, nil)
			if err == nil {
				req.Header.Set("User-Agent", "yy-library/0.1 (desktop agent)")
				if resp, err := f.client.Do(req); err == nil {
					if resp.StatusCode == http.StatusOK {
						b, _ := io.ReadAll(io.LimitReader(resp.Body, 256<<10))
						rules = webrobots.Parse(string(b))
					}
					resp.Body.Close()
				}
			}
		}
		f.robots[host] = rules
	}
	return rules.Disallowed(u.Path)
}

func isTextExt(ext string) bool {
	switch ext {
	case ".md", ".markdown", ".txt", ".rst", ".json", ".jsonl", ".yaml", ".yml", ".toml",
		".csv", ".tsv", ".log", ".go", ".rs", ".py", ".js", ".ts", ".tsx", ".jsx", ".css",
		".c", ".h", ".cpp", ".hpp", ".java", ".kt", ".rb", ".sql", ".sh", ".ps1":
		return true
	}
	return false
}

// firstHeading reads the first Markdown heading, or "".
func firstHeading(text string) string {
	for _, line := range strings.Split(text, "\n") {
		t := strings.TrimSpace(line)
		if strings.HasPrefix(t, "# ") {
			return strings.TrimSpace(strings.TrimPrefix(t, "# "))
		}
	}
	return ""
}

func nowOf(opts AddOptions) time.Time {
	if opts.Now != nil {
		return opts.Now()
	}
	return time.Now()
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}
