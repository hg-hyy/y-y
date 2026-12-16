// The MCP server side: `yy mcp serve` exposes yy's workspace tools and its
// chats to another MCP client over stdio. It is the reverse of the client in
// this package: the person who starts it is intentionally sharing the
// workspace with that client, so the tools run in the workspace folder (the
// file sandbox still keeps them inside it) and bash commands still refuse red
// lines. No approval dialog runs: the client is the person's own program.
package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"yy/internal/policy"
	"yy/internal/sandbox"
	"yy/internal/session"
	"yy/internal/tools"
	"yy/internal/transcript"
)

// NewToolServer builds the MCP server for one workspace folder and the
// person's chats. root defaults to the current folder when empty.
func NewToolServer(root string) *mcp.Server {
	if strings.TrimSpace(root) == "" {
		if wd, err := os.Getwd(); err == nil {
			root = wd
		}
	}
	if abs, err := filepath.Abs(root); err == nil {
		root = abs
	}
	ws := tools.Workspace{
		Root:    root,
		Sandbox: sandbox.WorkspaceWrite,
		History: tools.NewHistory(tools.DefaultHistoryDir()),
	}
	srv := mcp.NewServer(&mcp.Implementation{Name: "yy", Version: "0.1.0"}, nil)

	text := func(s string) *mcp.CallToolResult {
		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: s}}}
	}
	fail := func(err error) *mcp.CallToolResult {
		return &mcp.CallToolResult{IsError: true, Content: []mcp.Content{&mcp.TextContent{Text: err.Error()}}}
	}
	add := func(name, desc string, props map[string]any, fn func(context.Context, json.RawMessage) (string, error)) {
		if props == nil {
			props = map[string]any{}
		}
		srv.AddTool(&mcp.Tool{
			Name:        name,
			Description: desc,
			InputSchema: map[string]any{"type": "object", "properties": props},
		}, func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			out, err := fn(ctx, req.Params.Arguments)
			if err != nil {
				return fail(err), nil
			}
			return text(out), nil
		})
	}

	add("yy_read_file", "Read a text file in the workspace (up to 8000 characters; offset/tail for more).",
		map[string]any{
			"path":   map[string]any{"type": "string"},
			"offset": map[string]any{"type": "integer"},
			"tail":   map[string]any{"type": "integer"},
		}, func(_ context.Context, raw json.RawMessage) (string, error) {
			var in struct {
				Path   string `json:"path"`
				Offset int    `json:"offset"`
				Tail   int    `json:"tail"`
			}
			if err := unmarshalArgs(raw, &in); err != nil {
				return "", err
			}
			return ws.Read(in.Path, in.Offset, in.Tail)
		})

	add("yy_write_file", "Create or overwrite a text file in the workspace.",
		map[string]any{
			"path":    map[string]any{"type": "string"},
			"content": map[string]any{"type": "string"},
		}, func(_ context.Context, raw json.RawMessage) (string, error) {
			var in struct {
				Path    string `json:"path"`
				Content string `json:"content"`
			}
			if err := unmarshalArgs(raw, &in); err != nil {
				return "", err
			}
			return ws.Write(in.Path, in.Content)
		})

	add("yy_edit_file", "Replace exact old_text with new_text in an existing file in the workspace.",
		map[string]any{
			"path":        map[string]any{"type": "string"},
			"old_text":    map[string]any{"type": "string"},
			"new_text":    map[string]any{"type": "string"},
			"replace_all": map[string]any{"type": "boolean"},
		}, func(_ context.Context, raw json.RawMessage) (string, error) {
			var in struct {
				Path       string `json:"path"`
				OldText    string `json:"old_text"`
				NewText    string `json:"new_text"`
				ReplaceAll bool   `json:"replace_all"`
			}
			if err := unmarshalArgs(raw, &in); err != nil {
				return "", err
			}
			return ws.Edit(in.Path, in.OldText, in.NewText, in.ReplaceAll)
		})

	add("yy_search", "Search the workspace with ripgrep and return file:line:text matches.",
		map[string]any{
			"pattern":     map[string]any{"type": "string"},
			"path":        map[string]any{"type": "string"},
			"glob":        map[string]any{"type": "string"},
			"ignore_case": map[string]any{"type": "boolean"},
			"max_results": map[string]any{"type": "integer"},
		}, func(ctx context.Context, raw json.RawMessage) (string, error) {
			var in tools.RGInput
			if err := unmarshalArgs(raw, &in); err != nil {
				return "", err
			}
			return ws.Search(ctx, in)
		})

	add("yy_bash", "Run a shell command in the workspace folder and return its output and exit code. Red-line commands are refused.",
		map[string]any{
			"command":   map[string]any{"type": "string"},
			"timeout_s": map[string]any{"type": "integer"},
		}, func(ctx context.Context, raw json.RawMessage) (string, error) {
			var in struct {
				Command  string `json:"command"`
				TimeoutS int    `json:"timeout_s"`
			}
			if err := unmarshalArgs(raw, &in); err != nil {
				return "", err
			}
			args, _ := json.Marshal(map[string]string{"command": in.Command})
			if p := policy.Explain("bash", string(args)); p != nil {
				return "", errors.New(p.Refusal())
			}
			sh, err := tools.FindShell("")
			if err != nil {
				return "", err
			}
			timeout := tools.DefaultTimeout
			if in.TimeoutS > 0 {
				timeout = time.Duration(in.TimeoutS) * time.Second
			}
			res, err := sh.Exec(ctx, tools.ShellRun{Command: in.Command, Dir: root, Timeout: timeout, MaxChars: tools.DefaultOutputMaxChars})
			if err != nil {
				return "", err
			}
			return tools.FormatShellResult(res, timeout, tools.DefaultOutputMaxChars), nil
		})

	add("yy_now", "Return the current local date, time, weekday and UTC offset.", nil,
		func(_ context.Context, _ json.RawMessage) (string, error) {
			now := time.Now()
			_, off := now.Zone()
			sign := "+"
			if off < 0 {
				sign = "-"
				off = -off
			}
			return fmt.Sprintf("%s (%s, UTC%s%02d:%02d)", now.Format("2006-01-02 15:04:05"), now.Weekday(), sign, off/3600, (off%3600)/60), nil
		})

	add("yy_list_sessions", "List yy chats: id, title, updated time and turn count.", nil,
		func(_ context.Context, _ json.RawMessage) (string, error) {
			root, err := transcript.RootDir()
			if err != nil {
				return "", err
			}
			infos, err := session.List(root)
			if err != nil {
				return "", err
			}
			if len(infos) == 0 {
				return "No chats yet.", nil
			}
			var b strings.Builder
			for i, info := range infos {
				if i >= 100 {
					break
				}
				updated := info.Meta.UpdatedAt
				if updated.IsZero() {
					updated = info.Meta.CreatedAt
				}
				fmt.Fprintf(&b, "%s\t%s\t%s\t%d turns\n", info.ID, sessionTitleLine(info.Meta.Title), updated.Format("2006-01-02 15:04"), info.Meta.Turn)
			}
			return strings.TrimRight(b.String(), "\n"), nil
		})

	add("yy_read_session", "Read the newest messages of one yy chat by id (text of each message, capped).",
		map[string]any{
			"id":    map[string]any{"type": "string"},
			"limit": map[string]any{"type": "integer"},
		}, func(_ context.Context, raw json.RawMessage) (string, error) {
			var in struct {
				ID    string `json:"id"`
				Limit int    `json:"limit"`
			}
			if err := unmarshalArgs(raw, &in); err != nil {
				return "", err
			}
			if !validSessionID(in.ID) {
				return "", errors.New("bad session id")
			}
			dir, err := transcript.SessionDir(in.ID)
			if err != nil {
				return "", err
			}
			st, err := transcript.Open(dir)
			if err != nil {
				return "", err
			}
			items := st.ItemsCopy()
			limit := in.Limit
			if limit <= 0 {
				limit = 20
			}
			if limit > 100 {
				limit = 100
			}
			if len(items) > limit {
				items = items[len(items)-limit:]
			}
			var b strings.Builder
			for _, m := range items {
				if m == nil {
					continue
				}
				text := strings.TrimSpace(m.Contents.Text())
				if text == "" {
					continue
				}
				fmt.Fprintf(&b, "%s: %s\n", m.Role, tools.TruncateMiddle(text, 4000))
			}
			if b.Len() == 0 {
				return "This chat has no text messages yet.", nil
			}
			return strings.TrimRight(b.String(), "\n"), nil
		})
	return srv
}

func unmarshalArgs(raw json.RawMessage, v any) error {
	if len(raw) == 0 {
		return nil
	}
	if err := json.Unmarshal(raw, v); err != nil {
		return fmt.Errorf("bad arguments: %w", err)
	}
	return nil
}

func validSessionID(id string) bool {
	if id == "" || id == "." || id == ".." || strings.ContainsAny(id, `/\:`) {
		return false
	}
	clean := filepath.Clean(id)
	return clean == id && !filepath.IsAbs(clean)
}

func sessionTitleLine(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > 60 {
		return string(r[:60]) + "…"
	}
	return s
}
