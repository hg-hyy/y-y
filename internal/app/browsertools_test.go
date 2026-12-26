package app

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/microsoft/agent-framework-go/tool"

	"yy/internal/tools"
)

// browserTool finds a mounted tool by name.
func browserTool(t *testing.T, a *app, name string) tool.FuncTool {
	t.Helper()
	for _, tl := range a.tools() {
		if tl.Name() != name {
			continue
		}
		ft, ok := tl.(tool.FuncTool)
		if !ok {
			t.Fatalf("%s is not a function tool", name)
		}
		return ft
	}
	t.Fatalf("%s is not mounted", name)
	return nil
}

// TestBrowserToolsHeadless checks that without a window (headless runs and
// tests) every browser tool reports why it cannot run instead of failing
// silently or panicking, and that they are mounted with approval required.
func TestBrowserToolsHeadless(t *testing.T) {
	a := &app{cfg: config{Tools: toolConfig{Browser: boolPtr(true)}}}
	calls := map[string]string{
		"browser_open":       `{"url":"https://example.com"}`,
		"browser_snapshot":   `{}`,
		"browser_screenshot": `{}`,
		"browser_click":      `{"ref":1}`,
		"browser_type":       `{"text":"hi","selector":"#q"}`,
		"browser_eval":       `{"script":"document.title"}`,
	}
	for name, args := range calls {
		tl := browserTool(t, a, name)
		req, ok := tl.(tool.ApprovalRequiredTool)
		if !ok || !req.ApprovalRequired() {
			t.Errorf("%s is not marked approval-required", name)
		}
		out, err := tl.Call(context.Background(), args)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		text, _ := out.(string)
		if !strings.Contains(text, "right-panel browser") || !strings.Contains(text, "window") {
			t.Errorf("%s headless result = %q, want a notice about the window's right-panel browser", name, text)
		}
	}
}

// TestBrowserToolsFollowToolsBrowser checks the browser group is its own
// switch: on by default and independent of tools.web, which only drops
// fetch_url and web_search; tools.browser=false turns it off.
func TestBrowserToolsFollowToolsBrowser(t *testing.T) {
	off := false
	noWeb := &app{cfg: config{Tools: toolConfig{Web: &off}}}
	for _, tl := range noWeb.tools() {
		if name := tl.Name(); name == "fetch_url" || name == "web_search" {
			t.Errorf("%s is mounted with tools.web=false", name)
		}
	}
	mounted := map[string]bool{}
	for _, tl := range (&app{cfg: config{}}).tools() {
		mounted[tl.Name()] = true
	}
	for _, name := range []string{"browser_open", "browser_snapshot", "browser_screenshot", "browser_click", "browser_type", "browser_eval"} {
		if !mounted[name] {
			t.Errorf("%s is not mounted by default; the browser group is on by default", name)
		}
	}
	disabled := &app{cfg: config{Tools: toolConfig{Web: &off, Browser: &off}}}
	for _, tl := range disabled.tools() {
		if strings.HasPrefix(tl.Name(), "browser_") {
			t.Errorf("%s is mounted with tools.browser=false", tl.Name())
		}
	}
	if !mounted["fetch_url"] || !mounted["web_search"] {
		t.Errorf("the default config does not mount the web tools: %v", mounted)
	}
}

// TestBrowserToolArguments checks the tools reject missing arguments with a
// message the model can act on, before they look for a window.
func TestBrowserToolArguments(t *testing.T) {
	a := &app{cfg: config{}}
	ctx := context.Background()
	cases := []struct {
		name string
		run  func() (string, error)
		want string
	}{
		{"browser_open empty", func() (string, error) {
			return a.browserOpen(ctx, tools.BrowserOpenInput{})
		}, "needs a url"},
		{"browser_click no target", func() (string, error) {
			return a.browserClick(ctx, tools.BrowserClickInput{})
		}, "give a ref from browser_snapshot or a CSS selector"},
		{"browser_click both", func() (string, error) {
			return a.browserClick(ctx, tools.BrowserClickInput{Ref: 1, Selector: "#a"})
		}, "not both"},
		{"browser_type empty", func() (string, error) {
			return a.browserType(ctx, tools.BrowserTypeInput{Selector: "#q"})
		}, "needs text to type"},
		{"browser_type no target", func() (string, error) {
			return a.browserType(ctx, tools.BrowserTypeInput{Text: "hi"})
		}, "give a ref from browser_snapshot or a CSS selector"},
		{"browser_eval empty", func() (string, error) {
			return a.browserEval(ctx, tools.BrowserEvalInput{Script: "  "})
		}, "needs a script"},
	}
	for _, tc := range cases {
		out, err := tc.run()
		if err != nil {
			t.Errorf("%s: unexpected Go error %v", tc.name, err)
		}
		if !strings.HasPrefix(out, "Error: ") || !strings.Contains(out, tc.want) {
			t.Errorf("%s = %q, want an Error mentioning %q", tc.name, out, tc.want)
		}
	}
}

// TestBrowserTargetExpr checks the target expression a click or a type builds:
// a snapshot ref becomes its data-yy-ref lookup, and a selector is encoded as
// data instead of being pasted into the script.
func TestBrowserTargetExpr(t *testing.T) {
	got, err := targetExpr(3, "")
	if err != nil || got != `document.querySelector('[data-yy-ref="3"]')` {
		t.Errorf("targetExpr(ref) = %q, %v", got, err)
	}
	got, err = targetExpr(0, `a[title="x"]`)
	if err != nil || got != `document.querySelector("a[title=\"x\"]")` {
		t.Errorf("targetExpr(selector) = %q, %v", got, err)
	}
	if _, err := targetExpr(1, "#a"); err == nil {
		t.Error("targetExpr accepted both a ref and a selector")
	}
	if _, err := targetExpr(0, " "); err == nil {
		t.Error("targetExpr accepted no target")
	}
}

