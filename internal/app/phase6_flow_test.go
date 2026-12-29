package app

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"yy/internal/hooks"
	"yy/internal/prompt"
	"yy/internal/session"
	"yy/internal/tools"
	"yy/internal/toolsurface"
	"yy/internal/transcript"
	"yy/internal/yyhome"
)

// testSummary is the seven-section summary the scripted model returns for a
// compaction request, with every heading the summarizer prompt asks for.
const testSummary = "## Goal\nAnswer the user's questions.\n\n## Constraints\nNone beyond the user's request.\n\n## Hard Facts\n- None.\n\n## Progress\n- Said hello.\n\n## Files\n- None.\n\n## Open Questions\n- None.\n\n## Next Steps\n- Answer the next question."

func boolPtr(v bool) *bool { return &v }
func intPtr(v int) *int    { return &v }

// summaryRequests counts the requests the fake model received for the
// compaction summarizer, recognised by its system prompt.
func summaryRequests(fm *fakeModel) int {
	fm.mu.Lock()
	defer fm.mu.Unlock()
	n := 0
	for _, body := range fm.bodies {
		if strings.Contains(systemTextOf(body), "You are a conversation summarizer") {
			n++
		}
	}
	return n
}

// hookScript picks the script syntax of the shell yy runs hooks with.
func hookScript(t *testing.T, posix, powershell string) string {
	t.Helper()
	sh, err := tools.FindShell("")
	if err != nil {
		t.Fatalf("no shell: %v", err)
	}
	if sh.Name == "bash" {
		return posix
	}
	return powershell
}

// writeModelsJSON writes a models.json beside the config, overriding the
// built-in price table.
func writeModelsJSON(t *testing.T, content string) {
	t.Helper()
	path := filepath.Join(filepath.Dir(mustConfigPath(t)), "models.json")
	writeTestFile(t, path, content)
}

// TestCompactionOnByDefault locks the default: with no compaction section in
// the config, a history far over the model's window triggers one summary at
// the default threshold (75% of the window).
func TestCompactionOnByDefault(t *testing.T) {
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
	})
	if !a.cfg.Compaction.enabled() || a.cfg.Compaction.threshold() != DefaultCompactPercent {
		t.Fatalf("default compaction = %+v, want on at %d%%", a.cfg.Compaction, DefaultCompactPercent)
	}
	big := "BIGPROMPTSTART " + strings.Repeat("a", 10000) + " BIGPROMPTEND"
	sendPrompt(t, tt, big)
	waitTurnDone(t, tt, a, 2)
	if n := summaryRequests(fm); n != 0 {
		t.Fatalf("the first turn summarized %d times, want 0", n)
	}
	if got := a.model.getCompactor().Limit(); got != 1500 {
		t.Fatalf("compactor limit = %d, want 1500 (2000 window at 75%%)", got)
	}
	sendPrompt(t, tt, "follow up")
	waitTurnDone(t, tt, a, 4)
	if n := summaryRequests(fm); n != 1 {
		t.Fatalf("summarizer requests = %d, want exactly 1", n)
	}
	found := false
	for _, item := range savedTexts(t, a.cur.store.Path()) {
		if strings.Contains(item, "[Summary]") {
			found = true
		}
	}
	if !found {
		t.Fatal("default compaction wrote no summary to the transcript")
	}
}

