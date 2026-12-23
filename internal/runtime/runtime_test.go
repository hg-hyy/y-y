package runtime

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"golang.org/x/text/encoding/simplifiedchinese"
)

// TestClassifyTurn names how a finished turn ended from its finish reason,
// answer length and tool calls.
func TestClassifyTurn(t *testing.T) {
	cases := []struct {
		finish    string
		textLen   int
		toolCalls int
		want      TurnOutcome
	}{
		{"stop", 12, 0, OutcomeDone},
		{"tool_calls", 0, 2, OutcomeDone},
		{"length", 500, 0, OutcomeTruncated},
		{"stop", 0, 0, OutcomeEmpty},
	}
	for _, c := range cases {
		if got := ClassifyTurn(c.finish, c.textLen, c.toolCalls); got != c.want {
			t.Errorf("ClassifyTurn(%q, %d, %d) = %q, want %q", c.finish, c.textLen, c.toolCalls, got, c.want)
		}
	}
}

// TestEvalArithmetic checks the calculator's precedence and errors.
func TestEvalArithmetic(t *testing.T) {
	for _, c := range []struct {
		expr string
		want float64
	}{
		{"1+2*3", 7},
		{"(1+2)*3", 9},
		{"2^3^2", 512},
		{"-4/2", -2},
	} {
		got, err := Eval(c.expr)
		if err != nil || got != c.want {
			t.Errorf("Eval(%q) = %v, %v; want %v", c.expr, got, err, c.want)
		}
	}
	if _, err := Eval("1/0"); err == nil {
		t.Error("Eval(1/0) did not fail")
	}
}

// TestNormalizeURL turns typed text into an address, or a search when it
// reads as words.
func TestNormalizeURL(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"example.com", "https://example.com"},
		{"https://example.com/a", "https://example.com/a"},
		{"localhost:3000", "http://localhost:3000"},
		{"how to sort", "https://duckduckgo.com/?q=how+to+sort"},
		{"", ""},
	} {
		if got := NormalizeURL(c.in); got != c.want {
			t.Errorf("NormalizeURL(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

// TestCleanSearchURL unwraps DuckDuckGo's redirect links.
func TestCleanSearchURL(t *testing.T) {
	in := "//duckduckgo.com/l/?uddg=" + "https%3A%2F%2Fexample.com%2Fpage"
	if got := CleanSearchURL(in); got != "https://example.com/page" {
		t.Errorf("CleanSearchURL(%q) = %q", in, got)
	}
}

// TestNowText prints the local time with its UTC offset.
func TestNowText(t *testing.T) {
	got := NowText(time.Date(2026, 12, 16, 14, 47, 55, 0, time.FixedZone("x", 8*3600)))
	if !strings.Contains(got, "2026-12-16 14:47:55") || !strings.Contains(got, "UTC+08:00") {
		t.Errorf("NowText = %q", got)
	}
}

// TestFormatNumber prints a result without a needless fraction.
func TestFormatNumber(t *testing.T) {
	if got := FormatNumber(2.5); got != "2.5" {
		t.Errorf("FormatNumber(2.5) = %q", got)
	}
	if got := FormatNumber(4); got != "4" {
		t.Errorf("FormatNumber(4) = %q", got)
	}
}

// TestBrowserAddressRejectsNonWebSchemes checks the browser tools accept only
// http and https: a local file, data: or about: address never reaches the
// trusted page.
func TestBrowserAddressRejectsNonWebSchemes(t *testing.T) {
	for _, raw := range []string{"file:///C:/Windows/win.ini", "file:///etc/passwd", "ftp://example.com/x", "about:blank", "data://text/html,x", "javascript://alert(1)"} {
		if got, err := BrowserAddress(raw); err == nil {
			t.Errorf("BrowserAddress(%q) = %q, want an error", raw, got)
		}
	}
	// Words that look like a scheme but are not a URL become a web search.
	if got, err := BrowserAddress("data:text/html,<h1>x</h1>"); err != nil || !strings.HasPrefix(got, "https://") {
		t.Errorf("BrowserAddress(data:...) = %q, %v; want an https search", got, err)
	}
	if got, err := BrowserAddress("https://example.com/a"); err != nil || got != "https://example.com/a" {
		t.Errorf("BrowserAddress(https) = %q, %v", got, err)
	}
}

// TestFetchTextRefusesRedirectToPlainHTTP checks a redirect hop is judged
// like the first address: a loopback page redirecting to a non-loopback
// plain http address is refused instead of followed.
func TestFetchTextRefusesRedirectToPlainHTTP(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://example.com/landing", http.StatusFound)
	}))
	defer srv.Close()
	_, err := FetchText(context.Background(), srv.URL)
	if err == nil || !strings.Contains(err.Error(), "plain http") {
		t.Fatalf("FetchText followed a plain http redirect: %v", err)
	}
}

// TestFetchTextDecodesGBK checks a GBK page named in Content-Type comes back
// as readable UTF-8 text instead of mojibake.
func TestFetchTextDecodesGBK(t *testing.T) {
	page := `<html><head><title>标题</title></head><body><p>调度器与资料库</p></body></html>`
	body, err := simplifiedchinese.GBK.NewEncoder().Bytes([]byte(page))
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=gbk")
		w.Write(body)
	}))
	defer srv.Close()
	out, err := FetchText(context.Background(), srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "调度器与资料库") {
		t.Errorf("FetchText GBK output = %q, want the decoded text", out)
	}
}
