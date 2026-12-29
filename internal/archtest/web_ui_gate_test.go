package archtest

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// The web remote page (internal/remote/web) follows the approved prototype:
// a three-column desktop shell, a settings modal with four tabs, a read-only
// workspace popover, the model pill in the composer dock and one token pair
// per colour so light and dark themes stay in sync. These gates keep the
// prototype contract from drifting and keep the page free of inline code so
// its strict CSP (script-src 'self'; style-src 'self') keeps holding.

func readWebFile(t *testing.T, root, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(root, "internal", "remote", "web", name))
	if err != nil {
		t.Fatalf("read web/%s: %v", name, err)
	}
	return string(b)
}

func cssTokenBlock(t *testing.T, css, selector string) string {
	t.Helper()
	i := strings.Index(css, selector+" {")
	if i < 0 {
		t.Fatalf("app.css has no %s block", selector)
	}
	open := strings.Index(css[i:], "{")
	if open < 0 {
		t.Fatalf("app.css %s block has no opening brace", selector)
	}
	closeIdx := strings.Index(css[i+open:], "}")
	if closeIdx < 0 {
		t.Fatalf("app.css %s block is not closed", selector)
	}
	return css[i+open+1 : i+open+closeIdx]
}

var cssTokenNameRe = regexp.MustCompile(`--[a-z0-9-]+\s*:`)

func cssTokenNames(block string) []string {
	seen := map[string]bool{}
	var out []string
	for _, m := range cssTokenNameRe.FindAllString(block, -1) {
		name := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(m), ":"))
		// Font stacks do not change with the theme; they stay in :root only.
		if strings.HasPrefix(name, "--font-") {
			continue
		}
		if !seen[name] {
			seen[name] = true
			out = append(out, name)
		}
	}
	sort.Strings(out)
	return out
}

// TestWebThemeTokensMatch fails when the light (:root) and dark
// ([data-theme="dark"]) blocks stop defining the same custom properties, so a
// theme can never silently fall back to a missing token.
func TestWebThemeTokensMatch(t *testing.T) {
	root := repoRoot(t)
	css := readWebFile(t, root, "app.css")
	light := cssTokenNames(cssTokenBlock(t, css, ":root"))
	dark := cssTokenNames(cssTokenBlock(t, css, `[data-theme="dark"]`))
	if len(light) < 40 {
		t.Fatalf("app.css :root defines only %d tokens; expected the full theme pair", len(light))
	}
	lightSet := map[string]bool{}
	for _, n := range light {
		lightSet[n] = true
	}
	darkSet := map[string]bool{}
	for _, n := range dark {
		darkSet[n] = true
	}
	for _, n := range light {
		if !darkSet[n] {
			t.Errorf("token %s is defined in :root but missing from [data-theme=\"dark\"]", n)
		}
	}
	for _, n := range dark {
		if !lightSet[n] {
			t.Errorf("token %s is defined in [data-theme=\"dark\"] but missing from :root", n)
		}
	}
}

// TestWebCSSRulesUseTokensOnly rejects literal colours outside the two token
// blocks: every rule must read var(--token), which is what makes the dark
// theme a pure token swap.
func TestWebCSSRulesUseTokensOnly(t *testing.T) {
	root := repoRoot(t)
	css := readWebFile(t, root, "app.css")
	rules := css
	for _, sel := range []string{":root", `[data-theme="dark"]`} {
		block := cssTokenBlock(t, css, sel)
		rules = strings.Replace(rules, "{"+block+"}", "", 1)
	}
	for _, re := range []*regexp.Regexp{
		regexp.MustCompile(`#[0-9a-fA-F]{3,8}\b`),
		regexp.MustCompile(`rgba?\(`),
		regexp.MustCompile(`hsla?\(`),
	} {
		if m := re.FindString(rules); m != "" {
			t.Errorf("app.css rules use a literal colour %q outside the theme blocks; use a token defined in both themes", m)
		}
	}
}

// TestWebPageHasNoInlineCode keeps the page compatible with its strict CSP
// (default-src 'self'; script-src 'self'; style-src 'self'): no inline
// script, no on* handler, no style attribute and no HTML string writes.
func TestWebPageHasNoInlineCode(t *testing.T) {
	root := repoRoot(t)
	html := readWebFile(t, root, "index.html")
	for _, m := range regexp.MustCompile(`<script\b([^>]*)>`).FindAllStringSubmatch(html, -1) {
		if !strings.Contains(m[1], "src=") {
			t.Errorf("index.html has an inline <script%s>; load a file instead", m[1])
		}
	}
	if m := regexp.MustCompile(`\son[a-z]+\s*=\s*"`).FindString(html); m != "" {
		t.Errorf("index.html has an inline event handler %q", m)
	}
	if m := regexp.MustCompile(`\sstyle\s*=\s*"`).FindString(html); m != "" {
		t.Errorf("index.html has an inline style attribute %q; move it to app.css", m)
	}
	for _, name := range []string{"app.js", "session.js", "markdown.js"} {
		js := readWebFile(t, root, name)
		for _, bad := range []string{"innerHTML", "outerHTML", "insertAdjacentHTML", "document.write"} {
			if strings.Contains(js, bad) {
				t.Errorf("web/%s uses %s; build nodes with createElement/textContent", name, bad)
			}
		}
	}
}