// TestCompactionCanBeTurnedOff checks "enabled": false in the config keeps
// the automatic summary away even when the history is far over the window.
func TestCompactionCanBeTurnedOff(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	writeModelsJSON(t, `{"tiny":{"input":1,"output":1,"context_window":1000}}`)
	fm, baseURL := newFakeModel(t, modelTurn{text: "first answer"}, modelTurn{text: "second answer"})
	yes := true
	a, tt := appInProject(t, dir, baseURL, &yes, func(cfg *config) {
		cfg.Model = "tiny"
		cfg.Compaction = compactionConfig{Enabled: boolPtr(false)}
	})
	big := "BIGPROMPTSTART " + strings.Repeat("a", 10000) + " BIGPROMPTEND"
	sendPrompt(t, tt, big)
	waitTurnDone(t, tt, a, 2)
	if n := summaryRequests(fm); n != 0 {
		t.Fatalf("disabled compaction ran the summarizer %d times, want 0", n)
	}
	if fm.requests() != 1 {
		t.Fatalf("model requests = %d, want 1", fm.requests())
	}
	sendPrompt(t, tt, "follow up")
	waitTurnDone(t, tt, a, 4)
	if n := summaryRequests(fm); n != 0 {
		t.Fatalf("disabled compaction ran the summarizer %d times after a second turn, want 0", n)
	}
	for _, item := range savedTexts(t, a.cur.store.Path()) {
		if strings.Contains(item, "[Summary]") {
			t.Fatalf("disabled compaction wrote a summary to the transcript: %q", item)
		}
	}
}

