package app

import (
	"context"
	"encoding/json"
	"math"
	"os"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/microsoft/agent-framework-go/agent"
	"github.com/microsoft/agent-framework-go/message"

	"yy/internal/tools"
	"yy/internal/transcript"
)

// TestCompactionThreshold checks the percent the config accepts and the
// reserve it leaves on a window.
func TestCompactionThreshold(t *testing.T) {
	cases := []struct {
		name    string
		cfg     compactionConfig
		window  int
		wantPct int
		wantRes int
	}{
		{"empty", compactionConfig{}, 128000, DefaultCompactPercent, 32000},
		{"percent 50", compactionConfig{Percent: 50}, 128000, 50, 64000},
		{"percent 87", compactionConfig{Percent: 87}, 128000, 87, 16640},
		{"percent 95", compactionConfig{Percent: 95}, 200000, 95, 10000},
		{"percent too low", compactionConfig{Percent: 10}, 128000, DefaultCompactPercent, 32000},
		{"percent too high", compactionConfig{Percent: 99}, 128000, DefaultCompactPercent, 32000},
		{"reserve wins", compactionConfig{Percent: 50, ReserveTokens: 500}, 2000, 50, 500},
		{"window unknown", compactionConfig{Percent: 50}, 0, 50, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.cfg.threshold(); got != tc.wantPct {
				t.Errorf("threshold() = %d, want %d", got, tc.wantPct)
			}
			if got := tc.cfg.reserveFor(tc.window); got != tc.wantRes {
				t.Errorf("reserveFor(%d) = %d, want %d", tc.window, got, tc.wantRes)
			}
		})
	}
	for in, want := range map[int]int{0: DefaultCompactPercent, 49: DefaultCompactPercent, 50: 50, 75: 75, 87: 87, 95: 95, 96: DefaultCompactPercent} {
		if got := clampCompactPercent(in); got != want {
			t.Errorf("clampCompactPercent(%d) = %d, want %d", in, got, want)
		}
	}
}

// TestContextFormats checks how the meter writes tokens, windows and shares.
func TestContextFormats(t *testing.T) {
	tokens := map[int64]string{
		0: "0", 900: "900", 999: "999", 1000: "1K", 32300: "32.3K", 128000: "128K", 1200000: "1.2M",
	}
	for in, want := range tokens {
		if got := fmtTokens(in); got != want {
			t.Errorf("fmtTokens(%d) = %q, want %q", in, got, want)
		}
	}
	windows := map[int]string{128000: "128K", 200000: "200K", 1000000: "1M", 1500000: "1.5M", 131072: "131.1K"}
	for in, want := range windows {
		if got := fmtWindow(in); got != want {
			t.Errorf("fmtWindow(%d) = %q, want %q", in, got, want)
		}
	}
	shares := map[float64]string{0: "0%", 0.01: "<0.1%", 0.3: "0.3%", 3: "3%", 33.1: "33.1%", 100: "100%"}
	for in, want := range shares {
		if got := fmtPercent(in); got != want {
			t.Errorf("fmtPercent(%v) = %q, want %q", in, got, want)
		}
	}
}

// TestScaleParts checks the estimated parts add up to the service's count,
// the rounding remainder going to the largest part.
func TestScaleParts(t *testing.T) {
	parts := []contextPart{
		{Name: "a", Tokens: 100},
		{Name: "b", Tokens: 300},
		{Name: "c", Tokens: 1},
	}
	scaleParts(parts, 1000)
	var sum int64
	for _, p := range parts {
		sum += p.Tokens
	}
	if sum != 1000 {
		t.Fatalf("parts sum to %d, want 1000: %+v", sum, parts)
	}
	if parts[1].Tokens < 748 {
		t.Errorf("the largest part = %d, want the scaled 300 and the remainder: %+v", parts[1].Tokens, parts)
	}
	// A total with nothing to scale keeps the parts as they are.
	zero := []contextPart{{Name: "a", Tokens: 0}}
	scaleParts(zero, 100)
	if zero[0].Tokens != 0 {
		t.Errorf("empty parts changed: %+v", zero)
	}
}

