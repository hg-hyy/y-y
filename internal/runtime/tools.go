// The small pieces the tools need: an arithmetic evaluator, and a reader of
// pages that turns HTML into text.

package runtime

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"yy/internal/approval"
	"yy/internal/charset"
	"yy/internal/guard"
	"yy/internal/policy"
	"yy/internal/webclient"
	"yy/internal/webrobots"
)

// fetchUserAgent identifies yy to the sites it reads.
const fetchUserAgent = "yy/0.1 (desktop agent)"

// fetchRobots caches each host's robots.txt for the process, and
// fetchLimiter keeps at least one second between two page requests to the
// same host. They are package variables so tests can install fresh ones.
var (
	fetchRobots  = webrobots.NewCache(fetchUserAgent)
	fetchLimiter = webrobots.NewLimiter(webrobots.DefaultDelay)
)

// FormatNumber prints a result without a needless fraction.
func FormatNumber(v float64) string {
	return strconv.FormatFloat(v, 'g', -1, 64)
}

// NowText is the now tool's answer: the local date, time, weekday and UTC
// offset, so the model can read the exact time instead of only the date its
// session context carries.
func NowText(t time.Time) string {
	_, offset := t.Zone()
	sign := "+"
	if offset < 0 {
		sign = "-"
		offset = -offset
	}
	return fmt.Sprintf("%s (UTC%s%02d:%02d)", t.Format("2006-01-02 15:04:05 Monday"), sign, offset/3600, (offset%3600)/60)
}

// Eval evaluates an arithmetic expression: numbers, + - * / % ^, parentheses
// and a leading sign.
func Eval(expr string) (float64, error) {
	p := &parser{src: []rune(expr)}
	p.skipSpace()
	if p.eof() {
		return 0, errors.New("empty expression")
	}
	v, err := p.sum()
	if err != nil {
		return 0, err
	}
	p.skipSpace()
	if !p.eof() {
		return 0, fmt.Errorf("unexpected %q at %d", string(p.src[p.i]), p.i)
	}
	return v, nil
}

type parser struct {
	src []rune
	i   int
}

func (p *parser) eof() bool { return p.i >= len(p.src) }

func (p *parser) skipSpace() {
	for !p.eof() && unicode.IsSpace(p.src[p.i]) {
		p.i++
	}
}

func (p *parser) peek() rune {
	if p.eof() {
		return 0
	}
	return p.src[p.i]
}

// sum parses terms joined by + and -.
func (p *parser) sum() (float64, error) {
	v, err := p.product()
	if err != nil {
		return 0, err
	}
	for {
		p.skipSpace()
		op := p.peek()
		if op != '+' && op != '-' {
			return v, nil
		}
		p.i++
		rhs, err := p.product()
		if err != nil {
			return 0, err
		}
		if op == '+' {
			v += rhs
		} else {
			v -= rhs
		}
	}
}

// product parses factors joined by *, / and %.
func (p *parser) product() (float64, error) {
	v, err := p.power()
	if err != nil {
		return 0, err
	}
	for {
		p.skipSpace()
		op := p.peek()
		if op != '*' && op != '/' && op != '%' {
			return v, nil
		}
		p.i++
		rhs, err := p.power()
		if err != nil {
			return 0, err
		}
		switch op {
		case '*':
			v *= rhs
		case '/':
			if rhs == 0 {
				return 0, errors.New("division by zero")
			}
			v /= rhs
		case '%':
			if rhs == 0 {
				return 0, errors.New("division by zero")
			}
			// math.Mod keeps fractional operands meaningful: 5.5 % 2 = 1.5
			// and 10 % 0.5 = 0 instead of truncating to integers.
			v = math.Mod(v, rhs)
		}
	}
}

// power parses a unary value and its exponent.
func (p *parser) power() (float64, error) {
	v, err := p.unary()
	if err != nil {
		return 0, err
	}
	p.skipSpace()
	if p.peek() == '^' {
		p.i++
		exp, err := p.power()
		if err != nil {
			return 0, err
		}
		return math.Pow(v, exp), nil
	}
	return v, nil
}

func (p *parser) unary() (float64, error) {
	p.skipSpace()
	switch p.peek() {
	case '-':
		p.i++
		v, err := p.unary()
		return -v, err
	case '+':
		p.i++
		return p.unary()
	}
	return p.primary()
}