// TestAutoCompactionTriggersOnceOverWindow runs the fallback summary through
// the real agent: a history over window-reserve is summarized once, the
// recent messages stay intact and the summary carries the seven sections.
func TestAutoCompactionTriggersOnceOverWindow(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	fm, baseURL := newFakeModel(t,
		modelTurn{text: "first answer"},
		modelTurn{text: testSummary},
		modelTurn{text: "second answer"},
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
	if n := summaryRequests(fm); n != 0 {
		t.Fatalf("the first turn summarized %d times, want 0", n)
	}
	before := a.cur.store.MetaCopy().LastContextTokens

	sendPrompt(t, tt, "second question")
	waitTurnDone(t, tt, a, 4)

	if n := summaryRequests(fm); n != 1 {
		t.Fatalf("summarizer requests = %d, want exactly 1", n)
	}
	if fm.requests() != 3 {
		t.Fatalf("model requests = %d, want 3 (answer, summary, answer)", fm.requests())
	}
	// The summary request carries the summarizer prompt and the excluded
	// older message, not the recent exchange.
	summaryBody := fm.bodyAt(1)
	if sys := systemTextOf(summaryBody); !strings.Contains(sys, "## Goal") || !strings.Contains(sys, "## Progress") || !strings.Contains(sys, "## Hard Facts") {
		t.Fatalf("summary request system prompt is not the seven-section prompt:\n%s", sys)
	}
	if users := strings.Join(userTextsOf(summaryBody), "\n"); !strings.Contains(users, "BIGPROMPTSTART") {
		t.Fatalf("summary request did not carry the old message:\n%s", users)
	}
	saved := savedTexts(t, a.cur.store.Path())
	if len(saved) == 0 || !strings.HasPrefix(saved[0], "assistant:[Summary]\n## Goal") {
		t.Fatalf("transcript does not start with the summary:\n%q", saved)
	}
	all := strings.Join(saved, "\n")
	for _, want := range []string{"## Goal", "## Progress", "## Next Steps", "first answer", "second answer"} {
		if !strings.Contains(all, want) {
			t.Errorf("transcript is missing %q:\n%s", want, all)
		}
	}
	// The summary points at the archive of the messages compaction dropped.
	if !strings.Contains(all, "<compaction_archives>") || !strings.Contains(all, "transcript.archive.jsonl") {
		t.Errorf("summary carries no archive pointer:\n%s", all)
	}
	if _, err := os.Stat(transcript.ArchivePath(a.cur.store.Dir())); err != nil {
		t.Errorf("archive file not written: %v", err)
	}
	if strings.Contains(all, "BIGPROMPTSTART") {
		t.Errorf("the summarized old message is still in the transcript:\n%s", all)
	}
	meta := readMeta(t, a.cur.store)
	if meta.LastContextTokens >= before {
		t.Errorf("context estimate did not fall: %d -> %d", before, meta.LastContextTokens)
	}
}

// TestCompactCommandWritesTranscript runs /compact with automatic compaction
// off: it summarizes now, writes the transcript, journals the event and says
// so in the chat.
func TestCompactCommandWritesTranscript(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	fm, baseURL := newFakeModel(t,
		modelTurn{text: "first answer"},
		modelTurn{text: testSummary},
	)
	yes := true
	a, tt := appInProject(t, dir, baseURL, &yes, nil)
	// The slash menu offers /compact.
	a.draft.Set("/comp")
	tt.Frame()
	offered := false
	for _, it := range a.slashMatches() {
		if it.Name == "/compact" {
			offered = true
		}
	}
	if !offered {
		t.Fatal("the slash menu does not offer /compact")
	}
	a.draft.Set("")
	tt.Frame()

	big := "BIGPROMPTSTART " + strings.Repeat("a", 10000) + " BIGPROMPTEND"
	sendPrompt(t, tt, big)
	waitTurnDone(t, tt, a, 2)
	before := a.cur.store.MetaCopy().LastContextTokens

	sendPrompt(t, tt, "/compact")
	waitTurnDone(t, tt, a, 4)
	// /compact finishes its model call in the background: wait for the
	// result notice to replace the pending one.
	waitReplyText(t, tt, a, "Compacted the history")

	if n := summaryRequests(fm); n != 1 {
		t.Fatalf("summarizer requests = %d, want 1", n)
	}
	saved := savedTexts(t, a.cur.store.Path())
	all := strings.Join(saved, "\n")
	if !strings.Contains(all, "[Summary]\n## Goal") || !strings.Contains(all, "## Next Steps") {
		t.Fatalf("transcript has no seven-section summary:\n%s", all)
	}
	meta := readMeta(t, a.cur.store)
	if meta.LastContextTokens >= before {
		t.Errorf("context estimate did not fall: %d -> %d", before, meta.LastContextTokens)
	}
	events, err := session.Events(a.cur.store.Dir())
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, ev := range events {
		if ev.Type == "compact" {
			found = true
		}
	}
	if !found {
		t.Fatalf("journal has no compact event: %+v", events)
	}
	if !tt.HasText("Compacted the history") {
		t.Fatalf("the chat did not report the compaction: %q", tt.Texts())
	}
}

// TestMeterCostMatchesPriceTable runs a turn with usage through the built-in
// price table: the meter line and the status meter show the exact cost.
func TestMeterCostMatchesPriceTable(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	fm, baseURL := newFakeModel(t, modelTurn{
		text:  "hello",
		usage: &modelUsage{prompt: 1000, completion: 500, cached: 200},
	})
	yes := true
	a, tt := appInProject(t, dir, baseURL, &yes, func(cfg *config) {
		cfg.Model = "gpt-4.1-mini"
	})
	sendAndWait(t, tt, a, "hi")
	if fm.requests() != 1 {
		t.Fatalf("requests = %d, want 1", fm.requests())
	}
	meta := readMeta(t, a.cur.store)
	if !meta.CostKnown {
		t.Fatal("cost is unknown for gpt-4.1-mini")
	}
	// 1000 input (200 cached) + 500 output on gpt-4.1-mini:
	// 800*0.40 + 200*0.10 + 500*1.60 = 320 + 20 + 800 = 1140 micro-dollars.
	if meta.CostMicros != 1140 {
		t.Fatalf("CostMicros = %d, want 1140", meta.CostMicros)
	}
	if math.Abs(meta.CostUSD-0.00114) > 1e-12 {
		t.Fatalf("CostUSD = %v, want 0.00114", meta.CostUSD)
	}
	saved := savedTexts(t, a.cur.store.Path())
	last := saved[len(saved)-1]
	if !strings.HasPrefix(last, "user:[harness] ") {
		t.Fatalf("last transcript item is not the meter line: %q", last)
	}
	line := strings.TrimPrefix(last, "user:")
	if !meterLineRE.MatchString(line) {
		t.Fatalf("meter line does not match its shape: %q", line)
	}
	for _, want := range []string{"context 1,000 tokens", "total in 1,000 (cached 200) out 500", "| $0.0011 |"} {
		if !strings.Contains(line, want) {
			t.Errorf("meter line is missing %q: %q", want, line)
		}
	}
	turns := a.turns.Peek()
	meter := a.meterText(turns[len(turns)-1])
	for _, want := range []string{"context 0%", "1.5K tokens", "$0.0011"} {
		if !strings.Contains(meter, want) {
			t.Errorf("status meter is missing %q: %q", want, meter)
		}
	}
}

// TestPreBashHookRefusesCommand runs a tool call through a failing pre_bash
// hook: the command does not run and the hook's stderr reaches the model.
func TestPreBashHookRefusesCommand(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	args, _ := json.Marshal(map[string]string{"command": "echo ran > marker.txt"})
	fm, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call-1", name: "bash", args: string(args)}},
		modelTurn{text: "stopped"},
	)
	yes := true
	a, tt := appInProject(t, dir, baseURL, &yes, func(cfg *config) {
		cfg.Hooks.PreBash = hookScript(t,
			"printf 'no rm allowed\\n' >&2; exit 1",
			"[Console]::Error.WriteLine('no rm allowed'); exit 1")
	})
	sendAndWait(t, tt, a, "run it")
	if _, err := os.Stat(filepath.Join(dir, "marker.txt")); err == nil {
		t.Fatal("the refused command still ran and wrote marker.txt")
	}
	joined := strings.Join(fm.lastToolResults(), "\n")
	if !strings.Contains(joined, "refused by the pre_bash hook") || !strings.Contains(joined, "no rm allowed") {
		t.Fatalf("tool result = %q, want the refusal with the hook stderr", joined)
	}
}

