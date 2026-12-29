package mcp

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/microsoft/agent-framework-go/message"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"yy/internal/audit"
	"yy/internal/shown"
	"yy/internal/transcript"
	"yy/internal/yyhome"
)

func callResultText(res *mcp.CallToolResult) string {
	if res == nil {
		return ""
	}
	var b strings.Builder
	for _, c := range res.Content {
		if tc, ok := c.(*mcp.TextContent); ok {
			b.WriteString(tc.Text)
		}
	}
	return b.String()
}

// isolateMCP points the profile, config and cache folders at a fresh temp dir.
func isolateMCP(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("USERPROFILE", home)
	t.Setenv("HOME", home)
	t.Setenv("APPDATA", home)
	t.Setenv("XDG_CONFIG_HOME", home)
	t.Setenv("LOCALAPPDATA", home)
	t.Setenv("XDG_CACHE_HOME", home)
	return home
}

// connectServer starts an in-memory client for srv.
func connectServer(t *testing.T, srv *mcp.Server) (*mcp.ClientSession, context.Context) {
	t.Helper()
	ctx := context.Background()
	st, ct := mcp.NewInMemoryTransports()
	ss, err := srv.Connect(ctx, st, nil)
	if err != nil {
		t.Fatalf("server connect: %v", err)
	}
	t.Cleanup(func() { _ = ss.Close() })
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	cs, err := client.Connect(ctx, ct, nil)
	if err != nil {
		t.Fatalf("client connect: %v", err)
	}
	t.Cleanup(func() { _ = cs.Close() })
	return cs, ctx
}

func offeredTools(t *testing.T, cs *mcp.ClientSession, ctx context.Context) map[string]bool {
	t.Helper()
	list, err := cs.ListTools(ctx, nil)
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}
	names := map[string]bool{}
	for _, tl := range list.Tools {
		names[tl.Name] = true
	}
	return names
}

