package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestSettingsSearchOpensPage types into the settings search box: the
// results replace the navigation, and a click opens the page and sub-tab
// the setting lives on, with the navigation back.
func TestSettingsSearchOpensPage(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	if err := tt.Click("Settings"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Focus("Search settings"); err != nil {
		t.Fatal(err)
	}
	tt.Type("sandbox")
	if !tt.HasText("Sandbox mode") || !tt.HasText("Sandbox rules") || !tt.HasText("Shell network") {
		t.Fatalf("the sandbox search lacks its results: %q", tt.Texts())
	}
	if !tt.HasText("Security › Sandbox") {
		t.Fatalf("the results lack their trail: %q", tt.Texts())
	}
	if err := tt.Click("Sandbox rules"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.settingsTab.Get() != settingsSecurityTab || a.securityTab.Get() != securitySandboxTab {
		t.Fatalf("tab %d sub %d, want the security sandbox group", a.settingsTab.Get(), a.securityTab.Get())
	}
	if q := a.settingsQuery.Get(); q != "" {
		t.Fatalf("the search stayed %q after the jump", q)
	}
	if !tt.HasText("Shell network") {
		t.Fatalf("the sandbox group did not show: %q", tt.Texts())
	}
	// The navigation is back: another page opens from it.
	if err := tt.Click("Model"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.settingsTab.Get() != settingsModelTab {
		t.Fatalf("tab %d, want the model page", a.settingsTab.Get())
	}
}

// TestSettingsSearchCrossLanguage finds settings by their other-language
// title: a Chinese word finds the English page, and a title starting with
// the query comes first.
func TestSettingsSearchCrossLanguage(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	if err := tt.Click("Settings"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Focus("Search settings"); err != nil {
		t.Fatal(err)
	}
	tt.Type("黑名单")
	if !tt.HasText("Program blacklist") || !tt.HasText("Security › Guard rules") {
		t.Fatalf("the Chinese query lacks its English result: %q", tt.Texts())
	}
	if err := tt.Click("Program blacklist"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.settingsTab.Get() != settingsSecurityTab || a.securityTab.Get() != securityRulesTab {
		t.Fatalf("tab %d sub %d, want the security guard rules group", a.settingsTab.Get(), a.securityTab.Get())
	}
	if !tt.HasText("Command rules") {
		t.Fatalf("the guard rules group did not show: %q", tt.Texts())
	}
	// A query that matches nothing says so, and the navigation comes back
	// once the box is emptied.
	if err := tt.Focus("Search settings"); err != nil {
		t.Fatal(err)
	}
	tt.Type("zzzz")
	if !tt.HasText("No settings match.") {
		t.Fatalf("a query with no match said nothing: %q", tt.Texts())
	}
	a.settingsQuery.Set("")
	tt.Frame()
	if err := tt.Click("Usage"); err != nil {
		t.Fatalf("the navigation did not come back: %v", err)
	}
	tt.Frame()
	if a.settingsTab.Get() != settingsUsageTab {
		t.Fatalf("tab %d, want the usage page", a.settingsTab.Get())
	}
}

// TestSettingsSearchMatches checks the search itself: every word must
// match, either language counts, a title starting with the query comes
// first and blank queries match nothing.
func TestSettingsSearchMatches(t *testing.T) {
	spots := settingsSearch("sandbox")
	if len(spots) != 5 {
		t.Fatalf("sandbox matched %d spots, want 5", len(spots))
	}
	// The two cards whose title starts with the query come first, then the
	// rows found through their sub-tab or card, in index order.
	want := []string{"Sandbox mode", "Sandbox rules", "Shell network", "System rules", "Custom rules"}
	for i, w := range want {
		if spots[i].title[0] != w {
			t.Fatalf("sandbox order: spot %d is %q, want %q", i, spots[i].title[0], w)
		}
	}
	for _, sp := range settingsSearch("security sandbox") {
		if sp.page[0] != "Security" {
			t.Fatalf("security sandbox matched %q on %q", sp.title[0], sp.page[0])
		}
		if sp.group[0] != "Sandbox" && sp.section[0] != "Sandbox mode" {
			t.Fatalf("security sandbox matched %q outside the sandbox group", sp.title[0])
		}
	}
	if got := settingsSearch("黑名单"); len(got) != 1 || got[0].title[0] != "Program blacklist" {
		t.Fatalf("黑名单 matched %d spots", len(got))
	}
	if got := settingsSearch("reply style"); len(got) != 2 || got[0].title[0] != "Reply style" || got[1].title[0] != "Style" {
		t.Fatalf("reply style matched %d spots", len(got))
	}
	if got := settingsSearch("zzzz"); len(got) != 0 {
		t.Fatalf("zzzz matched %d spots", len(got))
	}
	if got := settingsSearch("   "); len(got) != 0 {
		t.Fatalf("a blank query matched %d spots", len(got))
	}
}

// TestSettingsIndexMatchesPages walks the settings index: every spot
// opens its page and the title the index names is shown there, so the
// index and the pages do not drift apart.
func TestSettingsIndexMatchesPages(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	if err := tt.Click("Settings"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	spots := settingsIndex()
	if len(spots) < 30 {
		t.Fatalf("the index has only %d spots", len(spots))
	}
	for _, sp := range spots {
		a.openSettingsSpot(sp)
		if sp.tab == settingsUsageTab {
			// The usage cards only show with data, and the jump refreshes
			// the rows from disk, so seed them again.
			a.usageRows.Set([]usageRow{{Title: "chat", InputTokens: 10, OutputTokens: 5, CostKnown: true}})
			a.usageMetrics.Set(usageMetrics{})
		}
		tt.Frame()
		if a.settingsTab.Get() != sp.tab {
			t.Fatalf("%s: tab %d, want %d", sp.title[0], a.settingsTab.Get(), sp.tab)
		}
		if sp.tab == settingsSecurityTab && a.securityTab.Get() != sp.sub {
			t.Fatalf("%s: security sub-tab %d, want %d", sp.title[0], a.securityTab.Get(), sp.sub)
		}
		if want := tr(sp.title[0], sp.title[1]); !tt.HasText(want) {
			t.Fatalf("%s: the page does not show %q: %q", sp.title[0], want, tt.Texts())
		}
	}
}