// TestPostHooksBestEffort runs pre_bash, post_bash and post_turn around a bash
// call: the hooks see their environment, and failing post hooks never stop the
// turn.
func TestPostHooksBestEffort(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	args, _ := json.Marshal(map[string]string{"command": "echo hi"})
	fm, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call-1", name: "bash", args: string(args)}},
		modelTurn{text: "all done"},
	)
	yes := true
	a, tt := appInProject(t, dir, baseURL, &yes, func(cfg *config) {
		cfg.Hooks.PreBash = hookScript(t,
			`printf '%s' "$YY_BASH_COMMAND" > pre.txt; exit 0`,
			`Set-Content -Path pre.txt -Value $env:YY_BASH_COMMAND; exit 0`)
		cfg.Hooks.PostBash = hookScript(t,
			`printf '%s' "$YY_BASH_EXIT" > post_bash.txt; exit 3`,
			`Set-Content -Path post_bash.txt -Value $env:YY_BASH_EXIT; exit 3`)
		cfg.Hooks.PostTurn = hookScript(t,
			`printf 'turn=%s' "$YY_TURN" > post_turn.txt; exit 4`,
			`Set-Content -Path post_turn.txt -Value ("turn=" + $env:YY_TURN); exit 4`)
	})
	sendAndWait(t, tt, a, "say hi")
	joined := strings.Join(fm.lastToolResults(), "\n")
	if !strings.Contains(joined, "hi") || !strings.Contains(joined, "[exit 0]") {
		t.Fatalf("tool result = %q, want the command output", joined)
	}
	if !tt.HasText("all done") {
		t.Fatalf("the turn did not finish after failing post hooks: %q", tt.Texts())
	}
	read := func(name string) string {
		t.Helper()
		raw, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatalf("hook did not write %s: %v", name, err)
		}
		return strings.TrimSpace(string(raw))
	}
	if got := read("pre.txt"); got != "echo hi" {
		t.Errorf("pre_bash saw YY_BASH_COMMAND=%q, want %q", got, "echo hi")
	}
	if got := read("post_bash.txt"); got != "0" {
		t.Errorf("post_bash saw YY_BASH_EXIT=%q, want 0", got)
	}
	if got := read("post_turn.txt"); got != "turn=1" {
		t.Errorf("post_turn saw YY_TURN=%q, want turn=1", got)
	}
}

