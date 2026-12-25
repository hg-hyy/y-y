package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"

	"yy/internal/approval"
	"yy/internal/prompt"
	"yy/internal/seal"
	"yy/internal/transcript"
)

// isolateHome points the home and config folders at temp dirs, so a test
// never reads or writes the real ones.
func isolateHome(t *testing.T) (home, appdata string) {
	t.Helper()
	home = t.TempDir()
	appdata = t.TempDir()
	t.Setenv("USERPROFILE", home)
	t.Setenv("HOME", home)
	t.Setenv("APPDATA", appdata)
	t.Setenv("XDG_CONFIG_HOME", appdata)
	return home, appdata
}

// sendPrompt focuses the composer, types text and clicks Send, without
// waiting for the turn.
func sendPrompt(t *testing.T, tt *ui.Tester, text string) {
	t.Helper()
	if err := tt.Focus("Ask a follow up"); err != nil {
		t.Fatal(err)
	}
	tt.Type(text)
	if err := tt.Click("Send"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
}

// waitTrustDialog frames the window until the trust dialog is open.
func waitTrustDialog(t *testing.T, tt *ui.Tester, a *app) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		if a.trustOpen.Peek() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("the trust dialog did not open: %q", tt.Texts())
}

func writeTestFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

// writeSignedConfig writes config.json and its signature, the way yy writes
// it, for a test that starts from a config file on disk.
func writeSignedConfig(t *testing.T, path, content string) {
	t.Helper()
	writeTestFile(t, path, content)
	if err := seal.SignFile(path, []byte(content)); err != nil {
		t.Fatalf("sign %s: %v", path, err)
	}
}

func mustConfigPath(t *testing.T) string {
	t.Helper()
	path, err := configPath()
	if err != nil {
		t.Fatal(err)
	}
	return path
}

// savedTexts reads transcript.json and returns each item as "role:text".
func savedTexts(t *testing.T, path string) []string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Items []struct {
			Role     string `json:"role"`
			Contents []struct {
				Text string `json:"text"`
			} `json:"contents"`
		} `json:"items"`
	}
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatalf("transcript.json is not valid JSON: %v\n%s", err, raw)
	}
	out := make([]string, 0, len(file.Items))
	for _, it := range file.Items {
		var sb strings.Builder
		for _, c := range it.Contents {
			sb.WriteString(c.Text)
		}
		out = append(out, it.Role+":"+sb.String())
	}
	return out
}

func readMeta(t *testing.T, store *transcript.Store) transcript.Meta {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(store.Dir(), "meta.json"))
	if err != nil {
		t.Fatal(err)
	}
	var m transcript.Meta
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("meta.json: %v\n%s", err, raw)
	}
	return m
}

var meterLineRE = regexp.MustCompile(`^\[harness\] turn \d+ \| context [\d,]+ tokens \| total in [\d,]+ \(cached [\d,]+\) out [\d,]+( \| \$[0-9.]+)? \| [0-9.]+ min elapsed$`)

// TestInstructionsSwitch locks the prompts the app sends: the default one
// names the transcript and stays within its budget, and unsafe switches to
// the short red-line prompt.
func TestInstructionsSwitch(t *testing.T) {
	isolateHome(t)
	a := newTestApp(t, config{BaseURL: "http://127.0.0.1:1/v1", APIKey: "test", Model: "m", Theme: "dark", Approval: "auto"})
	path := `C:\tmp\sessions\s1\transcript.json`
	normal := a.instructions(path)
	// The 1,700 budget covers the default prompt; the shell rules are a
	// separate block appended for PowerShell sessions (prompt.ShellNote), so
	// they are trimmed before measuring, the same way the golden fingerprint
	// leaves them out.
	base := normal
	if sh, err := a.shell(); err == nil {
		if note := prompt.ShellNote(sh.Name); note != "" {
			base = strings.TrimSuffix(normal, "\n\n"+note)
		}
	}
	if n := utf8.RuneCountInString(base); n > 1700 {
		t.Fatalf("default instructions are %d characters, over 1700", n)
	}
	if !strings.Contains(normal, "editable context is "+path) || !strings.Contains(normal, "fetch_url") {
		t.Fatalf("default instructions:\n%s", normal)
	}
	a.setUnsafe(true)
	unsafe := a.instructions(path)
	if n := utf8.RuneCountInString(unsafe); n > 500 {
		t.Fatalf("unsafe instructions are %d characters, over 500", n)
	}
	if !strings.Contains(unsafe, "UNSAFE") || !strings.Contains(unsafe, path) || strings.Contains(unsafe, "fetch_url") {
		t.Fatalf("unsafe instructions:\n%s", unsafe)
	}
}

