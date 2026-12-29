package archtest

import (
	"context"
	"go/ast"
	"go/token"
	"os"
	"strings"
	"testing"

	"github.com/microsoft/agent-framework-go/message"
	gomcp "github.com/modelcontextprotocol/go-sdk/mcp"

	"yy/internal/mcp"
	"yy/internal/remoteclient"
	"yy/internal/shown"
	"yy/internal/transcript"
)

// TestInternalContextMarkersAreCentralized keeps the compaction summary and
// archive markers defined in internal/shown: a production file elsewhere that
// spells one out would be a second, incomplete filter, so it must call shown
// instead. internal/compact produces the markers and summaryedit/contextdetail
// deliberately edit or preview the raw summary.
func TestInternalContextMarkersAreCentralized(t *testing.T) {
	allowed := []string{
		"internal/shown/",
		"internal/compact/",
		"internal/app/summaryedit.go",
		"internal/app/contextdetail.go",
	}
	markers := []string{shown.SummaryTag, shown.ArchiveTag, shown.FollowUpMarker, shown.NotePrefix}
	walkProdGoFiles(t, func(f prodGoFile) {
		for _, prefix := range allowed {
			if strings.HasPrefix(f.rel, prefix) {
				return
			}
		}
		ast.Inspect(f.file, func(n ast.Node) bool {
			lit, ok := n.(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING {
				return true
			}
			for _, m := range markers {
				if strings.Contains(lit.Value, m) {
					t.Errorf("%s: %s is spelled out outside internal/shown; use shown.IsSummary or shown.StripArchive", f.rel, m)
				}
			}
			return true
		})
	})
}

// TestPhoneReadPathHidesCompactionContext is the end-to-end gate for what the
// phone shows of a compacted chat: yy_read_session's answer goes through
// remoteclient.ParseMessages, the parser the phone uses, and neither the
// compaction summary nor its archive pointer may come out. It lives in the
// archtest suite, which every fast check runs, so a new internal context kind
// reaching the phone fails here even when no per-exit test was added.
func TestPhoneReadPathHidesCompactionContext(t *testing.T) {
	home := t.TempDir()
	for _, k := range []string{"USERPROFILE", "HOME", "APPDATA", "XDG_CONFIG_HOME", "LOCALAPPDATA", "XDG_CACHE_HOME"} {
		t.Setenv(k, home)
	}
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
	answer := message.New(&message.TextContent{Text: "继续完成\n\n" + shown.FollowUpMarker + "\n- 再跑一遍测试\n- 提交改动"})
	answer.Role = message.RoleAssistant
	if err := st.ReplaceItems([]*message.Message{message.NewText("第一轮"), summary, answer}); err != nil {
		t.Fatal(err)
	}

	ctx := context.Background()
	st1, ct1 := gomcp.NewInMemoryTransports()
	srv := mcp.NewToolServer(root, false)
	ss, err := srv.Connect(ctx, st1, nil)
	if err != nil {
		t.Fatalf("server connect: %v", err)
	}
	t.Cleanup(func() { _ = ss.Close() })
	client := gomcp.NewClient(&gomcp.Implementation{Name: "gate", Version: "1"}, nil)
	cs, err := client.Connect(ctx, ct1, nil)
	if err != nil {
		t.Fatalf("client connect: %v", err)
	}
	t.Cleanup(func() { _ = cs.Close() })
	res, err := cs.CallTool(ctx, &gomcp.CallToolParams{Name: "yy_read_session", Arguments: map[string]any{"id": "chat-sum"}})
	if err != nil || res.IsError {
		t.Fatalf("read session: %v %+v", err, res)
	}
	var b strings.Builder
	for _, c := range res.Content {
		if tc, ok := c.(*gomcp.TextContent); ok {
			b.WriteString(tc.Text)
		}
	}
	msgs := remoteclient.ParseMessages(b.String())
	if len(msgs) != 2 || msgs[0].Role != "user" || msgs[0].Text != "第一轮" || msgs[1].Role != "assistant" || msgs[1].Text != "继续完成" {
		t.Fatalf("phone read path messages = %+v (session answer %q)", msgs, b.String())
	}
	for _, m := range msgs {
		for _, bad := range []string{"[Summary]", "secret plan", "compaction_archives", "archive.md", shown.FollowUpMarker, "再跑一遍测试", "提交改动"} {
			if strings.Contains(m.Text, bad) {
				t.Errorf("phone read path leaked %q: %+v", bad, msgs)
			}
		}
	}
}

// TestPhoneReadPathHidesExpandedFiles is the end-to-end gate for what the
// phone shows of a chat whose message mentioned a file with @: the prompt
// stored in the transcript carries the expanded file blocks and, for a
// handover-only message, yy's ask-first note. yy_read_session's answer goes
// through remoteclient.ParseMessages, the parser the phone uses, and only
// what the person typed may come out, so the phone never prints the file
// contents as their message.
func TestPhoneReadPathHidesExpandedFiles(t *testing.T) {
	home := t.TempDir()
	for _, k := range []string{"USERPROFILE", "HOME", "APPDATA", "XDG_CONFIG_HOME", "LOCALAPPDATA", "XDG_CACHE_HOME"} {
		t.Setenv(k, home)
	}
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
	handover := "<context>\n<environment>\ncwd: /tmp\n</environment>\n</context>\n\n" +
		"@handover.md\n\nFile `handover.md`:\n```md\n# Handover\nsecret handover body\n```\n\n" +
		shown.NotePrefix + "The person sent only the handover document, with no instruction yet."
	reply := message.New(&message.TextContent{Text: "这份 handover 文档概述了项目状态。"})
	reply.Role = message.RoleAssistant
	withFile := "summarize this\n\nFile `notes.txt`:\n```txt\nsecret notes\n```"
	if err := st.ReplaceItems([]*message.Message{message.NewText(handover), reply, message.NewText(withFile)}); err != nil {
		t.Fatal(err)
	}

	ctx := context.Background()
	st1, ct1 := gomcp.NewInMemoryTransports()
	srv := mcp.NewToolServer(root, false)
	ss, err := srv.Connect(ctx, st1, nil)
	if err != nil {
		t.Fatalf("server connect: %v", err)
	}
	t.Cleanup(func() { _ = ss.Close() })
	client := gomcp.NewClient(&gomcp.Implementation{Name: "gate", Version: "1"}, nil)
	cs, err := client.Connect(ctx, ct1, nil)
	if err != nil {
		t.Fatalf("client connect: %v", err)
	}
	t.Cleanup(func() { _ = cs.Close() })
	res, err := cs.CallTool(ctx, &gomcp.CallToolParams{Name: "yy_read_session", Arguments: map[string]any{"id": "chat-at"}})
	if err != nil || res.IsError {
		t.Fatalf("read session: %v %+v", err, res)
	}
	var b strings.Builder
	for _, c := range res.Content {
		if tc, ok := c.(*gomcp.TextContent); ok {
			b.WriteString(tc.Text)
		}
	}
	msgs := remoteclient.ParseMessages(b.String())
	if len(msgs) != 3 || msgs[0].Role != "user" || msgs[0].Text != "@handover.md" ||
		msgs[1].Role != "assistant" || msgs[1].Text != "这份 handover 文档概述了项目状态。" ||
		msgs[2].Role != "user" || msgs[2].Text != "summarize this" {
		t.Fatalf("phone read path messages = %+v (session answer %q)", msgs, b.String())
	}
	for _, m := range msgs {
		for _, bad := range []string{"File `handover.md`", "secret handover body", "File `notes.txt`", "secret notes", shown.NotePrefix, "# Handover"} {
			if strings.Contains(m.Text, bad) {
				t.Errorf("phone read path leaked %q: %+v", bad, msgs)
			}
		}
	}
}