// TestToolOutputMaxCharsConfig bounds a long shell result with the configured
// tool_output_max_chars instead of the default.
func TestToolOutputMaxCharsConfig(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	args, _ := json.Marshal(map[string]string{
		"command": `i=0; while [ $i -lt 60 ]; do printf 'abcdefghij'; i=$((i+1)); done`,
	})
	fm, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call-1", name: "bash", args: string(args)}},
		modelTurn{text: "done"},
	)
	yes := true
	a, tt := appInProject(t, dir, baseURL, &yes, func(cfg *config) {
		cfg.ToolOutputMaxChars = intPtr(120)
	})
	sendAndWait(t, tt, a, "print a lot")
	joined := strings.Join(fm.lastToolResults(), "\n")
	if !strings.Contains(joined, "characters omitted") {
		t.Fatalf("long output was not truncated: %q", joined)
	}
	// The capped view is at most the 300-character budget; the trailing line
	// naming the saved full output is added on top of it.
	view := joined
	if i := strings.Index(view, "\n[full output saved to "); i >= 0 {
		view = view[:i]
	}
	if n := len([]rune(view)); n > 300 {
		t.Fatalf("tool result is %d characters, want the configured 120 cap: %q", n, joined)
	}
}

// TestHooksOnlyFromUserConfig locks that hooks come from the user's own
// hooks.json alone: a project folder cannot add or replace one, and hooks
// still sitting in an older config.json are moved into hooks.json once.
func TestHooksOnlyFromUserConfig(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, ".yy", "config.json"), `{"hooks":{"pre_bash":"exit 1"}}`)
	writeTestFile(t, filepath.Join(dir, "yy", "config.json"), `{"hooks":{"pre_bash":"exit 1"}}`)
	writeTestFile(t, filepath.Join(dir, ".yy", "hooks.json"), `{"pre_bash":"exit 1"}`)
	if cfg := loadConfig(); !cfg.Hooks.Empty() {
		t.Fatalf("project files added hooks: %+v", cfg.Hooks)
	}
	hooksPath, err := yyhome.Path(hooks.FileName)
	if err != nil {
		t.Fatal(err)
	}
	if err := hooks.Save(hooks.Config{PreBash: "echo no"}); err != nil {
		t.Fatalf("hooks.Save: %v", err)
	}
	cfg := loadConfig()
	if cfg.Hooks.PreBash != "echo no" {
		t.Fatalf("user hooks.json = %+v, want pre_bash from the user's hooks file", cfg.Hooks)
	}
	// Legacy hooks in the user's config.json move to hooks.json and disappear
	// from config.json on the next read.
	if err := os.Remove(hooksPath); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(hooksPath + ".sig"); err != nil {
		t.Fatal(err)
	}
	writeSignedConfig(t, mustConfigPath(t), `{"hooks":{"pre_bash":"echo legacy"}}`)
	cfg = loadConfig()
	if cfg.Hooks.PreBash != "echo legacy" {
		t.Fatalf("legacy hooks were not moved over: %+v", cfg.Hooks)
	}
	raw, err := os.ReadFile(hooksPath)
	if err != nil || !strings.Contains(string(raw), "echo legacy") {
		t.Fatalf("hooks.json = %s (err %v), want the legacy hook", raw, err)
	}
	raw, _ = os.ReadFile(mustConfigPath(t))
	if strings.Contains(string(raw), "hooks") || strings.Contains(string(raw), "echo legacy") {
		t.Fatalf("config.json still carries hooks: %s", raw)
	}
}