// TestWebPagePrototypeContract pins the prototype's structure: the desktop
// three-column shell, the settings modal tabs, the read-only workspace popover,
// the model pill in the composer dock and the shortcut labels (Ctrl+N new
// chat, Ctrl+Shift+F session search, Ctrl+, settings).
func TestWebPagePrototypeContract(t *testing.T) {
	root := repoRoot(t)
	html := readWebFile(t, root, "index.html")
	js := readWebFile(t, root, "app.js")
	wantHTML := []string{
		`id="app"`, `id="sidebar"`, `id="inspector"`, `id="settings-modal"`,
		`id="ws-pop"`, `id="model-menu"`, `id="model-btn"`, `id="new-chat"`,
		`id="session-search"`, `id="send-btn"`, `id="theme-btn"`, `id="settings-btn"`,
		`id="side-toggle"`, `id="ws-btn"`, `id="view-pair"`, `id="view-chat"`,
		`id="set-theme"`, `id="set-model-list"`, `id="revoke-btn"`, `id="scrim"`, `id="toast"`,
		`data-tab="general"`, `data-tab="model"`, `data-tab="security"`, `data-tab="usage"`,
		`data-set-theme="system"`, `data-set-theme="light"`, `data-set-theme="dark"`,
		`data-itab="artifacts"`, `data-itab="workspace"`,
		`Ctrl+N`, `Ctrl+Shift+F`, `Ctrl+,`,
		`跟随系统`, `浅色`, `深色`, `只读`, `远程工作区`,
		`没有「记住允许」`, `端点与密钥只在桌面端`,
	}
	for _, s := range wantHTML {
		if !strings.Contains(html, s) {
			t.Errorf("index.html is missing the prototype contract %q", s)
		}
	}
	if strings.Contains(html, "Ctrl+F") {
		t.Error("index.html still advertises Ctrl+F; session search is Ctrl+Shift+F (Ctrl+F is the desktop in-chat find)")
	}
	for _, old := range []string{`id="view-sessions"`, `id="view-device"`, `id="refresh-sessions"`, `id="back-sessions"`} {
		if strings.Contains(html, old) {
			t.Errorf("index.html still carries the old phone-layout node %s", old)
		}
	}
	for _, s := range []string{"远程审批没有「记住允许」", "e.shiftKey", `k === "n"`, "openSettings", "toggleWsPop", "pickModel"} {
		if !strings.Contains(js, s) {
			t.Errorf("app.js is missing the prototype behaviour %q", s)
		}
	}
	for _, bad := range []string{"总是允许", "始终允许", "允许并记住"} {
		if strings.Contains(js, bad) || strings.Contains(html, bad) {
			t.Errorf("the remote page offers %q; remote approvals never remember an allow", bad)
		}
	}
}

// TestWebPageToolWhitelist checks that the page only calls the remote tools
// the desktop registers for remote devices, and that the security tab lists
// exactly that whitelist.
func TestWebPageToolWhitelist(t *testing.T) {
	root := repoRoot(t)
	js := readWebFile(t, root, "app.js")
	html := readWebFile(t, root, "index.html")
	allowed := map[string]bool{
		"yy_ask": true, "yy_turn": true, "yy_approve": true, "yy_answer": true,
		"yy_screen": true, "yy_llm_list": true, "yy_llm_pick": true,
		"yy_list_sessions": true, "yy_read_session": true,
	}
	called := map[string]bool{}
	for _, m := range regexp.MustCompile(`\btool\("([a-z0-9_]+)"`).FindAllStringSubmatch(js, -1) {
		called[m[1]] = true
		if !allowed[m[1]] {
			t.Errorf("app.js calls remote tool %q, which is not in the remote whitelist", m[1])
		}
	}
	for name := range allowed {
		if !called[name] {
			t.Errorf("app.js never calls remote tool %q; the page and the whitelist drifted apart", name)
		}
		if !strings.Contains(html, "<code>"+name+"</code>") {
			t.Errorf("index.html security tab does not list whitelisted tool %q", name)
		}
	}
}