// TestToolServerExposesToolsAndSessions checks `yy mcp serve`'s server: an
// external MCP client can list and call yy's workspace tools (sandbox bounded)
// and list chats, while yy_bash is withheld unless explicitly enabled. Every
// call is audited.
func TestToolServerExposesToolsAndSessions(t *testing.T) {
	isolateMCP(t)
	root := t.TempDir()
	srv := NewToolServer(root, false)
	cs, ctx := connectServer(t, srv)

	names := offeredTools(t, cs, ctx)
	for _, want := range []string{"yy_read_file", "yy_write_file", "yy_edit_file", "yy_search", "yy_now", "yy_list_sessions", "yy_read_session"} {
		if !names[want] {
			t.Errorf("tool %s is not offered (have %v)", want, names)
		}
	}
	if names["yy_bash"] {
		t.Errorf("yy_bash is offered without --allow-bash")
	}

	// Write, read and edit through the workspace tools.
	res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "yy_write_file", Arguments: map[string]any{"path": "a.txt", "content": "hi there"}})
	if err != nil || res.IsError {
		t.Fatalf("write: %v %+v", err, res)
	}
	if raw, err := os.ReadFile(filepath.Join(root, "a.txt")); err != nil || string(raw) != "hi there" {
		t.Fatalf("written file = %q (%v)", raw, err)
	}
	res, err = cs.CallTool(ctx, &mcp.CallToolParams{Name: "yy_read_file", Arguments: map[string]any{"path": "a.txt"}})
	if err != nil || res.IsError || !strings.Contains(callResultText(res), "hi there") {
		t.Fatalf("read: %v %q", err, callResultText(res))
	}
	res, err = cs.CallTool(ctx, &mcp.CallToolParams{Name: "yy_edit_file", Arguments: map[string]any{"path": "a.txt", "old_text": "hi", "new_text": "bye"}})
	if err != nil || res.IsError {
		t.Fatalf("edit: %v %q", err, callResultText(res))
	}
	// The sandbox still keeps paths inside the workspace.
	res, err = cs.CallTool(ctx, &mcp.CallToolParams{Name: "yy_write_file", Arguments: map[string]any{"path": "../escape.txt", "content": "x"}})
	if err != nil {
		t.Fatalf("escape call: %v", err)
	}
	if !res.IsError {
		t.Fatalf("a path outside the workspace was not refused")
	}
	if _, statErr := os.Stat(filepath.Join(filepath.Dir(root), "escape.txt")); statErr == nil {
		t.Fatal("a path outside the workspace was written")
	}

	// yy_bash cannot be called when it is not offered.
	if res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "yy_bash", Arguments: map[string]any{"command": "echo nope"}}); err == nil && !res.IsError {
		t.Fatalf("yy_bash ran without --allow-bash: %q", callResultText(res))
	}

	// Sessions: an empty list is fine and a bad id is refused.
	res, err = cs.CallTool(ctx, &mcp.CallToolParams{Name: "yy_list_sessions"})
	if err != nil || res.IsError {
		t.Fatalf("list sessions: %v %+v", err, res)
	}
	res, err = cs.CallTool(ctx, &mcp.CallToolParams{Name: "yy_read_session", Arguments: map[string]any{"id": "../x"}})
	if err != nil || !res.IsError {
		t.Fatalf("bad session id was not refused: %v %+v", err, res)
	}

	// Calls and the server start are in the audit trail, which verifies.
	path, _ := audit.Path()
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("MCP calls were not audited: %v", err)
	}
	var sawStart, sawWrite, sawEscape bool
	for _, e := range audit.Recent(200) {
		if e.Type != audit.TypeTool {
			continue
		}
		switch {
		case e.Tool == "mcp_serve" && e.Action == "start":
			sawStart = true
		case e.Tool == "yy_write_file" && e.Action == "invoked" && strings.Contains(e.Detail, "a.txt"):
			sawWrite = true
		case e.Tool == "yy_write_file" && e.Action == "failed" && strings.Contains(e.Detail, "escape.txt"):
			sawEscape = true
		}
	}
	if !sawStart || !sawWrite || !sawEscape {
		t.Errorf("audit missing entries: start=%v write=%v refused=%v", sawStart, sawWrite, sawEscape)
	}
	if n, err := audit.Verify(); err != nil || n == 0 {
		t.Errorf("audit trail does not verify: %d, %v", n, err)
	}
}

// TestToolServerBashNeedsExplicitSwitch checks yy_bash is offered only with
// the switch, runs in the workspace and still refuses red lines (audited).
func TestToolServerBashNeedsExplicitSwitch(t *testing.T) {
	isolateMCP(t)
	root := t.TempDir()
	srv := NewToolServer(root, true)
	cs, ctx := connectServer(t, srv)
	names := offeredTools(t, cs, ctx)
	if !names["yy_bash"] {
		t.Fatalf("yy_bash is not offered with allowBash (have %v)", names)
	}
	res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "yy_bash", Arguments: map[string]any{"command": "echo mcp-hello"}})
	if err != nil || res.IsError || !strings.Contains(callResultText(res), "mcp-hello") {
		t.Fatalf("bash: %v %q", err, callResultText(res))
	}
	res, err = cs.CallTool(ctx, &mcp.CallToolParams{Name: "yy_bash", Arguments: map[string]any{"command": "rm -rf /"}})
	if err != nil {
		t.Fatalf("redline call: %v", err)
	}
	if !res.IsError || !strings.Contains(callResultText(res), "替代方案") {
		t.Fatalf("red line was not refused: isError=%v %q", res.IsError, callResultText(res))
	}
	if _, err := os.Stat(filepath.Join(root, "a.txt")); err == nil {
		t.Fatalf("the refused command touched the workspace")
	}
	sawRedline := false
	for _, e := range audit.Recent(100) {
		if e.Type == audit.TypeRedline && e.Tool == "yy_bash" && e.Action == "refused" && e.Detail == "IRREVERSIBLE_SYSTEM" {
			sawRedline = true
		}
	}
	if !sawRedline {
		t.Errorf("red-line refusal was not audited")
	}
}

