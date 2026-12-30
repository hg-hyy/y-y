package app

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"yy/internal/approval"
	"yy/internal/mcp"
	"yy/internal/sandbox"
	"yy/internal/session"
	"yy/internal/toolsurface"
)

// TestUnknownCommandStaysLocal checks that a /line that is not a command, a
// skill or a custom command never reaches the model: yy answers it locally
// and suggests the closest command.
func TestUnknownCommandStaysLocal(t *testing.T) {
	isolateProfile(t)
	fm, baseURL := newFakeModel(t, modelTurn{text: "should not be called"})
	a := newTestApp(t, config{BaseURL: baseURL, APIKey: "test", Model: "m", Theme: "dark", Approval: "auto"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()

	sendPrompt(t, tt, "/frok")
	tt.Frame()
	if n := fm.requests(); n != 0 {
		t.Fatalf("unknown command reached the model %d times", n)
	}
	reply := lastReplyText(a)
	if !strings.Contains(reply, "Unknown command /frok") {
		t.Fatalf("reply = %q", reply)
	}
	if !strings.Contains(reply, "Did you mean /fork?") {
		t.Fatalf("no nearest command in %q", reply)
	}
	if !tt.HasText("Did you mean /fork?") {
		t.Fatalf("notice not shown: %q", tt.Texts())
	}

	// With no near command the reply points at /help, still without a request.
	sendPrompt(t, tt, "/zzzzzz")
	tt.Frame()
	if n := fm.requests(); n != 0 {
		t.Fatalf("unknown command reached the model %d times", n)
	}
	if reply := lastReplyText(a); !strings.Contains(reply, "Unknown command /zzzzzz") || !strings.Contains(reply, "/help") {
		t.Fatalf("reply = %q, want an unknown-command hint to /help", reply)
	}
}

// TestToolsCommandAndUnsafeMutualExclusion checks the session-only /tools
// switch: the basic tools and the basic prompt, nothing written to disk, and
// the mutual exclusion with /unsafe.
func TestToolsCommandAndUnsafeMutualExclusion(t *testing.T) {
	isolateProfile(t)
	cfgPath, err := configPath()
	if err != nil {
		t.Fatal(err)
	}
	fm, baseURL := newFakeModel(t,
		modelTurn{text: "first"},
		modelTurn{text: "second"},
	)
	a := newTestApp(t, config{BaseURL: baseURL, APIKey: "test", Model: "m", Theme: "dark", Approval: "auto"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()

	sendPrompt(t, tt, "/tools on")
	tt.Frame()
	if !a.toolsMinimal() {
		t.Fatal("/tools on did not limit the tools")
	}
	if !tt.HasText("Tools: only read_file") {
		t.Fatalf("no notice for /tools on: %q", tt.Texts())
	}
	if _, err := os.Stat(cfgPath); !os.IsNotExist(err) {
		t.Fatalf("config.json was written by /tools: %v", err)
	}

	sendPrompt(t, tt, "hello")
	waitTurnDone(t, tt, a, 4)
	wantBasic := []string{"read_file", "write_file", "edit_file", "bash", "rg"}
	got := toolNamesOf(fm.bodyAt(0))
	if strings.Join(got, ",") != strings.Join(wantBasic, ",") {
		t.Fatalf("tools with /tools on = %v, want %v", got, wantBasic)
	}
	sys := systemTextOf(fm.bodyAt(0))
	if !strings.Contains(sys, "read_file, write_file, edit_file, bash, rg.") || strings.Contains(sys, "fetch_url") {
		t.Fatalf("system prompt is not the basic one: %q", sys)
	}

	sendPrompt(t, tt, "/tools off")
	tt.Frame()
	if a.toolsMinimal() {
		t.Fatal("/tools off did not restore the tools")
	}
	sendPrompt(t, tt, "again")
	waitTurnDone(t, tt, a, 8)
	// /tools off restores the default tool surface.
	want := strings.Join(toolsurface.DefaultNames(), ",")
	if got := strings.Join(toolNamesOf(fm.bodyAt(1)), ","); got != want {
		t.Fatalf("tools after /tools off = %s, want %s", got, want)
	}

	// /tools and /unsafe are mutually exclusive: turning unsafe on turns
	// /tools off, and /tools on is refused while unsafe is on.
	sendPrompt(t, tt, "/tools on")
	tt.Frame()
	sendPrompt(t, tt, "/unsafe on")
	tt.Frame()
	if a.mode() != approval.Unsafe {
		t.Fatalf("mode = %v, want unsafe", a.mode())
	}
	if a.toolsOnly.Peek() {
		t.Fatal("/tools stayed on under unsafe")
	}
	if reply := lastReplyText(a); !strings.Contains(reply, "Unsafe mode is on") || !strings.Contains(reply, "/tools is off") {
		t.Fatalf("unsafe notice = %q", reply)
	}
	sendPrompt(t, tt, "/tools on")
	tt.Frame()
	if a.toolsOnly.Peek() {
		t.Fatal("/tools on took effect under unsafe")
	}
	if reply := lastReplyText(a); !strings.Contains(reply, "mutually exclusive") {
		t.Fatalf("/tools notice = %q", reply)
	}
	sendPrompt(t, tt, "/unsafe off")
	tt.Frame()
	sendPrompt(t, tt, "/tools maybe")
	tt.Frame()
	if reply := lastReplyText(a); !strings.Contains(reply, "Usage: /tools") {
		t.Fatalf("bad argument notice = %q", reply)
	}
	if n := fm.requests(); n != 2 {
		t.Fatalf("commands reached the model: %d requests", n)
	}
}

// TestUnsafeMarksWindowAndPrompt checks that unsafe mode is marked in the
// window title, the header and the composer, and that it mounts only the four
// basic tools with the four-line prompt.
func TestUnsafeMarksWindowAndPrompt(t *testing.T) {
	isolateProfile(t)
	fm, baseURL := newFakeModel(t, modelTurn{text: "ok"})
	a := newTestApp(t, config{BaseURL: baseURL, APIKey: "test", Model: "m", Theme: "dark", Approval: "auto"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()
	if tt.HasText("UNSAFE") {
		t.Fatalf("unsafe is marked before it is on: %q", tt.Texts())
	}

	sendPrompt(t, tt, "/unsafe on")
	tt.Frame()
	if got := a.windowTitle(); got != "yy — UNSAFE" {
		t.Fatalf("window title = %q, want the unsafe mark", got)
	}
	if !tt.HasText("UNSAFE") {
		t.Fatalf("no UNSAFE mark in the window: %q", tt.Texts())
	}

	sendPrompt(t, tt, "hello")
	waitTurnDone(t, tt, a, 4)
	body := fm.bodyAt(0)
	got := toolNamesOf(body)
	want := []string{"read_file", "write_file", "edit_file", "bash", "rg"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("tools under unsafe = %v, want %v", got, want)
	}
	sys := systemTextOf(body)
	if !strings.Contains(sys, "UNSAFE") || !strings.Contains(sys, "5 个工具") {
		t.Fatalf("system prompt is not the unsafe one: %q", sys)
	}
	if strings.Contains(sys, "fetch_url") || strings.Contains(sys, "calculate") {
		t.Fatalf("unsafe prompt names a tool it does not mount: %q", sys)
	}

	sendPrompt(t, tt, "/unsafe off")
	tt.Frame()
	if got := a.windowTitle(); got != "yy" {
		t.Fatalf("window title after off = %q, want yy", got)
	}
	if tt.HasText("UNSAFE") {
		t.Fatalf("the unsafe mark stayed after off: %q", tt.Texts())
	}
}

// TestSettingsExtendedFields checks the settings dialog's new fields:
// provider, approval mode, sandbox, MCP servers, skills and trusted folders.
func TestSettingsExtendedFields(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", os.Getenv("APPDATA"))
	dir := t.TempDir()
	a := newTestApp(t, config{
		BaseURL:  "https://api.openai.com/v1",
		APIKey:   "sk-test",
		Model:    "gpt-4.1-mini",
		Theme:    "dark",
		Approval: "auto",
		Projects: []projectConfig{{Name: "work", Path: dir, Trusted: boolPtr(true)}},
	})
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
	for _, want := range []string{"Models", "Add model", "MCP servers", "Skills"} {
		if !tt.HasText(want) {
			t.Fatalf("the model page lacks %q: %q", want, tt.Texts())
		}
	}
	if err := tt.Click("Security"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("Approval mode") {
		t.Fatalf("the security approval group lacks Approval mode: %q", tt.Texts())
	}
	if err := tt.Click("Trust & records"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	for _, want := range []string{"Trusted folders", "work"} {
		if !tt.HasText(want) {
			t.Fatalf("the security records group lacks %q: %q", want, tt.Texts())
		}
	}

	a.fApproval.Set("ask")
	a.fSandbox.Set("off")
	a.fMCPMount.Set(true)
	a.fSkillsProv.Set(true)
	if err := tt.Click("Save"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.cfg.Approval != "ask" || a.baseMode != approval.AskAll || a.mode() != approval.AskAll {
		t.Fatalf("approval after save: cfg=%q base=%v mode=%v", a.cfg.Approval, a.baseMode, a.mode())
	}
	if a.cfg.Sandbox != "off" || a.cfg.sandboxMode() != sandbox.Off {
		t.Fatalf("sandbox after save: cfg=%q mode=%v", a.cfg.Sandbox, a.cfg.sandboxMode())
	}
	if !a.cfg.MCP.mountTools() || !a.cfg.Skills.provider() {
		t.Fatalf("switches after save: mcp=%v skills=%v", a.cfg.MCP.mountTools(), a.cfg.Skills.provider())
	}
	loaded := loadConfig()
	if loaded.Provider != "openai" || loaded.Approval != "ask" || loaded.Sandbox != "off" {
		t.Fatalf("loaded config: provider=%q approval=%q sandbox=%q", loaded.Provider, loaded.Approval, loaded.Sandbox)
	}
	if loaded.sandboxMode() != sandbox.Off || !loaded.MCP.mountTools() || !loaded.Skills.provider() {
		t.Fatalf("loaded config lost a field: sandbox=%v mcp=%v skills=%v",
			loaded.sandboxMode(), loaded.MCP.mountTools(), loaded.Skills.provider())
	}

	// Cancel leaves the stored values alone.
	if err := tt.Click("Settings"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	a.fSandbox.Set("workspace_write")
	if err := tt.Click("Cancel"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.cfg.Sandbox != "off" {
		t.Fatalf("Cancel changed the sandbox to %q", a.cfg.Sandbox)
	}
}

// TestApprovalDialogShowsModeAndRemembersTool checks that the dialog names the
// approval mode, and that "remember this call" stops the dialog from asking
// again for that same command line in the same session.
func TestApprovalDialogShowsModeAndRemembersTool(t *testing.T) {
	isolateProfile(t)
	first, _ := json.Marshal(map[string]string{"command": "echo hi"})
	// The same command with an extra space normalizes to the same key.
	second, _ := json.Marshal(map[string]string{"command": "echo  hi"})
	fm, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call-1", name: "bash", args: string(first)}},
		modelTurn{call: &modelCall{id: "call-2", name: "bash", args: string(second)}},
		modelTurn{text: "all done"},
	)
	a := newTestApp(t, config{BaseURL: baseURL, APIKey: "test", Model: "m", Theme: "dark", Approval: "ask"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()

	sendPrompt(t, tt, "run it")
	waitDialog(t, tt, a)
	if !tt.HasText("Mode: Ask") {
		t.Fatalf("the dialog does not name the mode: %q", tt.Texts())
	}
	const remember = "Don't ask again (this session)"
	if !tt.HasText(remember) {
		t.Fatalf("the dialog has no remember box: %q", tt.Texts())
	}
	if err := tt.Click(remember); err != nil {
		t.Fatal(err)
	}
	if !tt.Checked(remember) {
		t.Fatal("the remember choice did not check")
	}
	if err := tt.Click("Allow and remember"); err != nil {
		t.Fatal(err)
	}
	waitTurnDone(t, tt, a, 2)

	if a.askOpen.Peek() {
		t.Fatal("the second bash call asked again")
	}
	if got := fm.requests(); got < 3 {
		t.Fatalf("the model was called %d times, want the second call to run", got)
	}
	joined := strings.Join(fm.lastToolResults(), "\n")
	if strings.Count(joined, "hi") < 2 {
		t.Fatalf("tool results = %q, want both bash results", joined)
	}
	if !a.toolRemembered("bash", string(first)) {
		t.Fatal("bash was not remembered for the session")
	}
	// The first call was answered with Remember checked, and the second ran
	// on its own: the log tells the two apart.
	remembered, auto := false, false
	for _, rec := range a.approvals.Peek() {
		if rec.Tool != "bash" || rec.Decision != approvalDecisionAllowed {
			t.Fatalf("approval log = %+v, want allowed bash records", a.approvals.Peek())
		}
		if rec.Remembered && !rec.Auto {
			remembered = true
		}
		if rec.Auto && !rec.Remembered {
			auto = true
		}
	}
	if !remembered || !auto {
		t.Fatalf("approval log = %+v, want one remembered and one automatic record", a.approvals.Peek())
	}
}

// TestRunningLineShowsCommand checks that the status line of a run in flight
// names the command it is on.
func TestRunningLineShowsCommand(t *testing.T) {
	isolateProfile(t)
	args, _ := json.Marshal(map[string]string{"command": "echo hello"})
	_, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call-1", name: "bash", args: string(args)}},
		modelTurn{text: "all done", delay: 600 * time.Millisecond},
	)
	a := newTestApp(t, config{BaseURL: baseURL, APIKey: "test", Model: "m", Theme: "dark", Approval: "auto"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()

	sendPrompt(t, tt, "run it")
	deadline := time.Now().Add(5 * time.Second)
	found := false
	for time.Now().Before(deadline) && !found {
		tt.Frame()
		for _, x := range tt.Texts() {
			if strings.HasPrefix(x, "Working for ") && strings.Contains(x, "echo hello") {
				found = true
				break
			}
		}
		if !found {
			time.Sleep(20 * time.Millisecond)
		}
	}
	if !found {
		t.Fatalf("the status line does not name the running command: %q", tt.Texts())
	}
	waitTurnDone(t, tt, a, 2)
}

// TestChatMeterInSidebar checks the meter a chat row shows, both while the
// chat is open and after a restart when its store is not open yet.
func TestChatMeterInSidebar(t *testing.T) {
	isolateProfile(t)
	_, baseURL := newFakeModel(t, modelTurn{text: "hi", usage: &modelUsage{prompt: 1200, completion: 80}})
	cfg := config{BaseURL: baseURL, APIKey: "test", Model: "gpt-4.1-mini", Theme: "dark", Approval: "auto"}
	a := newTestApp(t, cfg)
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()

	sendPrompt(t, tt, "hello")
	waitTurnDone(t, tt, a, 2)
	tt.Frame()
	meter := a.convMeter(a.cur)
	if meter == "" || !strings.Contains(meter, "tok") || !strings.Contains(meter, "ctx ") {
		t.Fatalf("meter = %q, want context share and tokens", meter)
	}
	if !tt.HasText(meter) {
		t.Fatalf("the sidebar does not show the meter %q: %q", meter, tt.Texts())
	}

	a2 := newTestApp(t, cfg)
	var restored *conversation
	for _, c := range a2.convs.Peek() {
		if c.sid == a.cur.sid {
			restored = c
		}
	}
	if restored == nil {
		t.Fatal("the chat did not come back after a restart")
	}
	if got := a2.convMeter(restored); got != meter {
		t.Fatalf("restored meter = %q, want %q", got, meter)
	}
	// A chat whose store is not open reads its meter from the transcript's
	// meta on disk.
	lazy := &conversation{id: 99, sid: a.cur.sid, title: ui.NewSignal("hello"), began: time.Now()}
	if lazy.store != nil {
		t.Fatal("the fresh conversation should not have a store")
	}
	if got := a.convMeter(lazy); got != meter {
		t.Fatalf("meter from disk = %q, want %q", got, meter)
	}
}

// TestMcpModelHelpDoctorCommands checks the local listing commands: /mcp,
// /model, /doctor, /help and /exit never reach the model.
func TestMcpModelHelpDoctorCommands(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", os.Getenv("APPDATA"))
	fm, baseURL := newFakeModel(t, modelTurn{text: "should not be called"})
	a := newTestApp(t, config{
		BaseURL:  baseURL,
		APIKey:   "sk-secret-value",
		Model:    "m",
		Theme:    "dark",
		Approval: "auto",
		MCPServers: map[string]mcp.Server{
			"stdio": {Command: "npx", Args: []string{"-y", "srv"}},
			"web":   {URL: "http://127.0.0.1:9/mcp"},
		},
		MCP: mcpConfig{MountTools: boolPtr(true)},
	})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()

	sendPrompt(t, tt, "/mcp")
	tt.Frame()
	reply := lastReplyText(a)
	for _, want := range []string{"MCP servers:", "- stdio: npx -y srv", "- web: http http://127.0.0.1:9/mcp", "Mount tools: on"} {
		if !strings.Contains(reply, want) {
			t.Fatalf("/mcp reply %q lacks %q", reply, want)
		}
	}

	sendPrompt(t, tt, "/model")
	tt.Frame()
	reply = lastReplyText(a)
	if !strings.Contains(reply, "Model: m") || !strings.Contains(reply, "Change it with: /model <name>") {
		t.Fatalf("/model reply = %q", reply)
	}
	sendPrompt(t, tt, "/model deepseek-chat")
	tt.Frame()
	if a.cfg.Model != "deepseek-chat" {
		t.Fatalf("model = %q, want deepseek-chat", a.cfg.Model)
	}
	if !tt.HasText("Model: deepseek-chat") {
		t.Fatalf("no /model notice: %q", tt.Texts())
	}
	if got := loadConfig().Model; got != "deepseek-chat" {
		t.Fatalf("saved model = %q, want deepseek-chat", got)
	}
	sendPrompt(t, tt, "/model deepseek-chat")
	tt.Frame()
	if reply := lastReplyText(a); !strings.Contains(reply, "already deepseek-chat") {
		t.Fatalf("same-model notice = %q", reply)
	}

	sendPrompt(t, tt, "/doctor")
	tt.Frame()
	reply = lastReplyText(a)
	for _, want := range []string{
		"Config:", "Shell:", "Provider: openai", "Model: deepseek-chat", "API key: set",
		"Approval:", "Sandbox:", "MCP servers: 2", "Skills provider:", "Compaction:",
		"Extensions:", "Hooks:", "Sessions:", "File history:", "Trusted folders:",
	} {
		if !strings.Contains(reply, want) {
			t.Fatalf("/doctor reply lacks %q: %q", want, reply)
		}
	}
	if strings.Contains(reply, "sk-secret-value") {
		t.Fatalf("/doctor printed the API key: %q", reply)
	}
	if lines := strings.Split(reply, "\n"); len(lines) < 10 || !strings.HasPrefix(lines[0], "- ") {
		t.Fatalf("/doctor reply is not one list item per line: %q", reply)
	}

	sendPrompt(t, tt, "/help")
	tt.Frame()
	reply = lastReplyText(a)
	for _, want := range []string{"/new", "/tools", "/unsafe", "/mcp", "/model", "/context", "/diff", "/export", "/doctor", "/help", "/exit"} {
		if !strings.Contains(reply, want) {
			t.Fatalf("/help reply lacks %q: %q", want, reply)
		}
	}

	quit := false
	a.quitter = func() { quit = true }
	sendPrompt(t, tt, "/exit")
	tt.Frame()
	if !quit {
		t.Fatal("/exit did not ask the app to quit")
	}
	if reply := lastReplyText(a); !strings.Contains(reply, "Bye.") {
		t.Fatalf("/exit reply = %q", reply)
	}
	if n := fm.requests(); n != 0 {
		t.Fatalf("commands reached the model %d times", n)
	}
}

// TestContextDiffExportCommands checks /context, /diff, /export and /undo
// against a chat that wrote one file.
func TestContextDiffExportCommands(t *testing.T) {
	dir := t.TempDir()
	args, _ := json.Marshal(map[string]string{"path": "note.txt", "content": "hello file"})
	_, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call-1", name: "write_file", args: string(args)}},
		modelTurn{text: "wrote it", usage: &modelUsage{prompt: 900, completion: 40}},
	)
	a, tt := projectApp(t, dir, baseURL)

	sendPrompt(t, tt, "/context")
	tt.Frame()
	if reply := lastReplyText(a); !strings.Contains(reply, "Nothing in this chat yet.") {
		t.Fatalf("empty /context = %q", reply)
	}
	sendPrompt(t, tt, "/diff")
	waitDiffReady(t, tt, a)
	tt.Frame()
	if reply := lastReplyText(a); !strings.Contains(reply, "No file changes") {
		t.Fatalf("empty /diff = %q", reply)
	}
	sendPrompt(t, tt, "/export")
	tt.Frame()
	if reply := lastReplyText(a); !strings.Contains(reply, "Nothing to export yet.") {
		t.Fatalf("empty /export = %q", reply)
	}

	before := len(a.turns.Peek())
	sendPrompt(t, tt, "write a note")
	waitTurnDone(t, tt, a, before+2)

	sendPrompt(t, tt, "/context")
	tt.Frame()
	reply := lastReplyText(a)
	for _, want := range []string{"Context:", "Tokens: 900 in, 40 out", "Cost:", "Turns: 1, model calls: 2"} {
		if !strings.Contains(reply, want) {
			t.Fatalf("/context reply lacks %q: %q", want, reply)
		}
	}

	sendPrompt(t, tt, "/diff")

	waitDiffReady(t, tt, a)
	tt.Frame()
	reply = lastReplyText(a)
	if !strings.Contains(reply, "note.txt (turn 1, created)") {
		t.Fatalf("/diff reply = %q", reply)
	}

	sendPrompt(t, tt, "/export")
	tt.Frame()
	reply = lastReplyText(a)
	const prefix = "Exported this chat to "
	if !strings.HasPrefix(reply, prefix) {
		t.Fatalf("/export reply = %q", reply)
	}
	path := strings.TrimSpace(strings.TrimPrefix(reply, prefix))
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read export %q: %v", path, err)
	}
	for _, want := range []string{"## You", "write a note", "## yy", "wrote it", "Wrote note.txt"} {
		if !strings.Contains(string(body), want) {
			t.Fatalf("export lacks %q:\n%s", want, body)
		}
	}

	sendPrompt(t, tt, "/undo")
	waitDiffReady(t, tt, a)
	tt.Frame()
	if reply := lastReplyText(a); !strings.Contains(reply, "Restored 1 file(s) to how they were before turn 1") {
		t.Fatalf("/undo reply = %q", reply)
	}
	sendPrompt(t, tt, "/diff")
	waitDiffReady(t, tt, a)
	tt.Frame()
	if reply := lastReplyText(a); !strings.Contains(reply, "note.txt (turn 1, created, undone)") {
		t.Fatalf("/diff after undo = %q", reply)
	}
}

// TestStreamingRender checks that streamed text shows up in the window as it
// arrives, before the model's answer is complete.
func TestStreamingRender(t *testing.T) {
	isolateProfile(t)
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		fl, _ := w.(http.Flusher)
		write := func(format string, args ...any) {
			fmt.Fprintf(w, format, args...)
			if fl != nil {
				fl.Flush()
			}
		}
		write(`data: {"id":"1","object":"chat.completion.chunk","created":0,"model":"m","choices":[{"index":0,"delta":{"content":"Hello"},"finish_reason":null}]}` + "\n\n")
		select {
		case <-release:
		case <-r.Context().Done():
			return
		}
		write(`data: {"id":"1","object":"chat.completion.chunk","created":0,"model":"m","choices":[{"index":0,"delta":{"content":" world"},"finish_reason":null}]}` + "\n\n")
		write(`data: {"id":"1","object":"chat.completion.chunk","created":0,"model":"m","choices":[{"index":0,"delta":{},"finish_reason":"stop"}]}` + "\n\n")
		write("data: [DONE]\n\n")
	}))
	defer srv.Close()

	a := newTestApp(t, config{BaseURL: srv.URL + "/v1", APIKey: "test", Model: "m", Theme: "dark", Approval: "auto"})
	tt := ui.NewTester(a.view, 1120, 760)
	defer tt.Close()
	tt.Frame()
	sendPrompt(t, tt, "hi")

	deadline := time.Now().Add(5 * time.Second)
	partial := false
	for time.Now().Before(deadline) {
		tt.Frame()
		if turns := a.turns.Peek(); len(turns) >= 2 && turns[1].text.Peek() == "Hello" {
			partial = true
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	close(release)
	if !partial {
		t.Fatalf("the first chunk did not render before the second: %q", tt.Texts())
	}
	waitTurnDone(t, tt, a, 2)
	if txt := lastReplyText(a); txt != "Hello world" {
		t.Fatalf("final text = %q", txt)
	}
	if !tt.HasText("Hello world") {
		t.Fatalf("final text not rendered: %q", tt.Texts())
	}
}

// headlessConfig is a config pointing the headless entry at a fake model.
func headlessConfig(baseURL string) config {
	return config{BaseURL: baseURL, APIKey: "test", Model: "m", Theme: "dark", Approval: "auto"}
}

// TestHeadlessPlainAndStdin checks yy -p "..." and yy -p - (stdin).
func TestHeadlessPlainAndStdin(t *testing.T) {
	isolateProfile(t)
	fm, baseURL := newFakeModel(t, modelTurn{text: "hello back"}, modelTurn{text: "stdin back"})
	cfg := headlessConfig(baseURL)

	var out, errw bytes.Buffer
	if code := runHeadless([]string{"-p", "hello"}, strings.NewReader(""), &out, &errw, cfg); code != 0 {
		t.Fatalf("exit = %d, stderr = %q", code, errw.String())
	}
	if !strings.Contains(out.String(), "hello back") {
		t.Fatalf("stdout = %q", out.String())
	}
	if fm.requests() != 1 {
		t.Fatalf("requests = %d, want 1", fm.requests())
	}
	if got := lastUserText(fm.bodyAt(0)); !strings.HasSuffix(strings.TrimSpace(got), "hello") {
		t.Fatalf("prompt = %q", got)
	}

	out.Reset()
	errw.Reset()
	if code := runHeadless([]string{"-p", "-"}, strings.NewReader("from stdin\n"), &out, &errw, cfg); code != 0 {
		t.Fatalf("stdin exit = %d, stderr = %q", code, errw.String())
	}
	if !strings.Contains(out.String(), "stdin back") {
		t.Fatalf("stdout = %q", out.String())
	}
	if got := lastUserText(fm.bodyAt(1)); !strings.HasSuffix(strings.TrimSpace(got), "from stdin") {
		t.Fatalf("stdin prompt = %q", got)
	}

	if code := runHeadless(nil, strings.NewReader(""), &out, &errw, cfg); code != -1 {
		t.Fatalf("no args exit = %d, want -1 (open the window)", code)
	}
}

// TestHeadlessJSONEvents checks that --json writes one valid JSON object per
// line, with step events and a final result event.
func TestHeadlessJSONEvents(t *testing.T) {
	isolateProfile(t)
	expr, _ := json.Marshal(map[string]string{"expression": "1+1"})
	fm, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call-1", name: "calculate", args: string(expr)}},
		modelTurn{text: "two", usage: &modelUsage{prompt: 100, completion: 5}},
	)
	var out, errw bytes.Buffer
	code := runHeadless([]string{"-p", "what is 1+1", "--json"}, strings.NewReader(""), &out, &errw, headlessConfig(baseURL))
	if code != 0 {
		t.Fatalf("exit = %d, stderr = %q", code, errw.String())
	}
	if errw.Len() != 0 {
		t.Fatalf("stderr = %q", errw.String())
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) < 3 {
		t.Fatalf("events = %q", out.String())
	}
	var text strings.Builder
	var sawStep, sawEnd, sawResult bool
	steps := 0
	for _, line := range lines {
		var ev map[string]any
		if err := json.Unmarshal([]byte(line), &ev); err != nil {
			t.Fatalf("line %q is not JSON: %v", line, err)
		}
		switch ev["type"] {
		case "text":
			s, _ := ev["text"].(string)
			text.WriteString(s)
		case "step":
			sawStep = true
			steps++
			if ev["call_id"] != "call-1" || ev["strong"] != "1+1" {
				t.Fatalf("step event = %v", ev)
			}
		case "step_end":
			sawEnd = true
		case "result":
			sawResult = true
			if ev["text"] != "two" || ev["turns"] != float64(1) {
				t.Fatalf("result event = %v", ev)
			}
		}
	}
	if text.String() != "two" {
		t.Fatalf("streamed text = %q, want two", text.String())
	}
	if !sawStep || !sawEnd || !sawResult {
		t.Fatalf("events: step=%v step_end=%v result=%v", sawStep, sawEnd, sawResult)
	}
	if steps != 1 {
		t.Fatalf("step events = %d, want 1 per call", steps)
	}
	if fm.requests() != 2 {
		t.Fatalf("requests = %d, want 2", fm.requests())
	}
}

// TestHeadlessContinueAndErrors checks yy -c -p "...", the usage errors and
// the failure exit codes.
func TestHeadlessContinueAndErrors(t *testing.T) {
	isolateProfile(t)
	fm, baseURL := newFakeModel(t, modelTurn{text: "first answer"}, modelTurn{text: "second answer"})
	cfg := headlessConfig(baseURL)

	var out, errw bytes.Buffer
	if code := runHeadless([]string{"-p", "first question"}, strings.NewReader(""), &out, &errw, cfg); code != 0 {
		t.Fatalf("first exit = %d, stderr = %q", code, errw.String())
	}
	out.Reset()
	errw.Reset()
	if code := runHeadless([]string{"-c", "-p", "second question"}, strings.NewReader(""), &out, &errw, cfg); code != 0 {
		t.Fatalf("continue exit = %d, stderr = %q", code, errw.String())
	}
	if !strings.Contains(out.String(), "second answer") {
		t.Fatalf("stdout = %q", out.String())
	}
	joined := strings.Join(userTextsOf(fm.bodyAt(1)), "\n")
	if !strings.Contains(joined, "first question") || !strings.Contains(joined, "second question") {
		t.Fatalf("the continued chat lost a turn: %q", joined)
	}
	root, err := session.RootDir()
	if err != nil {
		t.Fatal(err)
	}
	infos, err := session.List(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(infos) != 1 {
		t.Fatalf("sessions on disk = %d, want 1", len(infos))
	}

	// Usage mistakes exit 2 with the usage on stderr.
	for _, args := range [][]string{{"-p"}, {"--json"}, {"-c"}, {"-p", "hi", "--bogus"}} {
		out.Reset()
		errw.Reset()
		if code := runHeadless(args, strings.NewReader(""), &out, &errw, cfg); code != 2 {
			t.Fatalf("%v exit = %d, want 2", args, code)
		}
		if !strings.Contains(errw.String(), "Usage:") {
			t.Fatalf("%v stderr = %q", args, errw.String())
		}
	}
	out.Reset()
	errw.Reset()
	if code := runHeadless([]string{"-p", "  "}, strings.NewReader(""), &out, &errw, cfg); code != 2 {
		t.Fatalf("empty prompt exit = %d, want 2", code)
	}

	// A missing key fails with 1: on stderr, or as a JSON error event.
	noKey := cfg
	noKey.APIKey = ""
	out.Reset()
	errw.Reset()
	if code := runHeadless([]string{"-p", "hi"}, strings.NewReader(""), &out, &errw, noKey); code != 1 {
		t.Fatalf("no key exit = %d, want 1", code)
	}
	if !strings.Contains(errw.String(), "API key") {
		t.Fatalf("no key stderr = %q", errw.String())
	}
	out.Reset()
	errw.Reset()
	if code := runHeadless([]string{"-p", "hi", "--json"}, strings.NewReader(""), &out, &errw, noKey); code != 1 {
		t.Fatalf("no key json exit = %d, want 1", code)
	}
	var ev map[string]any
	if err := json.Unmarshal([]byte(strings.TrimSpace(out.String())), &ev); err != nil {
		t.Fatalf("error event %q: %v", out.String(), err)
	}
	if ev["type"] != "error" || !strings.Contains(fmt.Sprint(ev["message"]), "API key") {
		t.Fatalf("error event = %v", ev)
	}

	// A model error fails with 1 and reaches stderr.
	_, badURL := newFakeModel(t, modelTurn{status: 400, errBody: `{"error":{"message":"boom","type":"invalid_request_error"}}`})
	out.Reset()
	errw.Reset()
	if code := runHeadless([]string{"-p", "hi"}, strings.NewReader(""), &out, &errw, headlessConfig(badURL)); code != 1 {
		t.Fatalf("model error exit = %d, want 1", code)
	}
	if errw.Len() == 0 {
		t.Fatal("the model error did not reach stderr")
	}
}

// TestHeadlessDeniesApproval checks that a headless run cannot ask, so a tool
// call that needs approval is denied and the model is told why.
func TestHeadlessDeniesApproval(t *testing.T) {
	isolateProfile(t)
	args, _ := json.Marshal(map[string]string{"url": "http://127.0.0.1:1/x"})
	fm, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call-1", name: "fetch_url", args: string(args)}},
		modelTurn{text: "understood"},
	)
	cfg := headlessConfig(baseURL)
	cfg.Approval = "ask"
	var out, errw bytes.Buffer
	if code := runHeadless([]string{"-p", "fetch it", "--json"}, strings.NewReader(""), &out, &errw, cfg); code != 0 {
		t.Fatalf("exit = %d, stderr = %q", code, errw.String())
	}
	sawApproval := false
	for _, line := range strings.Split(strings.TrimSpace(out.String()), "\n") {
		var ev map[string]any
		if err := json.Unmarshal([]byte(line), &ev); err != nil {
			t.Fatalf("line %q is not JSON: %v", line, err)
		}
		if ev["type"] == "approval" {
			sawApproval = true
			if ev["name"] != "fetch_url" || ev["decision"] != "denied" {
				t.Fatalf("approval event = %v", ev)
			}
		}
	}
	if !sawApproval {
		t.Fatalf("no approval event in %q", out.String())
	}
	joined := strings.Join(fm.lastToolResults(), "\n")
	if !strings.Contains(joined, approval.ReasonDenied) {
		t.Fatalf("tool result = %q, want the denial reason", joined)
	}
	if !strings.Contains(out.String(), "understood") {
		t.Fatalf("final answer missing from %q", out.String())
	}
}