// TestTrustPromptAndContextBlock runs the first message of a folder through
// the real agent: the trust question comes first, and the answer decides
// whether the folder's AGENTS.md and skills are in the <context> block.
func TestTrustPromptAndContextBlock(t *testing.T) {
	t.Run("trust folder adds AGENTS.md and skills", func(t *testing.T) {
		isolateHome(t)
		dir := t.TempDir()
		writeTestFile(t, filepath.Join(dir, "AGENTS.md"), "Project rules: always answer in verse.\n")
		writeTestFile(t, filepath.Join(dir, ".agents", "skills", "deploy", "SKILL.md"),
			"---\nname: deploy\ndescription: Deploy the app.\n---\nSteps.\n")
		fm, baseURL := newFakeModel(t, modelTurn{text: "all done"})
		a, tt := projectAppWith(t, dir, baseURL, nil)

		sendPrompt(t, tt, "hello")
		waitTrustDialog(t, tt, a)
		if !tt.HasText("Trust this folder?") || !tt.HasText(dir) {
			t.Fatalf("trust dialog text: %q", tt.Texts())
		}
		if fm.requests() != 0 {
			t.Fatalf("the model was called %d times before the trust answer", fm.requests())
		}
		if err := tt.Click("Trust folder"); err != nil {
			t.Fatal(err)
		}
		waitTurnDone(t, tt, a, 2)

		body := fm.bodyAt(0)
		users := userTextsOf(body)
		if len(users) != 1 || !strings.HasPrefix(users[0], "<context>\n<environment>\n") {
			t.Fatalf("first user message has no context block: %v", users)
		}
		first := users[0]
		for _, want := range []string{
			`<project_instructions path="` + filepath.Join(dir, "AGENTS.md") + `">`,
			"Project rules: always answer in verse.",
			"- deploy: Deploy the app. (",
			"</context>\n\nhello",
		} {
			if !strings.Contains(first, want) {
				t.Errorf("first user message is missing %q:\n%s", want, first)
			}
		}
		if strings.Contains(first, "<user_instructions") {
			t.Errorf("a user AGENTS.md appeared though none exists:\n%s", first)
		}
		system := systemTextOf(body)
		if !strings.Contains(system, "editable context is ") {
			t.Errorf("system prompt is not the default one:\n%s", system)
		}
		if !strings.Contains(system, a.cur.store.Path()) {
			t.Errorf("system prompt does not name the transcript path %q:\n%s", a.cur.store.Path(), system)
		}
		raw, err := os.ReadFile(mustConfigPath(t))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(raw), `"trusted": true`) {
			t.Errorf("config does not keep trusted=true:\n%s", raw)
		}
	})

	t.Run("untrusted folder skips project files and skills", func(t *testing.T) {
		isolateHome(t)
		dir := t.TempDir()
		writeTestFile(t, filepath.Join(dir, "AGENTS.md"), "Project rules: always answer in verse.\n")
		writeTestFile(t, filepath.Join(dir, ".agents", "skills", "deploy", "SKILL.md"),
			"---\nname: deploy\ndescription: Deploy the app.\n---\nSteps.\n")
		fm, baseURL := newFakeModel(t, modelTurn{text: "first"}, modelTurn{text: "second"})
		no := false
		a, tt := projectAppWith(t, dir, baseURL, &no)

		sendPrompt(t, tt, "hello")
		waitTurnDone(t, tt, a, 2)
		first := userTextsOf(fm.bodyAt(0))[0]
		if !strings.HasPrefix(first, "<context>\n<environment>\n") {
			t.Fatalf("first message has no context block:\n%s", first)
		}
		if !strings.Contains(first, "cwd: "+dir+"\n") {
			t.Errorf("environment does not name the folder:\n%s", first)
		}
		for _, unwanted := range []string{"<project_instructions", "Project rules", "<skills>", "deploy"} {
			if strings.Contains(first, unwanted) {
				t.Errorf("untrusted first message contains %q:\n%s", unwanted, first)
			}
		}

		// Later messages carry no context block.
		sendPrompt(t, tt, "follow up")
		waitTurnDone(t, tt, a, 4)
		users := userTextsOf(fm.bodyAt(1))
		if last := users[len(users)-1]; last != "follow up" {
			t.Fatalf("second user message = %q, want the plain text", last)
		}
	})

	t.Run("don't trust persists the answer", func(t *testing.T) {
		isolateHome(t)
		dir := t.TempDir()
		writeTestFile(t, filepath.Join(dir, "AGENTS.md"), "Project rules: always answer in verse.\n")
		fm, baseURL := newFakeModel(t, modelTurn{text: "ok"}, modelTurn{text: "again"})
		a, tt := projectAppWith(t, dir, baseURL, nil)

		sendPrompt(t, tt, "hello")
		waitTrustDialog(t, tt, a)
		if err := tt.Click("Don't trust"); err != nil {
			t.Fatal(err)
		}
		waitTurnDone(t, tt, a, 2)
		if first := userTextsOf(fm.bodyAt(0))[0]; strings.Contains(first, "Project rules") {
			t.Fatalf("untrusted folder leaked its AGENTS.md:\n%s", first)
		}
		if p := a.projectByID(a.cur.proj); p == nil || !p.trustAsked || p.trusted {
			t.Fatalf("project trust state = %+v, want asked and untrusted", p)
		}
		raw, err := os.ReadFile(mustConfigPath(t))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(raw), `"trusted": false`) {
			t.Errorf("config does not keep trusted=false:\n%s", raw)
		}

		// The answer is kept: a new chat in the folder asks nothing.
		a.newChat()
		tt.Frame()
		sendPrompt(t, tt, "again")
		waitTurnDone(t, tt, a, 2)
		if a.trustOpen.Peek() {
			t.Fatal("the trust question was asked again after it was answered")
		}
	})

	t.Run("plain chat carries only the environment", func(t *testing.T) {
		home, _ := isolateHome(t)
		fm, baseURL := newFakeModel(t, modelTurn{text: "ok"})
		a := newTestApp(t, config{BaseURL: baseURL, APIKey: "test", Model: "m", Theme: "dark", Approval: "auto"})
		tt := ui.NewTester(a.view, 1120, 760)
		defer tt.Close()
		tt.Frame()

		sendPrompt(t, tt, "hello")
		waitTurnDone(t, tt, a, 2)
		first := userTextsOf(fm.bodyAt(0))[0]
		if !strings.HasPrefix(first, "<context>\n<environment>\n") {
			t.Fatalf("first message has no context block:\n%s", first)
		}
		if wantCwd := a.workDir(a.cur); !strings.Contains(first, "cwd: "+wantCwd+"\n") {
			t.Errorf("environment cwd is not the chat's own folder %q:\n%s", wantCwd, first)
		}
		if dir := a.workDir(a.cur); !strings.HasPrefix(dir, filepath.Join(home, ".yy", "workspaces")+string(filepath.Separator)) {
			t.Errorf("plain chat works in %q, want a folder under .yy/workspaces", dir)
		}
		if !strings.HasSuffix(first, "</context>\n\nhello") {
			t.Errorf("context block does not end before the message:\n%q", first)
		}
		for _, unwanted := range []string{"<user_instructions", "<project_instructions", "<skills>", "<mcp>"} {
			if strings.Contains(first, unwanted) {
				t.Errorf("plain chat context contains %q:\n%s", unwanted, first)
			}
		}
	})
}