func (p *parser) primary() (float64, error) {
	p.skipSpace()
	if p.peek() == '(' {
		p.i++
		v, err := p.sum()
		if err != nil {
			return 0, err
		}
		p.skipSpace()
		if p.peek() != ')' {
			return 0, errors.New("missing )")
		}
		p.i++
		return v, nil
	}
	start := p.i
	for !p.eof() && (unicode.IsDigit(p.src[p.i]) || p.src[p.i] == '.') {
		p.i++
	}
	if start == p.i {
		if p.eof() {
			return 0, errors.New("unexpected end")
		}
		return 0, fmt.Errorf("unexpected %q at %d", string(p.src[p.i]), p.i)
	}
	return strconv.ParseFloat(string(p.src[start:p.i]), 64)
}

// BrowserAddress normalizes an address for the browser tools and refuses a
// plain http address that is not loopback. Only http and https are accepted:
// a local file, data: or about: address must never load in the trusted page.
func BrowserAddress(raw string) (string, error) {
	addr := NormalizeURL(raw)
	if addr == "" {
		return "", fmt.Errorf("%q is not an address", raw)
	}
	u, err := url.Parse(addr)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", fmt.Errorf("%q is not an http or https address", raw)
	}
	if policy.PlaintextURL(addr) {
		return "", fmt.Errorf("plain http is not allowed for %s; use https", addr)
	}
	return addr, nil
}

// checkFetchRedirect applies the address and network rules to every redirect
// hop of a fetch: a redirect may not drop to plain http or leave http(s), and
// a redirect to a different host the network rules deny or only allow after
// asking is refused (there is no dialog in the middle of a fetch).
func checkFetchRedirect(req *http.Request, via []*http.Request) error {
	if len(via) >= 5 {
		return errors.New("stopped after 5 redirects")
	}
	if req == nil || req.URL == nil {
		return errors.New("redirect without a target address")
	}
	u := req.URL
	if u.Scheme != "http" && u.Scheme != "https" {
		return fmt.Errorf("redirect to %q is not an http or https address", u.String())
	}
	if policy.PlaintextURL(u.String()) {
		return fmt.Errorf("plain http is not allowed for %s; use https", u.Hostname())
	}
	host := policy.NormalizeHost(u.Hostname())
	initial := ""
	if len(via) > 0 && via[0].URL != nil {
		initial = policy.NormalizeHost(via[0].URL.Hostname())
	}
	if host != initial {
		if verdict, id, ok := guard.DecideHost(host); ok && verdict != "allow" {
			return fmt.Errorf("redirect to %s is blocked by network rule %s (%s)", host, id, verdict)
		}
	}
	return nil
}

type fetchAskAllowKey struct{}

// WithFetchAskAllowed records that an "ask" network rule has already been
// resolved to allow for this fetch without a per-URL dialog (for example in
// unsafe mode, where "ask" rules never prompt).
func WithFetchAskAllowed(ctx context.Context) context.Context {
	return context.WithValue(ctx, fetchAskAllowKey{}, true)
}

// WithFetchAskPromptRequired overrides any ambient dialog approval on ctx
// for a fetch that has no per-URL approval dialog of its own (such as a fetch
// issued inside run_script), so an "ask" network rule is refused there.
func WithFetchAskPromptRequired(ctx context.Context) context.Context {
	return context.WithValue(ctx, fetchAskAllowKey{}, false)
}

func fetchAskAllowed(ctx context.Context) bool {
	if allowed, ok := ctx.Value(fetchAskAllowKey{}).(bool); ok {
		return allowed
	}
	return approval.PersonApproved(ctx)
}

