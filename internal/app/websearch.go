// web_search: searches the web through DuckDuckGo's HTML endpoint and returns
// a numbered list of title, URL and snippet. No API key is needed; the
// endpoint can be pointed at a mirror or proxy with YY_SEARCH_ENDPOINT.

package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"golang.org/x/net/html"
)

const (
	// defaultSearchEndpoint is DuckDuckGo's HTML results page, the one that
	// works without JavaScript or an API key.
	defaultSearchEndpoint = "https://html.duckduckgo.com/html/"
	// searchMaxResults caps how many results one search returns.
	searchMaxResults = 10
)

// searchEndpoint is where web_search sends its query: YY_SEARCH_ENDPOINT when
// set, otherwise DuckDuckGo's HTML page.
func searchEndpoint() string {
	if ep := strings.TrimSpace(os.Getenv("YY_SEARCH_ENDPOINT")); ep != "" {
		return ep
	}
	return defaultSearchEndpoint
}

// searchResult is one hit: what web_search prints.
type searchResult struct {
	Title   string
	URL     string
	Snippet string
}

// webSearch runs one search and formats the results for the model.
func webSearch(ctx context.Context, query string, max int) (string, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return "", errors.New("the query is empty")
	}
	if max <= 0 {
		max = 5
	}
	if max > searchMaxResults {
		max = searchMaxResults
	}
	form := url.Values{"q": {query}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, searchEndpoint(), strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; yy/0.1; desktop agent)")
	req.Header.Set("Accept", "text/html")
	client := &http.Client{Timeout: 20 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return "", fmt.Errorf("the search answered %s", resp.Status)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return "", err
	}
	results := parseSearchResults(string(body), max)
	if len(results) == 0 {
		return "No results for " + strconv.Quote(query) + ".", nil
	}
	var b strings.Builder
	for i, r := range results {
		fmt.Fprintf(&b, "%d. %s\n%s\n", i+1, r.Title, r.URL)
		if r.Snippet != "" {
			fmt.Fprintf(&b, "   %s\n", r.Snippet)
		}
	}
	return strings.TrimRight(b.String(), "\n"), nil
}

// parseSearchResults pulls the organic results out of a DuckDuckGo HTML
// results page: each title link has class result__a, and the snippet after
// it has class result__snippet.
func parseSearchResults(page string, max int) []searchResult {
	if max <= 0 {
		max = 5
	}
	z := html.NewTokenizer(strings.NewReader(page))
	var out []searchResult
	for {
		tt := z.Next()
		if tt == html.ErrorToken {
			return out
		}
		if tt != html.StartTagToken && tt != html.SelfClosingTagToken {
			continue
		}
		name, hasAttr := z.TagName()
		tag := string(name)
		if tag != "a" && tag != "div" {
			continue
		}
		var class, href string
		for hasAttr {
			k, v, more := z.TagAttr()
			switch string(k) {
			case "class":
				class = string(v)
			case "href":
				href = string(v)
			}
			hasAttr = more
		}
		if tag == "a" && hasClass(class, "result__a") && href != "" {
			if len(out) >= max {
				return out
			}
			link := cleanSearchURL(href)
			if link == "" {
				continue
			}
			title := collapseSpace(collectElementText(z, tag))
			if title == "" {
				continue
			}
			out = append(out, searchResult{Title: title, URL: link})
			continue
		}
		if hasClass(class, "result__snippet") && len(out) > 0 && out[len(out)-1].Snippet == "" {
			out[len(out)-1].Snippet = collapseSpace(collectElementText(z, tag))
		}
	}
}

// collectElementText reads the text inside the element whose opening tag was
// just read, stopping after its matching closing tag. Nested tags of the same
// name are balanced; other tags (like <b> in a title) are skipped while their
// text is kept.
func collectElementText(z *html.Tokenizer, tag string) string {
	depth := 1
	var b strings.Builder
	for depth > 0 {
		switch z.Next() {
		case html.ErrorToken:
			return b.String()
		case html.TextToken:
			b.Write(z.Text())
		case html.StartTagToken:
			if name, _ := z.TagName(); string(name) == tag {
				depth++
			}
		case html.EndTagToken:
			if name, _ := z.TagName(); string(name) == tag {
				depth--
			}
		}
	}
	return b.String()
}

func hasClass(class, want string) bool {
	for _, c := range strings.Fields(class) {
		if c == want {
			return true
		}
	}
	return false
}

func collapseSpace(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

// cleanSearchURL resolves a result link: DuckDuckGo wraps results in a
// /l/?uddg= redirect (and ad clicks go to /y.js), and protocol-relative
// links need their scheme.
func cleanSearchURL(href string) string {
	href = strings.TrimSpace(href)
	if strings.HasPrefix(href, "//") {
		href = "https:" + href
	}
	u, err := url.Parse(href)
	if err != nil {
		return ""
	}
	if strings.HasSuffix(strings.ToLower(u.Hostname()), "duckduckgo.com") {
		if u.Path == "/y.js" {
			return ""
		}
		if target := u.Query().Get("uddg"); target != "" {
			return target
		}
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return ""
	}
	return u.String()
}