// TestExtensionsDefaultSnapshot locks the default build: with every extension
// off, the tools and the system prompt are exactly the P3 ones.
func TestExtensionsDefaultSnapshot(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	fm, baseURL := newFakeModel(t, modelTurn{text: "ok"})
	yes := true
	a, tt := appInProject(t, dir, baseURL, &yes, nil)
	sendAndWait(t, tt, a, "hello")
	body := fm.bodyAt(0)
	got := toolNamesOf(body)
	if strings.Join(got, ",") != strings.Join(toolsurface.DefaultNames(), ",") {
		t.Fatalf("tools = %v, want exactly %v", got, toolsurface.DefaultNames())
	}
	wantPrompt := prompt.DefaultInstructions(a.surfaceOptions(), a.cur.store.Path())
	if sh, err := a.shell(); err == nil {
		if note := prompt.ShellNote(sh.Name); note != "" {
			wantPrompt += "\n\n" + note
		}
	}
	if sys := systemTextOf(body); sys != wantPrompt {
		t.Fatalf("system prompt changed from the default:\n--- got ---\n%s\n--- want ---\n%s", sys, wantPrompt)
	}
	if users := userTextsOf(body); len(users) != 1 {
		t.Fatalf("user messages = %d, want just the first prompt", len(users))
	}
}

// TestExtensionsSwitchOn checks each optional extension brings its tools and
// instructions when switched on.
func TestExtensionsSwitchOn(t *testing.T) {
	cases := []struct {
		name       string
		enable     func(*extensionConfig)
		wantTools  []string
		wantPrompt string
	}{
		{
			name:       "todo",
			enable:     func(e *extensionConfig) { e.Todo = boolPtr(true) },
			wantTools:  []string{"todos_add", "todos_complete", "todos_get_all"},
			wantPrompt: "## Todo Items",
		},
		{
			name:       "plan",
			enable:     func(e *extensionConfig) { e.Plan = boolPtr(true) },
			wantTools:  []string{"mode_get", "mode_set"},
			wantPrompt: "## Agent Mode",
		},
		{
			name:       "file_memory",
			enable:     func(e *extensionConfig) { e.FileMemory = boolPtr(true) },
			wantTools:  []string{"file_memory_read", "file_memory_write"},
			wantPrompt: "## File Based Memory",
		},
		{
			name:       "otel",
			enable:     func(e *extensionConfig) { e.OTel = boolPtr(true) },
			wantTools:  nil,
			wantPrompt: "",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			isolateProfile(t)
			dir := t.TempDir()
			fm, baseURL := newFakeModel(t, modelTurn{text: "ok"})
			yes := true
			a, tt := appInProject(t, dir, baseURL, &yes, func(cfg *config) {
				tc.enable(&cfg.Extensions)
			})
			t.Cleanup(func() {
				a.model.mu.Lock()
				a.model.closeResources()
				a.model.mu.Unlock()
			})
			sendAndWait(t, tt, a, "hello")
			body := fm.bodyAt(0)
			names := toolNamesOf(body)
			for _, want := range tc.wantTools {
				if !hasString(names, want) {
					t.Errorf("tools = %v, missing %s", names, want)
				}
			}
			sys := systemTextOf(body)
			if tc.wantPrompt != "" && !strings.Contains(sys, tc.wantPrompt) {
				t.Errorf("system prompt is missing %q:\n%s", tc.wantPrompt, sys)
			}
			if tc.wantTools == nil && !strings.Contains(sys, "editable context is ") {
				t.Errorf("system prompt lost the default instructions:\n%s", sys)
			}
		})
	}
}