// TestUnsafePromptFlow checks unsafe mode sends the short prompt, attaches no
// context block, and still appends the meter line.
func TestUnsafePromptFlow(t *testing.T) {
	isolateHome(t)
	fm, baseURL := newFakeModel(t, modelTurn{text: "ok"})
	a := newTestApp(t, config{BaseURL: baseURL, APIKey: "test", Model: "m", Theme: "dark", Approval: "auto"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()

	sendPrompt(t, tt, "/unsafe on")
	tt.Frame()
	if a.mode() != approval.Unsafe {
		t.Fatalf("mode = %v, want unsafe", a.mode())
	}
	if fm.requests() != 0 {
		t.Fatalf("the command reached the model %d times", fm.requests())
	}
	sendPrompt(t, tt, "hello")
	waitTurnDone(t, tt, a, 4)

	body := fm.bodyAt(0)
	system := systemTextOf(body)
	if !strings.Contains(system, "UNSAFE") || strings.Contains(system, "editable context is ") {
		t.Fatalf("system prompt is not the unsafe one:\n%s", system)
	}
	if !strings.Contains(system, a.cur.store.Path()) {
		t.Fatalf("unsafe prompt does not name the transcript path %q:\n%s", a.cur.store.Path(), system)
	}
	if users := userTextsOf(body); len(users) != 1 || users[0] != "hello" {
		t.Fatalf("unsafe first message = %v, want the plain text with no context block", users)
	}
	saved := savedTexts(t, a.cur.store.Path())
	if len(saved) != 3 || !strings.HasPrefix(saved[2], "user:[harness] turn 1 | ") {
		t.Fatalf("saved transcript = %v", saved)
	}
}

// TestTranscriptEditEndToEnd checks the transcript the model owns: after a
// turn it holds the exchange and the meter line, and an edited transcript.json
// is what the next request sends, with the new message after it.
func TestTranscriptEditEndToEnd(t *testing.T) {
	isolateHome(t)
	dir := t.TempDir()
	fm, baseURL := newFakeModel(t,
		modelTurn{text: "first answer", usage: &modelUsage{prompt: 120, completion: 30, cached: 40}},
		modelTurn{text: "second answer"},
	)
	trusted := true
	a, tt := projectAppWith(t, dir, baseURL, &trusted)
	sendPrompt(t, tt, "first question")
	waitTurnDone(t, tt, a, 2)

	store := a.cur.store
	if store == nil {
		t.Fatal("the chat has no transcript store")
	}
	saved := savedTexts(t, store.Path())
	if len(saved) != 3 {
		t.Fatalf("saved %d items, want user, answer and meter: %v", len(saved), saved)
	}
	if !strings.Contains(saved[0], "first question") || saved[1] != "assistant:first answer" {
		t.Fatalf("saved = %v", saved)
	}
	meter := strings.TrimPrefix(saved[2], "user:")
	if !meterLineRE.MatchString(meter) {
		t.Fatalf("meter line = %q", meter)
	}
	if !strings.HasPrefix(meter, "[harness] turn 1 | context 120 tokens | total in 120 (cached 40) out 30 | ") {
		t.Fatalf("meter line = %q, want the reported usage", meter)
	}
	meta := readMeta(t, store)
	if meta.Turn != 1 || meta.ModelCalls != 1 || meta.InputTokens != 120 || meta.CachedTokens != 40 ||
		meta.OutputTokens != 30 || meta.LastContextTokens != 120 {
		t.Fatalf("meta = %+v", meta)
	}

	// The model edits its transcript: one short question replaces the history.
	edit := `{"items": [{"role":"user","contents":[{"type":"text","text":"edited question"}]}]}`
	if err := os.WriteFile(store.Path(), []byte(edit), 0o600); err != nil {
		t.Fatal(err)
	}
	sendPrompt(t, tt, "second question")
	waitTurnDone(t, tt, a, 4)

	if n := fm.requests(); n != 2 {
		t.Fatalf("requests = %d, want 2", n)
	}
	users := userTextsOf(fm.bodyAt(1))
	wantUsers := []string{
		"edited question",
		"second question",
		"[harness] loaded your edited transcript.json (3 -> 1 items).",
	}
	if strings.Join(users, "|") != strings.Join(wantUsers, "|") {
		t.Fatalf("second request user texts = %v, want %v", users, wantUsers)
	}
	after := savedTexts(t, store.Path())
	wantAfter := []string{
		"user:edited question",
		"user:second question",
		"user:[harness] loaded your edited transcript.json (3 -> 1 items).",
		"assistant:second answer",
	}
	if len(after) != 5 || strings.Join(after[:4], "|") != strings.Join(wantAfter, "|") ||
		!strings.HasPrefix(after[4], "user:[harness] turn 2 | ") {
		t.Fatalf("saved after edit = %v", after)
	}
	if meta := readMeta(t, store); meta.TranscriptEdits != 1 || meta.TranscriptEditPending {
		t.Fatalf("meta after edit = %+v", meta)
	}
}

// TestTranscriptBadEditFallsBackWithNote checks an unreadable transcript.json
// is ignored, noted in the conversation, and replaced by the next save.
func TestTranscriptBadEditFallsBackWithNote(t *testing.T) {
	isolateHome(t)
	dir := t.TempDir()
	fm, baseURL := newFakeModel(t,
		modelTurn{text: "first answer"},
		modelTurn{text: "second answer"},
	)
	trusted := true
	a, tt := projectAppWith(t, dir, baseURL, &trusted)
	sendPrompt(t, tt, "first question")
	waitTurnDone(t, tt, a, 2)
	store := a.cur.store
	if err := os.WriteFile(store.Path(), []byte("not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	sendPrompt(t, tt, "second question")
	waitTurnDone(t, tt, a, 4)

	users := userTextsOf(fm.bodyAt(1))
	if len(users) != 4 {
		t.Fatalf("second request user texts = %v", users)
	}
	if !strings.Contains(users[0], "first question") || users[2] != "second question" {
		t.Fatalf("the previous transcript was not kept: %v", users)
	}
	if !strings.Contains(users[3], "transcript.json was edited but could not be loaded") ||
		!strings.Contains(users[3], "previous transcript is used") {
		t.Fatalf("no fallback note: %q", users[3])
	}
	raw, err := os.ReadFile(store.Path())
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "not json") {
		t.Fatalf("the bad file was kept:\n%s", raw)
	}
	if saved := savedTexts(t, store.Path()); len(saved) != 7 {
		t.Fatalf("saved = %v", saved)
	}
}

// TestRejectedEditRevertsAndRetries checks that an edited transcript the API
// refuses is replaced by the last accepted one, noted, and the same messages
// are tried once more.
func TestRejectedEditRevertsAndRetries(t *testing.T) {
	isolateHome(t)
	dir := t.TempDir()
	fm, baseURL := newFakeModel(t,
		modelTurn{text: "first answer"},
		modelTurn{status: 400, errBody: `{"error":{"message":"bad messages","type":"invalid_request_error","code":"invalid"}}`},
		modelTurn{text: "second answer"},
	)
	trusted := true
	a, tt := projectAppWith(t, dir, baseURL, &trusted)
	sendPrompt(t, tt, "first question")
	waitTurnDone(t, tt, a, 2)
	store := a.cur.store
	edit := `{"items": [{"role":"user","contents":[{"type":"text","text":"edited question"}]}]}`
	if err := os.WriteFile(store.Path(), []byte(edit), 0o600); err != nil {
		t.Fatal(err)
	}
	sendPrompt(t, tt, "second question")
	waitTurnDone(t, tt, a, 4)

	if n := fm.requests(); n != 3 {
		t.Fatalf("requests = %d, want the rejected call, the retry and the first turn", n)
	}
	rejected := userTextsOf(fm.bodyAt(1))
	if len(rejected) != 3 || rejected[0] != "edited question" {
		t.Fatalf("rejected request user texts = %v", rejected)
	}
	retry := userTextsOf(fm.bodyAt(2))
	if len(retry) != 4 || !strings.Contains(retry[0], "first question") || retry[2] != "second question" {
		t.Fatalf("retry request user texts = %v, want the restored history", retry)
	}
	note := retry[3]
	if !strings.Contains(note, "the API rejected your edited transcript (HTTP 400); the last accepted transcript was restored.") ||
		!strings.Contains(note, "bad messages") {
		t.Fatalf("retry note = %q", note)
	}
	if strings.Contains(strings.Join(retry, "|"), "edited question") {
		t.Fatalf("the rejected edit stayed in the retry: %v", retry)
	}
	turns := a.turns.Peek()
	reply := turns[len(turns)-1]
	if reply.err.Peek() != "" || !strings.Contains(reply.text.Peek(), "second answer") {
		t.Fatalf("reply = %q, err = %q", reply.text.Peek(), reply.err.Peek())
	}
	saved := savedTexts(t, store.Path())
	if len(saved) != 7 {
		t.Fatalf("saved %d items: %v", len(saved), saved)
	}
	if !strings.Contains(saved[0], "first question") ||
		saved[1] != "assistant:first answer" || saved[3] != "user:second question" ||
		!strings.Contains(saved[4], "the API rejected your edited transcript (HTTP 400)") ||
		saved[5] != "assistant:second answer" || !strings.HasPrefix(saved[6], "user:[harness] turn 2 | ") {
		t.Fatalf("saved after revert = %v", saved)
	}
	if strings.Contains(strings.Join(saved, "|"), "edited question") {
		t.Fatalf("the rejected edit stayed in the saved transcript: %v", saved)
	}
	if store.PendingEdit() {
		t.Fatal("the store still waits for an edit after the retry was accepted")
	}
}