// TestToolServerSessionsStayInWorkspace checks a server only lists and reads
// chats recorded in its own workspace.
func TestToolServerSessionsStayInWorkspace(t *testing.T) {
	isolateMCP(t)
	rootA := t.TempDir()
	rootB := t.TempDir()
	writeChat := func(id, cwd string) {
		dir, err := transcript.SessionDir(id)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := transcript.WriteMeta(dir, transcript.Meta{Title: "chat " + id, Cwd: cwd, Turn: 1}); err != nil {
			t.Fatal(err)
		}
	}
	writeChat("chat-a", rootA)
	writeChat("chat-b", rootB)
	writeChat("chat-plain", "")

	srv := NewToolServer(rootA, false)
	cs, ctx := connectServer(t, srv)
	res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "yy_list_sessions"})
	if err != nil || res.IsError {
		t.Fatalf("list sessions: %v %+v", err, res)
	}
	text := callResultText(res)
	if !strings.Contains(text, "chat-a") {
		t.Errorf("workspace chat missing from list: %q", text)
	}
	if strings.Contains(text, "chat-b") || strings.Contains(text, "chat-plain") {
		t.Errorf("a chat outside the workspace was listed: %q", text)
	}
	res, err = cs.CallTool(ctx, &mcp.CallToolParams{Name: "yy_read_session", Arguments: map[string]any{"id": "chat-a"}})
	if err != nil || res.IsError {
		t.Fatalf("read workspace chat: %v %+v", err, res)
	}
	for _, id := range []string{"chat-b", "chat-plain"} {
		res, err = cs.CallTool(ctx, &mcp.CallToolParams{Name: "yy_read_session", Arguments: map[string]any{"id": id}})
		if err != nil || !res.IsError {
			t.Errorf("read %s = %v %+v; want refused", id, err, res)
		}
		if strings.Contains(callResultText(res), "chat") && !strings.Contains(callResultText(res), "not found") {
			t.Errorf("read %s leaked content: %q", id, callResultText(res))
		}
	}
}

// TestToolServerListsChatspaceChatsInDefaultWorkspace checks a server whose
// workspace is the default workspace (~/.yy/workspace) lists and reads the
// chats a desktop starts without a project: they work in their own folder
// under ~/.yy/chatspace (or the legacy ~/.yy/workspaces) named after their
// session id. A folder named for another chat, a folder elsewhere and a chat
// with no folder stay out.
func TestToolServerListsChatspaceChatsInDefaultWorkspace(t *testing.T) {
	isolateMCP(t)
	base, err := yyhome.Dir()
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(base, "workspace")
	if err := os.MkdirAll(root, 0o700); err != nil {
		t.Fatal(err)
	}
	writeChat := func(id, cwd string) {
		dir, err := transcript.SessionDir(id)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := transcript.WriteMeta(dir, transcript.Meta{Title: "chat " + id, Cwd: cwd, Turn: 1}); err != nil {
			t.Fatal(err)
		}
	}
	own := filepath.Join(base, "chatspace", "2026-12-28-hello-"+workspaceShortID("chat-in"))
	legacy := filepath.Join(base, "workspaces", "2026-12-01-old-"+workspaceShortID("chat-old"))
	writeChat("chat-in", own)
	writeChat("chat-old", legacy)
	writeChat("chat-wrong", filepath.Join(base, "chatspace", "2026-12-28-hello-"+workspaceShortID("other")))
	writeChat("chat-out", t.TempDir())
	writeChat("chat-plain", "")

	srv := NewToolServer(root, false)
	cs, ctx := connectServer(t, srv)
	res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "yy_list_sessions"})
	if err != nil || res.IsError {
		t.Fatalf("list sessions: %v %+v", err, res)
	}
	text := callResultText(res)
	for _, want := range []string{"chat-in", "chat-old"} {
		if !strings.Contains(text, want) {
			t.Errorf("chatspace chat %s missing from list: %q", want, text)
		}
	}
	for _, bad := range []string{"chat-wrong", "chat-out", "chat-plain"} {
		if strings.Contains(text, bad) {
			t.Errorf("a chat outside the default workspace was listed: %s in %q", bad, text)
		}
	}
	res, err = cs.CallTool(ctx, &mcp.CallToolParams{Name: "yy_read_session", Arguments: map[string]any{"id": "chat-in"}})
	if err != nil || res.IsError {
		t.Fatalf("read chatspace chat: %v %+v", err, res)
	}
	for _, bad := range []string{"chat-wrong", "chat-out", "chat-plain"} {
		res, err = cs.CallTool(ctx, &mcp.CallToolParams{Name: "yy_read_session", Arguments: map[string]any{"id": bad}})
		if err != nil || !res.IsError || !strings.Contains(callResultText(res), "not found") {
			t.Errorf("read %s = %v %+v; want refused as not found", bad, err, res)
		}
	}

	// The exception belongs to the default workspace alone: a server scoped
	// to another folder does not list them.
	other := NewToolServer(t.TempDir(), false)
	ocs, octx := connectServer(t, other)
	res, err = ocs.CallTool(octx, &mcp.CallToolParams{Name: "yy_list_sessions"})
	if err != nil || res.IsError {
		t.Fatalf("list sessions of other root: %v %+v", err, res)
	}
	if text := callResultText(res); strings.Contains(text, "chat-in") || strings.Contains(text, "chat-old") {
		t.Errorf("a server scoped to another folder listed chatspace chats: %q", text)
	}
}