// TestBrowserTypeJSEscapesText checks text with quotes and newlines is encoded
// as a JavaScript string literal, not pasted raw.
func TestBrowserTypeJSEscapesText(t *testing.T) {
	js := typeJS("document.querySelector('#q')", "a\"b\nc", true)
	if !strings.Contains(js, `"a\"b\nc"`) {
		t.Errorf("typeJS does not carry the text as a quoted literal:\n%s", js)
	}
	if !strings.Contains(js, "if (true)") {
		t.Errorf("typeJS does not submit when asked:\n%s", js)
	}
	if js := typeJS("document.querySelector('#q')", "x", false); !strings.Contains(js, "if (false)") {
		t.Errorf("typeJS submits when not asked:\n%s", js)
	}
}

// TestFormatSnapshot checks the snapshot text the model reads: page, numbered
// elements, then the visible text cut to max_chars.
func TestFormatSnapshot(t *testing.T) {
	data := snapshotData{
		Title: "Example Domain",
		URL:   "https://example.com/",
		Text:  "This domain is for use in illustrative examples.",
		Elements: []snapshotElement{
			{Ref: 1, Tag: "a", Label: "More information", Href: "https://iana.org/domains/example"},
			{Ref: 2, Tag: "input", Type: "text", Label: "Search"},
			{Ref: 3, Tag: "button", Label: "Go"},
		},
	}
	got := formatSnapshot(data, 0)
	want := "Page: Example Domain\n" +
		"URL: https://example.com/\n" +
		"Elements (3):\n" +
		"[1] a \"More information\" -> https://iana.org/domains/example\n" +
		"[2] input[text] \"Search\"\n" +
		"[3] button \"Go\"\n" +
		"Text:\n" +
		"This domain is for use in illustrative examples."
	if got != want {
		t.Fatalf("formatSnapshot:\n%s\nwant:\n%s", got, want)
	}
	cut := formatSnapshot(data, 10)
	if !strings.Contains(cut, "Text:\nThis domai\n…[truncated]") {
		t.Errorf("formatSnapshot(max=10) did not cut the text:\n%s", cut)
	}
	empty := formatSnapshot(snapshotData{URL: "about:blank"}, 0)
	if !strings.Contains(empty, "Page: (no title)") || !strings.Contains(empty, "Elements: none found") {
		t.Errorf("formatSnapshot(empty) = %q", empty)
	}
	if strings.Contains(empty, "Text:") {
		t.Errorf("formatSnapshot(empty) has a text section: %q", empty)
	}
}

// TestFormatEvalResult checks browser_eval's result rendering: strings as
// themselves, other values as JSON, nil as no result, and long output cut.
func TestFormatEvalResult(t *testing.T) {
	if got := formatEvalResult(nil); got != "(no result)" {
		t.Errorf("formatEvalResult(nil) = %q", got)
	}
	if got := formatEvalResult(""); got != "(empty string)" {
		t.Errorf("formatEvalResult(empty) = %q", got)
	}
	if got := formatEvalResult("hello"); got != "hello" {
		t.Errorf("formatEvalResult(string) = %q", got)
	}
	if got := formatEvalResult(map[string]any{"ok": true}); got != `{"ok":true}` {
		t.Errorf("formatEvalResult(map) = %q", got)
	}
	long := strings.Repeat("x", 9000)
	if got := formatEvalResult(long); !strings.HasSuffix(got, "…[truncated]") || len(got) > 8020 {
		t.Errorf("formatEvalResult(long) was not cut: %d characters", len(got))
	}
}

// TestDescribeBrowserCalls checks the chat step text for the browser tools.
func TestDescribeBrowserCalls(t *testing.T) {
	cases := []struct {
		name, args, lead, strong string
	}{
		{"browser_open", `{"url":"https://example.com/docs/page"}`, "Opened ", "example.com/docs"},
		{"browser_snapshot", `{}`, "Read", " the browser page"},
		{"browser_screenshot", `{}`, "Took", " a browser screenshot"},
		{"browser_click", `{"ref":3}`, "Clicked ", "#3"},
		{"browser_click", `{"selector":"#signin"}`, "Clicked ", "#signin"},
		{"browser_type", `{"ref":2,"text":"yy"}`, "Typed into ", "#2"},
		{"browser_eval", `{"script":"return document.title"}`, "Ran ", "return document.title"},
	}
	for _, tc := range cases {
		lead, strong, tail := describeCall(tc.name, tc.args)
		if lead != tc.lead || strong != tc.strong || tail != "" {
			t.Errorf("describeCall(%s, %s) = (%q, %q, %q), want (%q, %q, \"\")",
				tc.name, tc.args, lead, strong, tail, tc.lead, tc.strong)
		}
	}
}

// TestBrowserOpenRefusesLocalPage checks the model's browser_open never loads
// a local HTML file into the trusted browser page: such a file opens only in
// the untrusted artifact preview.
func TestBrowserOpenRefusesLocalPage(t *testing.T) {
	dir := t.TempDir()
	page := filepath.Join(dir, "page.html")
	if err := os.WriteFile(page, []byte("<h1>x</h1>"), 0o600); err != nil {
		t.Fatal(err)
	}
	a := &app{cfg: config{}}
	out, err := a.browserOpen(context.Background(), tools.BrowserOpenInput{URL: page})
	if err != nil {
		t.Fatalf("unexpected Go error: %v", err)
	}
	if strings.Contains(out, "Opened") || !strings.Contains(out, "untrusted artifact preview") {
		t.Fatalf("browser_open did not refuse a local page: %q", out)
	}
}