// TestContextBlocks checks the skills and MCP blocks are found in the
// transcript's context message.
func TestContextBlocks(t *testing.T) {
	items := []*message.Message{
		message.NewText("hello"),
		message.NewText("<context>\n<environment>win</environment>\n<skills>\n- one\n</skills>\n<mcp>\n- server\n</mcp>\n</context>\n\nWhat is up?"),
	}
	ctx := contextMessageText(items)
	if !strings.HasPrefix(ctx, "<context>") || !strings.HasSuffix(ctx, "</context>") {
		t.Fatalf("context block = %q", ctx)
	}
	if got := blockTokens(ctx, "<skills>", "</skills>"); got <= 0 {
		t.Errorf("skills tokens = %d, want > 0", got)
	}
	if got := blockTokens(ctx, "<mcp>", "</mcp>"); got <= 0 {
		t.Errorf("mcp tokens = %d, want > 0", got)
	}
	if got := blockTokens(ctx, "<connectors>", "</connectors>"); got != 0 {
		t.Errorf("missing block tokens = %d, want 0", got)
	}
	if got := contextMessageText(nil); got != "" {
		t.Errorf("context of no messages = %q", got)
	}
	if got := textTokens(""); got != 0 {
		t.Errorf("textTokens of empty = %d", got)
	}
	if got := textTokens("a"); got != 1 {
		t.Errorf("textTokens of one rune = %d, want 1", got)
	}
}

// TestTextTokensCountsCJK checks Chinese text is not undercounted fourfold:
// each CJK character counts about one token while ASCII text is four
// characters to a token.
func TestTextTokensCountsCJK(t *testing.T) {
	if got := textTokens("你好世界"); got != 4 {
		t.Errorf("textTokens(你好世界) = %d, want 4", got)
	}
	if got := textTokens("hi你好"); got != 3 {
		t.Errorf("textTokens(hi你好) = %d, want 3", got)
	}
	if got := textTokens(strings.Repeat("a", 40)); got != 10 {
		t.Errorf("textTokens(40 ascii) = %d, want 10", got)
	}
	if got := textTokens("中"); got != 1 {
		t.Errorf("textTokens(中) = %d, want 1", got)
	}
}

// TestContextUsageParts checks a fresh chat's estimate: the parts add up to
// the used count, the system prompt and the tools carry tokens, and an
// unknown model falls back to the 128K window.
func TestContextUsageParts(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "unknown-model", Theme: "dark"})
	u := a.contextUsage()
	if u.Window != 128000 || !u.WindowDefault {
		t.Fatalf("window = %d (default %v), want 128000 default", u.Window, u.WindowDefault)
	}
	if !u.Estimated {
		t.Error("a chat with no reply yet is not marked estimated")
	}
	if len(u.Parts) != 5 {
		t.Fatalf("parts = %d, want 5: %+v", len(u.Parts), u.Parts)
	}
	var sum int64
	for _, p := range u.Parts {
		sum += p.Tokens
	}
	if sum != u.Used || u.Used <= 0 {
		t.Fatalf("parts sum to %d, used %d: %+v", sum, u.Used, u.Parts)
	}
	byName := map[string]int64{}
	for _, p := range u.Parts {
		byName[p.Name] = p.Tokens
	}
	if byName["System prompt"] <= 0 || byName["Tools"] <= 0 {
		t.Errorf("system prompt or tools carry no tokens: %+v", u.Parts)
	}
	if byName["Messages"] != 0 {
		t.Errorf("an empty chat has messages: %+v", u.Parts)
	}
	if got := u.Percent(); math.Abs(got-float64(u.Used)/128000*100) > 1e-9 {
		t.Errorf("percent = %v", got)
	}
	// A model in the price table uses its own window.
	known := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark"})
	if ku := known.contextUsage(); ku.Window != 1047576 || ku.WindowDefault {
		t.Errorf("gpt-4.1-mini window = %d (default %v), want 1047576", ku.Window, ku.WindowDefault)
	}
}