// TestWorkspaceRootRejectsHomeAndDriveRoot checks the folder check used by
// `yy mcp serve`: home, a parent of home and a drive root are refused.
func TestWorkspaceRootRejectsHomeAndDriveRoot(t *testing.T) {
	home := isolateMCP(t)
	if _, err := workspaceRoot(home); err == nil || !strings.Contains(err.Error(), "home folder") {
		t.Errorf("workspaceRoot(home) = %v; want a home-folder refusal", err)
	}
	parent := filepath.Dir(home)
	if _, err := workspaceRoot(parent); err == nil || !strings.Contains(err.Error(), "home folder") {
		t.Errorf("workspaceRoot(parent of home) = %v; want a refusal", err)
	}
	root := filepath.VolumeName(home) + string(filepath.Separator)
	if _, err := workspaceRoot(root); err == nil || !strings.Contains(err.Error(), "drive root") {
		t.Errorf("workspaceRoot(%q) = %v; want a drive-root refusal", root, err)
	}
	proj := filepath.Join(home, "proj")
	if err := os.MkdirAll(proj, 0o700); err != nil {
		t.Fatal(err)
	}
	if got, err := workspaceRoot(proj); err != nil || got != resolvePath(proj) {
		t.Errorf("workspaceRoot(project) = %q, %v; want %q", got, err, resolvePath(proj))
	}
	// The CLI refuses the same folders before starting the server.
	code, _, errOut := runCLI(t, "serve", "--workspace", home)
	if code != 2 || !strings.Contains(errOut, "home folder") {
		t.Errorf("serve --workspace home = %d, %q; want 2 with home refusal", code, errOut)
	}
	code, _, errOut = runCLI(t, "serve", "--workspace", root)
	if code != 2 || !strings.Contains(errOut, "drive root") {
		t.Errorf("serve --workspace root = %d, %q; want 2 with drive refusal", code, errOut)
	}
	code, out, errOut := runCLI(t, "help")
	if code != 0 || !strings.Contains(out, "--allow-bash") {
		t.Errorf("help does not mention --allow-bash: %q %q", out, errOut)
	}
}

