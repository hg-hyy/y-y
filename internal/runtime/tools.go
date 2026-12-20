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

	"yy/internal/guard"
	"yy/internal/policy"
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
			v = float64(int64(v) % int64(rhs))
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
	host := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
	initial := ""
	if len(via) > 0 && via[0].URL != nil {
		initial = strings.TrimSuffix(strings.ToLower(via[0].URL.Hostname()), ".")
	}
	if host != initial {
		if verdict, id, ok := guard.DecideHost(host); ok && verdict != "allow" {
			return fmt.Errorf("redirect to %s is blocked by network rule %s (%s)", host, id, verdict)
		}
	}
	return nil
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
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "yy/0.1 (desktop agent)")
	req.Header.Set("Accept", "text/html,text/plain;q=0.9,*/*;q=0.5")
	client := &http.Client{Timeout: 20 * time.Second, CheckRedirect: checkFetchRedirect}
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
	text := string(body)
	if strings.Contains(resp.Header.Get("Content-Type"), "html") || strings.HasPrefix(strings.TrimSpace(text), "<") {
		text = HTMLText(text)
	}
	text = strings.Join(strings.Fields(text), " ")
	const limit = 6000
	if len(text) > limit {
		text = text[:limit] + " …(truncated)"
	}
	if text == "" {
		return "The page had no text.", nil
	}
	return text, nil
}

// HTMLText keeps the text of an HTML document and drops its markup, scripts
// and styles.
func HTMLText(s string) string {
	var b strings.Builder
	skip := 0
	for i := 0; i < len(s); {
		if s[i] != '<' {
			j := strings.IndexByte(s[i:], '<')
			if j < 0 {
				j = len(s) - i
			}
			if skip == 0 {
				b.WriteString(s[i : i+j])
			}
			i += j
			continue
		}
		end := strings.IndexByte(s[i:], '>')
		if end < 0 {
			break
		}
		tag := strings.ToLower(strings.TrimSpace(s[i+1 : i+end]))
		name := tag
		if k := strings.IndexAny(name, " \t\r\n/"); k >= 0 {
			name = name[:k]
		}
		switch {
		case name == "script" || name == "style" || name == "noscript":
			skip++
		case name == "/script" || name == "/style" || name == "/noscript":
			if skip > 0 {
				skip--
			}
		case skip == 0 && (name == "p" || name == "div" || name == "br" || name == "li" || name == "tr" || name == "h1" || name == "h2" || name == "h3" || name == "section" || name == "article"):
			b.WriteByte('\n')
		}
		i += end + 1
	}
	out := b.String()
	out = strings.NewReplacer(
		"&nbsp;", " ", "&amp;", "&", "&lt;", "<", "&gt;", ">",
		"&quot;", `"`, "&#39;", "'", "&mdash;", "—", "&ndash;", "–",
	).Replace(out)
	return out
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