// TestLLMClassifierFailClosed runs the approval classifier through the agent:
// a dangerous command the mode would ask about is auto-approved when the
// classifier says "allow", and falls back to the dialog when it does not.
func TestLLMClassifierFailClosed(t *testing.T) {
	t.Run("allow auto-approves without the dialog", func(t *testing.T) {
		isolateProfile(t)
		dir := t.TempDir()
		args, _ := json.Marshal(map[string]string{"command": "git reset --hard"})
		fm, baseURL := newFakeModel(t,
			modelTurn{call: &modelCall{id: "call-1", name: "bash", args: string(args)}},
			modelTurn{text: "allow"},
			modelTurn{text: "all done"},
		)
		yes := true
		a, tt := appInProject(t, dir, baseURL, &yes, func(cfg *config) {
			cfg.Extensions.LLMClassifier = boolPtr(true)
		})
		sendAndWait(t, tt, a, "reset the repo")
		if fm.requests() != 3 {
			t.Fatalf("requests = %d, want 3 (call, classify, answer)", fm.requests())
		}
		classify := fm.bodyAt(1)
		if sys := systemTextOf(classify); !strings.Contains(sys, "allow") || !strings.Contains(sys, "deny") {
			t.Fatalf("classifier system prompt is missing:\n%s", sys)
		}
		if users := strings.Join(userTextsOf(classify), "\n"); !strings.Contains(users, "git reset --hard") {
			t.Fatalf("classifier request did not carry the command:\n%s", users)
		}
		if len(fm.lastToolResults()) == 0 {
			t.Fatal("the auto-approved tool did not run and return a result")
		}
	})
	t.Run("non-allow answer falls back to the dialog", func(t *testing.T) {
		isolateProfile(t)
		dir := t.TempDir()
		args, _ := json.Marshal(map[string]string{"command": "git reset --hard"})
		fm, baseURL := newFakeModel(t,
			modelTurn{call: &modelCall{id: "call-1", name: "bash", args: string(args)}},
			modelTurn{text: "maybe"},
			modelTurn{text: "denied answer"},
		)
		yes := true
		a, tt := appInProject(t, dir, baseURL, &yes, func(cfg *config) {
			cfg.Extensions.LLMClassifier = boolPtr(true)
		})
		sendPrompt(t, tt, "reset the repo")
		waitDialog(t, tt, a)
		if err := tt.Click("Deny"); err != nil {
			t.Fatal(err)
		}
		deadline := time.Now().Add(10 * time.Second)
		for time.Now().Before(deadline) {
			tt.Frame()
			if turns := a.turns.Peek(); len(turns) >= 2 && turns[1].done.Peek() {
				break
			}
			time.Sleep(10 * time.Millisecond)
		}
		joined := strings.Join(fm.lastToolResults(), "\n")
		if !strings.Contains(joined, "denied") {
			t.Fatalf("tool result = %q, want the user's denial", joined)
		}
	})
}