// TestReadSessionHidesContextAndHarness checks yy_read_session shows only
// what the person typed: the <context> block of a first message is dropped
// before truncation (even when it is longer than the 4000-rune cap) and
// harness meter notes are skipped.
func TestReadSessionHidesContextAndHarness(t *testing.T) {
	isolateMCP(t)
	root := t.TempDir()
	dir, err := transcript.SessionDir("chat-ctx")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := transcript.WriteMeta(dir, transcript.Meta{Title: "ctx chat", Cwd: root, Turn: 1}); err != nil {
		t.Fatal(err)
	}
	st, err := transcript.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	answer := message.New(&message.TextContent{Text: "你好！"})
	answer.Role = message.RoleAssistant
	longContext := "<context>\n<memory>" + strings.Repeat("x", 6000) + "</memory>\n</context>\n\n你好"
	st.ReplaceItems([]*message.Message{
		message.NewText(longContext),
		answer,
		message.NewText("[harness] turn 1 | context 5,067 tokens | total in 5,067"),
		message.NewText("再说一次"),
	})
	srv := NewToolServer(root, false)
	cs, ctx := connectServer(t, srv)
	res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "yy_read_session", Arguments: map[string]any{"id": "chat-ctx"}})
	if err != nil || res.IsError {
		t.Fatalf("read session: %v %+v", err, res)
	}
	text := callResultText(res)
	for _, bad := range []string{"<context>", "</context>", "[harness]", "xxxx"} {
		if strings.Contains(text, bad) {
			t.Errorf("yy_read_session leaked %q: %q", bad, text)
		}
	}
	for _, want := range []string{"user: 你好", "assistant: 你好！", "user: 再说一次"} {
		if !strings.Contains(text, want) {
			t.Errorf("yy_read_session lacks %q: %q", want, text)
		}
	}
}

// TestReadSessionHidesExpandedFiles checks yy_read_session shows a user
// message as the person typed it: the file blocks @mentions and attachments
// expand into, and yy's model-only ask-first note after them, are context
// for the model, never the phone's message bubble.
func TestReadSessionHidesExpandedFiles(t *testing.T) {
	isolateMCP(t)
	root := t.TempDir()
	dir, err := transcript.SessionDir("chat-at")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := transcript.WriteMeta(dir, transcript.Meta{Title: "@handover.md", Cwd: root, Turn: 2}); err != nil {
		t.Fatal(err)
	}
	st, err := transcript.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	answer := message.New(&message.TextContent{Text: "这份文档概述了项目状态。"})
	answer.Role = message.RoleAssistant
	handover := "<context>\n<memory>ctx</memory>\n</context>\n\n@handover.md\n\nFile `handover.md`:\n```md\n# Handover\nsecret body\n```\n\n" +
		shown.NotePrefix + "The person sent only the handover document, with no instruction yet."
	withFile := "summarize this\n\nFile `notes.txt`:\n```txt\nsecret notes\n```"
	st.ReplaceItems([]*message.Message{message.NewText(handover), answer, message.NewText(withFile)})
	srv := NewToolServer(root, false)
	cs, ctx := connectServer(t, srv)
	res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "yy_read_session", Arguments: map[string]any{"id": "chat-at"}})
	if err != nil || res.IsError {
		t.Fatalf("read session: %v %+v", err, res)
	}
	text := callResultText(res)
	for _, bad := range []string{"File `handover.md`", "secret body", "# Handover", shown.NotePrefix, "File `notes.txt`", "secret notes"} {
		if strings.Contains(text, bad) {
			t.Errorf("yy_read_session leaked %q: %q", bad, text)
		}
	}
	for _, want := range []string{"user: @handover.md", "assistant: 这份文档概述了项目状态。", "user: summarize this"} {
		if !strings.Contains(text, want) {
			t.Errorf("yy_read_session lacks %q: %q", want, text)
		}
	}
}

