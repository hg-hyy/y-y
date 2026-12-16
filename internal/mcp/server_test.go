package mcp

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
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

// TestToolServerExposesToolsAndSessions checks `yy mcp serve`'s server: an
// external MCP client can list and call yy's workspace tools (sandbox bounded,
// red lines refused) and list chats.
func TestToolServerExposesToolsAndSessions(t *testing.T) {
	home := t.TempDir()
	t.Setenv("USERPROFILE", home)
	t.Setenv("HOME", home)
	t.Setenv("APPDATA", home)
	t.Setenv("XDG_CONFIG_HOME", home)
	root := t.TempDir()
	srv := NewToolServer(root)
	ctx := context.Background()
	st, ct := mcp.NewInMemoryTransports()
	ss, err := srv.Connect(ctx, st, nil)
	if err != nil {
		t.Fatalf("server connect: %v", err)
	}
	defer ss.Close()
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	cs, err := client.Connect(ctx, ct, nil)
	if err != nil {
		t.Fatalf("client connect: %v", err)
	}
	defer cs.Close()

	list, err := cs.ListTools(ctx, nil)
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}
	names := map[string]bool{}
	for _, tl := range list.Tools {
		names[tl.Name] = true
	}
	for _, want := range []string{"yy_read_file", "yy_write_file", "yy_edit_file", "yy_search", "yy_bash", "yy_now", "yy_list_sessions", "yy_read_session"} {
		if !names[want] {
			t.Errorf("tool %s is not offered (have %v)", want, names)
		}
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
	if _, statErr := os.Stat(filepath.Join(filepath.Dir(root), "escape.txt")); statErr == nil {
		t.Fatal("a path outside the workspace was written")
	}

	// bash runs in the workspace; a red-line command is refused.
	res, err = cs.CallTool(ctx, &mcp.CallToolParams{Name: "yy_bash", Arguments: map[string]any{"command": "echo mcp-hello"}})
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
	if _, err := os.Stat(filepath.Join(root, "a.txt")); err != nil {
		t.Fatalf("the refused command touched the workspace: %v", err)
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
}