// TestCompactDoesNotBlockTheWindow checks sending /compact returns to the
// window at once while its summary call is still streaming: the call ran on
// the window's thread and froze yy until the model answered. The pending
// notice shows while the call waits, a second /compact is refused without
// reaching the model, the window keeps drawing, the transcript is not
// replaced before the answer, and the result replaces the pending notice.
func TestCompactDoesNotBlockTheWindow(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	gate := make(chan struct{})
	var gateOnce sync.Once
	releaseGate := func() { gateOnce.Do(func() { close(gate) }) }
	// Release the gated model call even when the test fails early, so the
	// test server can close its open request.
	defer releaseGate()
	fm, baseURL := newFakeModel(t,
		modelTurn{text: "first answer"},
		modelTurn{text: testSummary, gate: gate},
	)
	yes := true
	a, tt := appInProject(t, dir, baseURL, &yes, nil)
	big := "BIGPROMPTSTART " + strings.Repeat("a", 10000) + " BIGPROMPTEND"
	sendPrompt(t, tt, big)
	waitTurnDone(t, tt, a, 2)
	before := a.cur.store.MetaCopy().LastContextTokens
	turnsBefore := len(a.turns.Peek())
	a.draft.Set("/compact")
	done := make(chan struct{})
	go func() {
		a.send()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		releaseGate()
		<-done
		t.Fatal("sending /compact blocked the window while the model call was pending")
	}
	tt.Frame()
	if got := len(a.turns.Peek()); got != turnsBefore+2 {
		t.Fatalf("turns after /compact = %d, want the pending exchange (%d)", got, turnsBefore+2)
	}
	pending := a.turns.Peek()[turnsBefore+1]
	if !strings.Contains(pending.text.Peek(), "Compacting the context") {
		t.Fatalf("pending notice = %q, want the compacting notice", pending.text.Peek())
	}
	// A second /compact while the first is pending is refused at once.
	a.draft.Set("/compact")
	a.send()
	tt.Frame()
	if got := lastReplyText(a); !strings.Contains(got, "running already") {
		t.Fatalf("second /compact notice = %q", got)
	}
	if fm.requests() != 2 {
		t.Fatalf("model requests while pending = %d, want 2 (turn + one summary)", fm.requests())
	}
	if !tt.HasText("running already") {
		t.Fatalf("the window did not draw the refusal: %q", tt.Texts())
	}
	if saved := strings.Join(savedTexts(t, a.cur.store.Path()), "\n"); strings.Contains(saved, "[Summary]") {
		t.Fatalf("the transcript was compacted before the model answered:\n%s", saved)
	}
	// A held-back message keeps both its draft and its folded long paste:
	// taking the paste before the guard dropped it from the composer.
	folded := longPaste("keep folded ")
	if !a.foldPaste(folded) {
		t.Fatal("test paste did not fold")
	}
	a.draft.Set("keep draft")
	a.send()
	if got := a.draft.Peek(); got != "keep draft" {
		t.Fatalf("held-back send changed the draft to %q", got)
	}
	kept := false
	for _, at := range a.atts.Peek() {
		if at.isText() && at.text == folded {
			kept = true
		}
	}
	if !kept {
		t.Fatalf("held-back send lost the folded paste: %d attachments", len(a.atts.Peek()))
	}
	a.draft.Set("")
	a.atts.Set(nil)
	releaseGate()
	waitTurnText(t, tt, pending, "Compacted the history")
	if a.cur.compactPending.Load() {
		t.Fatal("the compact pending guard stayed set after the compaction finished")
	}
	saved := strings.Join(savedTexts(t, a.cur.store.Path()), "\n")
	if !strings.Contains(saved, "[Summary]\n## Goal") || !strings.Contains(saved, "## Next Steps") {
		t.Fatalf("transcript has no seven-section summary:\n%s", saved)
	}
	if meta := readMeta(t, a.cur.store); meta.LastContextTokens >= before {
		t.Errorf("context estimate did not fall: %d -> %d", before, meta.LastContextTokens)
	}
}

// TestCompactTimeoutReleasesGuard checks a summary call that never answers is
// stopped at the timeout: the notice says so, the transcript is left as it
// was and the pending guard is released so a later /compact runs again.
func TestCompactTimeoutReleasesGuard(t *testing.T) {
	isolateProfile(t)
	dir := t.TempDir()
	gate := make(chan struct{})
	defer close(gate)
	fm, baseURL := newFakeModel(t,
		modelTurn{text: "first answer"},
		modelTurn{text: testSummary, gate: gate},
	)
	yes := true
	a, tt := appInProject(t, dir, baseURL, &yes, nil)
	old := compactTimeout
	compactTimeout = 150 * time.Millisecond
	defer func() { compactTimeout = old }()
	big := "BIGPROMPTSTART " + strings.Repeat("a", 10000) + " BIGPROMPTEND"
	sendPrompt(t, tt, big)
	waitTurnDone(t, tt, a, 2)
	turnsBefore := len(a.turns.Peek())
	a.draft.Set("/compact")
	a.send()
	tt.Frame()
	pending := a.turns.Peek()[turnsBefore+1]
	waitTurnText(t, tt, pending, "timed out")
	if a.cur.compactPending.Load() {
		t.Fatal("the compact pending guard stayed set after the timeout")
	}
	if saved := strings.Join(savedTexts(t, a.cur.store.Path()), "\n"); strings.Contains(saved, "[Summary]") {
		t.Fatalf("a timed-out /compact replaced the transcript:\n%s", saved)
	}
	if fm.requests() != 2 {
		t.Fatalf("model requests = %d, want the turn and one timed-out summary", fm.requests())
	}
}