// TestReadSessionHidesCompactionSummary checks yy_read_session never hands
// out the compaction summary or its <compaction_archives> pointer: they are
// context for the model, not messages the phone should print.
func TestReadSessionHidesCompactionSummary(t *testing.T) {
	isolateMCP(t)
	root := t.TempDir()
	dir, err := transcript.SessionDir("chat-sum")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := transcript.WriteMeta(dir, transcript.Meta{Title: "sum chat", Cwd: root, Turn: 2}); err != nil {
		t.Fatal(err)
	}
	st, err := transcript.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	summary := message.New(&message.TextContent{Text: "[Summary]\n## Goal\nsecret plan\n\n<compaction_archives>\nOlder messages removed from this chat are archived at:\n- /tmp/archive.md\n</compaction_archives>"})
	summary.Role = message.RoleAssistant
	answer := message.New(&message.TextContent{Text: "继续完成"})
	answer.Role = message.RoleAssistant
	st.ReplaceItems([]*message.Message{
		message.NewText("第一轮"),
		summary,
		answer,
	})
	srv := NewToolServer(root, false)
	cs, ctx := connectServer(t, srv)
	res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "yy_read_session", Arguments: map[string]any{"id": "chat-sum"}})
	if err != nil || res.IsError {
		t.Fatalf("read session: %v %+v", err, res)
	}
	text := callResultText(res)
	for _, bad := range []string{"[Summary]", "secret plan", "compaction_archives", "archive.md"} {
		if strings.Contains(text, bad) {
			t.Errorf("yy_read_session leaked %q: %q", bad, text)
		}
	}
	for _, want := range []string{"user: 第一轮", "assistant: 继续完成"} {
		if !strings.Contains(text, want) {
			t.Errorf("yy_read_session lacks %q: %q", want, text)
		}
	}
}

// TestListSessionsPreviewFailedAndSide checks the trailing columns
// yy_list_sessions adds for the phone cards: the newest visible user text as
// a one-line preview and the failed-turn count, with side chats left out.
// A remote tool server (allSessions) lists chats of other workspaces too but
// still skips side chats.
func TestListSessionsPreviewFailedAndSide(t *testing.T) {
	isolateMCP(t)
	root := t.TempDir()
	other := t.TempDir()
	write := func(id, title, cwd string, side bool, items ...string) {
		dir, err := transcript.SessionDir(id)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := transcript.WriteMeta(dir, transcript.Meta{Title: title, Cwd: cwd, Turn: 2, Side: side}); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "transcript.json"), []byte(`{"items":[`+strings.Join(items, ",")+`]}`), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	user := func(text string) string {
		return `{"role":"user","contents":[{"type":"text","text":` + strconvQuote(text) + `}]}`
	}
	write("chat-ok", "修复登录", root, false,
		user("<context>ctx</context>\n修复登录接口 504\n\nFile `a.txt`:\n```txt\nsecret\n```"),
		user(transcript.FailedTurnMarker+" kept."))
	write("chat-side", "侧聊", root, true, user("side scratch"))
	write("chat-other", "别的工作区", other, false, user("other workspace text"))

	cs, ctx := connectServer(t, NewToolServer(root, false))
	res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "yy_list_sessions"})
	if err != nil || res.IsError {
		t.Fatalf("list sessions: %v %+v", err, res)
	}
	text := callResultText(res)
	var row string
	for _, line := range strings.Split(text, "\n") {
		if strings.HasPrefix(line, "chat-ok\t") {
			row = line
		}
	}
	if row == "" {
		t.Fatalf("chat-ok missing from list: %q", text)
	}
	parts := strings.Split(row, "\t")
	if len(parts) != 6 || parts[4] != "修复登录接口 504" || parts[5] != "1" {
		t.Fatalf("chat-ok row = %q, want 6 columns with preview and 1 failed turn", row)
	}
	if strings.Contains(text, "chat-side") {
		t.Errorf("a side chat was listed: %q", text)
	}
	if strings.Contains(text, "chat-other") {
		t.Errorf("a chat outside the workspace was listed by the stdio server: %q", text)
	}

	// The remote tool server lists every non-side desktop chat.
	rcs, rctx := connectServer(t, NewRemoteToolServer(root, func(string) bool { return true }, nil))
	res, err = rcs.CallTool(rctx, &mcp.CallToolParams{Name: "yy_list_sessions"})
	if err != nil || res.IsError {
		t.Fatalf("remote list sessions: %v %+v", err, res)
	}
	text = callResultText(res)
	if !strings.Contains(text, "chat-other") || strings.Contains(text, "chat-side") {
		t.Fatalf("remote list = %q, want chat-other and no chat-side", text)
	}
}

func strconvQuote(s string) string {
	b, err := json.Marshal(s)
	if err != nil {
		panic(err)
	}
	return string(b)
}