// FetchText reads a page or a text file at an http(s) address, as text.
func FetchText(ctx context.Context, rawURL string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return "", err
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return "", fmt.Errorf("%q is not an http or https address", rawURL)
	}
	if policy.PlaintextURL(u.String()) {
		return "", fmt.Errorf("plain http is not allowed for %s; use https", u.Hostname())
	}
	// The first hop always refuses a network "deny" rule. An "ask" rule is
	// allowed only after the person approved this call in the dialog (or in
	// unsafe mode, where ask resolves to allow); without a dialog (bare
	// callers, run_script fetches) ask stays refused, like redirect hops.
	if host := policy.NormalizeHost(u.Hostname()); host != "" {
		if verdict, id, ok := guard.DecideHost(host); ok &&
			(verdict == "deny" || (verdict == "ask" && !fetchAskAllowed(ctx))) {
			return "", fmt.Errorf("%s is blocked by network rule %s (%s)", host, id, verdict)
		}
	}
	// A site's robots.txt rules are honoured like library_add does: the rules
	// are fetched once per host (a missing or unreadable robots.txt allows
	// every path) and the page request waits its turn behind the per-host
	// gap, so repeated fetch_url calls do not hammer one site.
	client := webclient.New(20*time.Second, checkFetchRedirect)
	if fetchRobots.Disallowed(ctx, client, u) {
		return "", fmt.Errorf("%s is blocked by robots.txt", u.String())
	}
	if err := fetchLimiter.Wait(ctx, u.Host); err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", fetchUserAgent)
	req.Header.Set("Accept", "text/html,text/plain;q=0.9,*/*;q=0.5")
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return "", fmt.Errorf("the page answered %s", resp.Status)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 512<<10))
	if err != nil {
		return "", err
	}
	text := charset.Decode(body, resp.Header.Get("Content-Type"))
	if strings.Contains(resp.Header.Get("Content-Type"), "html") || strings.HasPrefix(strings.TrimSpace(text), "<") {
		text = HTMLText(text)
	}
	text = strings.Join(strings.Fields(text), " ")
	const limit = 6000
	if len(text) > limit {
		// Cut on a rune boundary so a multi-byte character is never split
		// into invalid UTF-8 at the edge of the kept text.
		cut := limit
		for cut > 0 && !utf8.RuneStart(text[cut]) {
			cut--
		}
		text = text[:cut] + " …(truncated)"
	}
	if text == "" {
		return "The page had no text.", nil
	}
	return text, nil
}

// HTMLText keeps the text of an HTML document and drops its markup, scripts
// and styles. A script, style or noscript element is skipped up to its own
// closing tag as one block: code inside them may contain "<" or even "</p>",
// which is text, not markup.
func HTMLText(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); {
		if s[i] != '<' {
			j := strings.IndexByte(s[i:], '<')
			if j < 0 {
				j = len(s) - i
			}
			b.WriteString(s[i : i+j])
			i += j
			continue
		}
		if strings.HasPrefix(s[i:], "<!--") {
			if end := strings.Index(s[i+4:], "-->"); end >= 0 {
				i += 4 + end + 3
				continue
			}
			break
		}
		end := strings.IndexByte(s[i:], '>')
		if end < 0 {
			break
		}
		raw := strings.TrimSpace(s[i+1 : i+end])
		closing := strings.HasPrefix(raw, "/")
		if closing {
			raw = strings.TrimSpace(raw[1:])
		}
		name := strings.ToLower(raw)
		if k := strings.IndexAny(name, " \t\r\n/"); k >= 0 {
			name = name[:k]
		}
		i += end + 1
		if name == "script" || name == "style" || name == "noscript" {
			if !closing {
				close := indexClosingTag(s[i:], name)
				if close < 0 {
					break
				}
				i += close
				if gt := strings.IndexByte(s[i:], '>'); gt >= 0 {
					i += gt + 1
				} else {
					break
				}
			}
			continue
		}
		if !closing && (name == "p" || name == "div" || name == "br" || name == "li" || name == "tr" || name == "h1" || name == "h2" || name == "h3" || name == "section" || name == "article") {
			b.WriteByte('\n')
		}
	}
	out := b.String()
	out = strings.NewReplacer(
		"&nbsp;", " ", "&amp;", "&", "&lt;", "<", "&gt;", ">",
		"&quot;", `"`, "&#39;", "'", "&mdash;", "—", "&ndash;", "–",
	).Replace(out)
	return out
}

// indexClosingTag finds "</name" in s, ignoring case, followed by ">",
// whitespace or "/". It returns the offset of "<", or -1.
func indexClosingTag(s, name string) int {
	for i := 0; i+2+len(name) <= len(s); i++ {
		if s[i] != '<' || s[i+1] != '/' || !strings.EqualFold(s[i+2:i+2+len(name)], name) {
			continue
		}
		after := i + 2 + len(name)
		if after >= len(s) {
			return i
		}
		switch s[after] {
		case ' ', '\t', '\r', '\n', '>', '/':
			return i
		}
	}
	return -1
}

// NormalizeURL turns what the user typed into an address: one already, or a
// search of what reads as words.
func NormalizeURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if strings.Contains(raw, "://") || strings.HasPrefix(raw, "about:") {
		return raw
	}
	if strings.HasPrefix(raw, "localhost") || strings.HasPrefix(raw, "127.") {
		return "http://" + raw
	}
	host := raw
	if i := strings.IndexByte(host, '/'); i >= 0 {
		host = host[:i]
	}
	if strings.ContainsAny(host, " ") || !strings.Contains(host, ".") {
		return "https://duckduckgo.com/?q=" + url.QueryEscape(raw)
	}
	return "https://" + raw
}