// TestContextUsageScalesToServiceCount checks the meter follows the count
// the service reported, scaling the estimated parts to it.
func TestContextUsageScalesToServiceCount(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "u2-flash", Theme: "dark"})
	st, err := transcript.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	st.ReplaceItems([]*message.Message{message.NewText("hello there")})
	st.SetMeta(func(m *transcript.Meta) { m.LastContextTokens = 50000 })
	a.cur.store = st
	u := a.contextUsage()
	if u.Estimated {
		t.Error("a service count exists, the meter still says estimated")
	}
	if u.Used != 50000 {
		t.Fatalf("used = %d, want the service's 50000", u.Used)
	}
	var sum int64
	for _, p := range u.Parts {
		sum += p.Tokens
	}
	if sum != 50000 {
		t.Fatalf("parts sum to %d, want 50000: %+v", sum, u.Parts)
	}
	// The chat's own message is in the messages part.
	for _, p := range u.Parts {
		if p.Name == "Messages" && p.Tokens <= 0 {
			t.Errorf("messages part = %d, want > 0", p.Tokens)
		}
	}
}

// TestContextPanelShowsUsage opens the panel from the meter under the
// composer: the bottom strip reads the window and the panel lists the parts
// and the auto-compact controls.
func TestContextPanelShowsUsage(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "unknown-model", Theme: "dark"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()
	if !tt.HasText("Context ") || !tt.HasText("128K") {
		t.Fatalf("the composer has no context meter: %q", tt.Texts())
	}
	if tt.HasText("System prompt") {
		t.Fatal("the panel shows before it is clicked")
	}
	if err := tt.Click("Context usage"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.ctxOpen.Peek() {
		t.Fatal("the click did not open the context panel")
	}
	for _, want := range []string{
		"Context usage", "used ", "System prompt", "Tools", "Messages",
		"Connectors & MCP", "Skills", "128K context · default", "Auto-compact",
		"Summarize the chat at 75% of the window, keeping the last turns",
	} {
		if !tt.HasText(want) {
			t.Errorf("the panel is missing %q: %q", want, tt.Texts())
		}
	}
	if !tt.HasText("No window for this model in models.json") {
		t.Error("the panel does not say the window is the fallback")
	}
	// The anchor toggles the panel closed.
	if err := tt.Click("Context usage"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.ctxOpen.Peek() {
		t.Fatal("clicking the meter again did not close the panel")
	}
	if tt.HasText("System prompt") {
		t.Fatal("the panel stayed after closing")
	}
}

// TestContextPanelAutoCompact turns auto-compact on and moves its threshold
// from the panel: each change applies at once, saves the config, keeps the
// sessions and shows a toast.
func TestContextPanelAutoCompact(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "u2-flash", Theme: "dark"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()
	// A session of the chat stands in for a chat already talked to.
	a.model.mu.Lock()
	a.model.sessions = map[int]*agent.Session{a.cur.id: {}}
	a.model.mu.Unlock()

	if err := tt.Click("Context usage"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("Summarize the chat at 75% of the window") {
		t.Fatalf("the panel does not show auto-compact on at the default 75%%: %q", tt.Texts())
	}
	if err := tt.Click("Auto-compact switch"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.cfg.Compaction.enabled() {
		t.Fatal("the switch did not turn auto-compact off")
	}
	if !tt.HasText("Auto-compact off") {
		t.Errorf("no toast for turning auto-compact off: %q", tt.Texts())
	}
	if !tt.HasText("Off · the context grows until you run /compact") {
		t.Errorf("the panel did not describe auto-compact off: %q", tt.Texts())
	}
	if err := tt.Click("Auto-compact switch"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.cfg.Compaction.enabled() {
		t.Fatal("the switch did not turn auto-compact on")
	}
	if got := a.cfg.Compaction.threshold(); got != DefaultCompactPercent {
		t.Fatalf("threshold = %d, want %d", got, DefaultCompactPercent)
	}
	if !tt.HasText("Auto-compact on · summarizes at 75% of the window") {
		t.Errorf("no toast for turning auto-compact on: %q", tt.Texts())
	}
	if !tt.HasText("Summarize the chat at 75% of the window") {
		t.Errorf("the panel did not describe the new setting: %q", tt.Texts())
	}
	if a.model.getSession(a.cur.id) == nil {
		t.Fatal("turning auto-compact on forgot the chat's session")
	}
	// The threshold slider applies as it moves.
	if err := tt.Focus("Auto-compact at"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyHome)
	tt.Frame()
	if got := a.cfg.Compaction.threshold(); got != 50 {
		t.Fatalf("threshold after Home = %d, want 50", got)
	}
	if !tt.HasText("Summarize the chat at 50% of the window") {
		t.Errorf("the panel did not follow the slider: %q", tt.Texts())
	}
	// The config on disk holds the switch and the threshold.
	raw, err := os.ReadFile(mustConfigPath(t))
	if err != nil {
		t.Fatal(err)
	}
	var saved struct {
		Compaction struct {
			Enabled bool `json:"enabled"`
			Percent int  `json:"percent"`
		} `json:"compaction"`
	}
	if err := json.Unmarshal(raw, &saved); err != nil {
		t.Fatal(err)
	}
	if !saved.Compaction.Enabled || saved.Compaction.Percent != 50 {
		t.Fatalf("saved compaction = %+v, want on at 50", saved.Compaction)
	}
	if err := tt.Click("Auto-compact switch"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.cfg.Compaction.enabled() {
		t.Fatal("the switch did not turn auto-compact off")
	}
	if !tt.HasText("Auto-compact off") {
		t.Errorf("no toast for turning auto-compact off: %q", tt.Texts())
	}
	if err := tt.Click("Close context usage"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.ctxOpen.Peek() {
		t.Fatal("the close button did not close the panel")
	}
}

// TestModelPageHasNoAutoCompact checks the model page leaves auto-compact to
// the context panel: the page has no compaction controls, Save leaves the
// compaction config alone, and the panel under the composer keeps them.
func TestModelPageHasNoAutoCompact(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", Theme: "dark",
		Compaction: compactionConfig{Enabled: boolPtr(false)}})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()
	if err := tt.Click("Settings"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("Model"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	for _, gone := range []string{"Auto-compact", "Auto-compact switch", "Auto-compact at"} {
		if tt.HasText(gone) {
			t.Fatalf("the model page still shows %q: %q", gone, tt.Texts())
		}
	}
	for _, want := range []string{"Models", "Add model", "gpt-4.1-mini", "MCP servers", "Skills"} {
		if !tt.HasText(want) {
			t.Fatalf("the model page lacks %q: %q", want, tt.Texts())
		}
	}
	if err := tt.Click("Save"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.cfg.Compaction.enabled() {
		t.Fatal("Save turned auto-compact on")
	}
	if cfg := loadConfig(); cfg.Compaction.enabled() {
		t.Fatalf("the saved config turned auto-compact on: %+v", cfg.Compaction)
	}
	if err := tt.Click("Context usage"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("Auto-compact") || !tt.HasText("Off · the context grows until you run /compact") {
		t.Fatalf("the context panel lost the auto-compact controls: %q", tt.Texts())
	}
}

// TestAutoCompactionPercentThreshold runs auto-compaction configured by
// percent alone: the reserve is the window's remainder above the threshold,
// so a 2000-token window at 50% compacts above 1000 tokens.
func TestAutoCompactionPercentThreshold(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	writeModelsJSON(t, `{"tiny":{"input":1,"output":1,"context_window":2000}}`)
	fm, baseURL := newFakeModel(t,
		modelTurn{text: "first answer"},
		modelTurn{text: testSummary},
		modelTurn{text: "second answer"},
	)
	yes := true
	a, tt := appInProject(t, dir, baseURL, &yes, func(cfg *config) {
		cfg.Model = "tiny"
		cfg.Compaction = compactionConfig{
			Enabled:          boolPtr(true),
			Percent:          50,
			KeepRecentTokens: 800,
		}
	})
	big := "BIGPROMPTSTART " + strings.Repeat("a", 10000) + " BIGPROMPTEND"
	sendPrompt(t, tt, big)
	waitTurnDone(t, tt, a, 2)
	if n := summaryRequests(fm); n != 0 {
		t.Fatalf("the first turn summarized %d times, want 0", n)
	}
	comp := a.model.getCompactor()
	if comp == nil {
		t.Fatal("the run built no compactor")
	}
	if comp.Limit() != 1000 {
		t.Fatalf("compactor limit = %d, want 1000 (2000 window at 50%%)", comp.Limit())
	}
	sendPrompt(t, tt, "second question")
	waitTurnDone(t, tt, a, 4)
	if n := summaryRequests(fm); n != 1 {
		t.Fatalf("summarizer requests = %d, want exactly 1", n)
	}
	saved := savedTexts(t, a.cur.store.Path())
	if len(saved) == 0 || !strings.HasPrefix(saved[0], "assistant:[Summary]\n## Goal") {
		t.Fatalf("transcript does not start with the summary:\n%q", saved)
	}
}

// TestContextMeterFollowsCompactionMidRun checks the meter under the composer
// shows the compacted count as soon as compaction swaps the history, while the
// turn that triggered it is still running, not only on the next turn.
func TestContextMeterFollowsCompactionMidRun(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	_, baseURL := newFakeModel(t,
		modelTurn{text: "first answer"},
		modelTurn{text: testSummary},
	)
	yes := true
	a, tt := appInProject(t, dir, baseURL, &yes, func(cfg *config) {
		cfg.Compaction = compactionConfig{
			Enabled:          boolPtr(true),
			Window:           2000,
			ReserveTokens:    500,
			KeepRecentTokens: 800,
		}
	})
	big := "BIGPROMPTSTART " + strings.Repeat("a", 10000) + " BIGPROMPTEND"
	sendPrompt(t, tt, big)
	waitTurnDone(t, tt, a, 2)
	before := a.ctxUsage.Get().Used
	if before <= 0 {
		t.Fatalf("the meter reads %d tokens before compaction", before)
	}
	// A turn is in flight when the compaction swaps the history.
	a.busy.Set(true)
	tt.Frame()
	res, err := a.compactHistory(context.Background(), a.cur, a.cur.store, true, "manual")
	if err != nil || !res.Compacted {
		t.Fatalf("compaction = %+v, %v; want it to run", res, err)
	}
	waitFrames(tt)
	after := a.ctxUsage.Get().Used
	if after >= before {
		t.Fatalf("the meter still reads %d tokens after compaction, before %d", after, before)
	}
	if !tt.HasText("Context " + fmtTokens(after)) {
		t.Fatalf("the meter does not show the compacted count %s: %q", fmtTokens(after), tt.Texts())
	}
}

// TestCompactionTiersOnByDefault locks the three-layer budget on unless the
// config sets tiers to false.
func TestCompactionTiersOnByDefault(t *testing.T) {
	if !(compactionConfig{}).tiers() {
		t.Fatal("compaction tiers are off by default, want on")
	}
	if (compactionConfig{Tiers: boolPtr(true)}).tiers() != true {
		t.Fatal("tiers=true turned the tiers off")
	}
	if (compactionConfig{Tiers: boolPtr(false)}).tiers() {
		t.Fatal("tiers=false left the tiers on")
	}
}

// TestShellLookupIsCached checks the shell is located once per app: the
// context meter asks for it on every switch and compute, and each lookup
// walks PATH and probes install folders.
func TestShellLookupIsCached(t *testing.T) {
	isolateHome(t)
	real := shellFinder
	calls := 0
	shellFinder = func(prefer string) (tools.Shell, error) {
		calls++
		return real(prefer)
	}
	defer func() { shellFinder = real }()
	a := newTestApp(t, config{BaseURL: "http://127.0.0.1:1", APIKey: "test", Model: "m", Theme: "dark", Approval: "auto"})
	for i := 0; i < 5; i++ {
		if _, err := a.shell(); err != nil {
			t.Fatalf("shell lookup: %v", err)
		}
		_ = a.contextUsage()
	}
	if calls != 1 {
		t.Fatalf("the shell lookup ran %d times, want once per app", calls)
	}
}
