// The context panel's model controls: the context window size, the reasoning
// effort, and the note a chat shows when automatic compaction ran.
package app

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/microsoft/agent-framework-go/agent"
	"github.com/openai/openai-go/v3"
	"github.com/openai/openai-go/v3/responses"
	"github.com/openai/openai-go/v3/shared"
)

// TestParseWindowSize checks the sizes the context panel accepts: a token
// count with an optional K or M suffix, empty for the model's own window,
// and anything outside the accepted range refused.
func TestParseWindowSize(t *testing.T) {
	ok := map[string]int{
		"": 0, "   ": 0, "auto": 0, "default": 0,
		"128K": 128000, "128k": 128000, " 1M ": 1000000, "1.5M": 1500000,
		"200000": 200000, "1,000,000": 1000000, "4K": 4000, "10M": 10000000,
	}
	for in, want := range ok {
		got, good := parseWindowSize(in)
		if !good || got != want {
			t.Errorf("parseWindowSize(%q) = %d, %v; want %d, true", in, got, good, want)
		}
	}
	for _, in := range []string{"lots", "0", "-1", "100", "3999", "10000001", "11M", "1.5", "K", "1.2.3M"} {
		if got, good := parseWindowSize(in); good {
			t.Errorf("parseWindowSize(%q) = %d, true; want refused", in, got)
		}
	}
}

// TestContextWindowFromModelTable checks u2-flash measures against its 1M
// window from the built-in table, and that a configured override wins.
func TestContextWindowFromModelTable(t *testing.T) {
	t.Run("u2-flash", func(t *testing.T) {
		isolateProfile(t)
		a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "u2-flash", Theme: "dark"})
		u := a.contextUsage()
		if u.Window != 1000000 || u.WindowDefault || u.Custom {
			t.Fatalf("window = %d (default %v, custom %v), want 1000000 from the table", u.Window, u.WindowDefault, u.Custom)
		}
		if got := a.contextFooter(u); got != "1M context · u2-flash" {
			t.Fatalf("footer = %q, want the model's own window", got)
		}
	})
	t.Run("override", func(t *testing.T) {
		isolateProfile(t)
		a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "u2-flash", Theme: "dark", ContextWindow: 256000})
		u := a.contextUsage()
		if u.Window != 256000 || u.WindowDefault || !u.Custom {
			t.Fatalf("window = %d (default %v, custom %v), want the 256K override", u.Window, u.WindowDefault, u.Custom)
		}
		if got := a.contextFooter(u); got != "256K context · custom" {
			t.Fatalf("footer = %q, want the custom window", got)
		}
	})
}

// TestContextPanelSetsWindowSize sets the context size from the context
// panel: a bad value is refused, a valid one applies at once to the meter,
// the compactor's window and the saved config, keeps the chat's session, and
// clearing the field goes back to the model's own window.
func TestContextPanelSetsWindowSize(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "unknown-model", Theme: "dark"})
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
	for _, want := range []string{
		"Context size", "Reasoning effort", "Model default",
		"128K context · default", "No window for this model in models.json",
	} {
		if !tt.HasText(want) {
			t.Errorf("the panel lacks %q: %q", want, tt.Texts())
		}
	}

	// An invalid size is refused: the config keeps the model's own window,
	// the field goes back and a toast says what is accepted.
	if err := tt.Focus("Context window size"); err != nil {
		t.Fatal(err)
	}
	tt.Type("lots")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if a.cfg.ContextWindow != 0 {
		t.Fatalf("invalid size changed the window to %d", a.cfg.ContextWindow)
	}
	if !tt.HasText("Context size must be between 4K and 10M tokens, like 128K or 1M") {
		t.Errorf("no toast for an invalid size: %q", tt.Texts())
	}

	// A valid size applies at once.
	if err := tt.Focus("Context window size"); err != nil {
		t.Fatal(err)
	}
	tt.Type("512K")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if a.cfg.ContextWindow != 512000 {
		t.Fatalf("context window = %d, want 512000", a.cfg.ContextWindow)
	}
	if got := a.model.getWindow(); got != 512000 {
		t.Fatalf("model window = %d, want 512000", got)
	}
	if !tt.HasText("512K context · custom") {
		t.Errorf("the panel footer did not follow: %q", tt.Texts())
	}
	if tt.HasText("No window for this model in models.json") {
		t.Error("the fallback hint stayed with a custom window")
	}
	meter := ""
	for _, s := range tt.Texts() {
		if strings.HasPrefix(s, "Context ") && strings.Contains(s, "512K") {
			meter = s
		}
	}
	if meter == "" {
		t.Errorf("the composer meter did not follow the new window: %q", tt.Texts())
	}
	if !tt.HasText("Context window set to 512K") {
		t.Errorf("no toast for the new size: %q", tt.Texts())
	}
	if a.model.getSession(a.cur.id) == nil {
		t.Fatal("setting the context size forgot the chat's session")
	}
	raw, err := os.ReadFile(mustConfigPath(t))
	if err != nil {
		t.Fatal(err)
	}
	var saved struct {
		ContextWindow int `json:"context_window"`
	}
	if err := json.Unmarshal(raw, &saved); err != nil {
		t.Fatal(err)
	}
	if saved.ContextWindow != 512000 {
		t.Fatalf("saved context_window = %d, want 512000", saved.ContextWindow)
	}
	if cfg := loadConfig(); cfg.ContextWindow != 512000 || cfg.contextWindow() != 512000 {
		t.Fatalf("loaded config window = %d (effective %d), want 512000", cfg.ContextWindow, cfg.contextWindow())
	}

	// Clearing the field goes back to the model's own window (here the 128K
	// fallback, as the model is not in the table).
	if err := tt.Focus("Context window size"); err != nil {
		t.Fatal(err)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Key(0, ui.KeyBackspace)
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if a.cfg.ContextWindow != 0 {
		t.Fatalf("clearing the field left the window at %d", a.cfg.ContextWindow)
	}
	if !tt.HasText("128K context · default") {
		t.Errorf("the panel did not go back to the fallback: %q", tt.Texts())
	}
	if !tt.HasText("Context window back to the model's own (128K)") {
		t.Errorf("no toast for going back: %q", tt.Texts())
	}
}

// TestContextPanelSetsReasoningEffort picks a reasoning effort from the
// context panel: it applies at once, saves the config, shows a toast, and
// choosing the model default clears it again.
func TestContextPanelSetsReasoningEffort(t *testing.T) {
	isolateProfile(t)
	a := newTestApp(t, config{BaseURL: "https://api.openai.com/v1", Model: "u2-flash", Theme: "dark"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()
	a.model.mu.Lock()
	a.model.sessions = map[int]*agent.Session{a.cur.id: {}}
	a.model.mu.Unlock()

	if err := tt.Click("Context usage"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("Model default") {
		t.Fatalf("the effort drop-down does not show the default: %q", tt.Texts())
	}
	if err := tt.Click("Reasoning effort"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("High"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.cfg.ReasoningEffort != "high" {
		t.Fatalf("reasoning effort = %q, want high", a.cfg.ReasoningEffort)
	}
	if !tt.HasText("Reasoning effort: High") {
		t.Errorf("no toast for the effort: %q", tt.Texts())
	}
	if cfg := loadConfig(); cfg.ReasoningEffort != "high" {
		t.Fatalf("saved reasoning effort = %q, want high", cfg.ReasoningEffort)
	}
	if a.model.getSession(a.cur.id) == nil {
		t.Fatal("setting the effort forgot the chat's session")
	}

	// Choosing the model default clears the effort.
	if err := tt.Click("Reasoning effort"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("Model default"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.cfg.ReasoningEffort != "" {
		t.Fatalf("reasoning effort = %q, want empty after Model default", a.cfg.ReasoningEffort)
	}
	if !tt.HasText("Reasoning effort follows the model") {
		t.Errorf("no toast for clearing the effort: %q", tt.Texts())
	}
	if cfg := loadConfig(); cfg.ReasoningEffort != "" {
		t.Fatalf("saved reasoning effort = %q, want empty", cfg.ReasoningEffort)
	}
}

// TestEffortRunOptions checks the run options carry the effort where each
// OpenAI API puts it, and add nothing when no effort is chosen.
func TestEffortRunOptions(t *testing.T) {
	if got := effortRunOptions(config{}, ""); len(got) != 0 {
		t.Fatalf("empty effort made %d options, want none", len(got))
	}
	if got := effortRunOptions(config{}, "bogus"); len(got) != 0 {
		t.Fatalf("unknown effort made %d options, want none", len(got))
	}
	chat := effortRunOptions(config{}, "high")
	if len(chat) != 1 {
		t.Fatalf("chat completions options = %d, want 1", len(chat))
	}
	cp, ok := chat[0].MAFValue().(openai.ChatCompletionNewParams)
	if !ok || cp.ReasoningEffort != openai.ReasoningEffortHigh {
		t.Fatalf("chat completions params = %#v, want reasoning_effort high", chat[0].MAFValue())
	}
	resp := effortRunOptions(config{API: "responses"}, "low")
	if len(resp) != 1 {
		t.Fatalf("responses options = %d, want 1", len(resp))
	}
	rp, ok := resp[0].MAFValue().(responses.ResponseNewParams)
	if !ok || rp.Reasoning.Effort != shared.ReasoningEffortLow {
		t.Fatalf("responses params = %#v, want reasoning.effort low", resp[0].MAFValue())
	}
}

// TestReasoningEffortSentWithRequests checks a chosen effort rides on the
// request as reasoning_effort, and that the default sends no such field.
func TestReasoningEffortSentWithRequests(t *testing.T) {
	isolateProfile(t)
	fm, baseURL := newFakeModel(t, modelTurn{text: "hi"})
	a := newTestApp(t, config{BaseURL: baseURL, APIKey: "test", Model: "m", Theme: "dark", Approval: "auto", ReasoningEffort: "high"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()
	sendPrompt(t, tt, "first")
	waitTurnDone(t, tt, a, 2)
	if got := fm.bodyAt(0)["reasoning_effort"]; got != "high" {
		t.Fatalf("request reasoning_effort = %v, want high", got)
	}
}

// TestNoReasoningEffortByDefault checks a request with no effort chosen
// carries no reasoning_effort field, so an endpoint that rejects it is fine.
func TestNoReasoningEffortByDefault(t *testing.T) {
	isolateProfile(t)
	fm, baseURL := newFakeModel(t, modelTurn{text: "hi"})
	a := newTestApp(t, config{BaseURL: baseURL, APIKey: "test", Model: "m", Theme: "dark", Approval: "auto"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()
	sendPrompt(t, tt, "first")
	waitTurnDone(t, tt, a, 2)
	if _, ok := fm.bodyAt(0)["reasoning_effort"]; ok {
		t.Fatalf("default request carries reasoning_effort = %v", fm.bodyAt(0)["reasoning_effort"])
	}
}

// TestCompactionTierThresholds checks the panel's threshold drives the
// summary layer while prune stays at the cheaper 50% and collapse at 90%.
func TestCompactionTierThresholds(t *testing.T) {
	cases := []struct {
		name                 string
		cfg                  compactionConfig
		prune, summary, coll int
	}{
		{"default", compactionConfig{}, 50, 75, 90},
		{"percent 50", compactionConfig{Percent: 50}, 50, 50, 90},
		{"percent 60", compactionConfig{Percent: 60}, 50, 60, 90},
		{"percent 95", compactionConfig{Percent: 95}, 50, 95, 95},
		{"explicit", compactionConfig{Percent: 60, PrunePercent: 40, SummaryPercent: 80, CollapsePercent: 85}, 40, 80, 85},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.cfg.prunePercent(); got != tc.prune {
				t.Errorf("prunePercent() = %d, want %d", got, tc.prune)
			}
			if got := tc.cfg.summaryPercent(); got != tc.summary {
				t.Errorf("summaryPercent() = %d, want %d", got, tc.summary)
			}
			if got := tc.cfg.collapsePercent(); got != tc.coll {
				t.Errorf("collapsePercent() = %d, want %d", got, tc.coll)
			}
		})
	}
}

// TestAutoCompactionCountsServiceTokens checks automatic compaction triggers
// on the provider's own count of the last request even when the local
// estimate of the history is low, and that the chat says it ran: a note
// line above the reply and a toast.
func TestAutoCompactionCountsServiceTokens(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	writeModelsJSON(t, `{"tiny":{"input":1,"output":1,"context_window":2000}}`)
	fm, baseURL := newFakeModel(t,
		modelTurn{text: "first answer", usage: &modelUsage{prompt: 1800, completion: 20}},
		modelTurn{text: testSummary},
		modelTurn{text: "second answer", usage: &modelUsage{prompt: 900, completion: 20}},
	)
	yes := true
	a, tt := appInProject(t, dir, baseURL, &yes, func(cfg *config) {
		cfg.Model = "tiny"
		cfg.Compaction = compactionConfig{Enabled: boolPtr(true), Percent: 50, KeepRecentTokens: 800}
	})
	// A short prompt: the local estimate of the history is far below the
	// window, so only the provider's own count can push it over the threshold.
	sendPrompt(t, tt, "hello")
	waitTurnDone(t, tt, a, 2)
	if n := summaryRequests(fm); n != 0 {
		t.Fatalf("the first turn summarized %d times, want 0", n)
	}
	if got := readMeta(t, a.cur.store).LastContextTokens; got != 1800 {
		t.Fatalf("LastContextTokens = %d, want the provider's 1800", got)
	}
	sendPrompt(t, tt, "follow up")
	waitTurnDone(t, tt, a, 4)
	if n := summaryRequests(fm); n != 1 {
		t.Fatalf("summarizer requests = %d, want 1", n)
	}
	saved := savedTexts(t, a.cur.store.Path())
	if len(saved) == 0 || !strings.HasPrefix(saved[0], "assistant:[Summary]\n## Goal") {
		t.Fatalf("transcript does not start with the summary: %q", saved)
	}
	note := ""
	for _, s := range tt.Texts() {
		if strings.Contains(s, "Context compacted") {
			note = s
		}
	}
	if !strings.Contains(note, "older history was summarized") || !strings.Contains(note, "→") || !strings.Contains(note, "messages") {
		t.Fatalf("compaction note = %q; want the layer and the shrink", note)
	}
	if !strings.Contains(note, "1.8K") {
		t.Errorf("compaction note = %q; want the provider's count as the before size", note)
	}
}
