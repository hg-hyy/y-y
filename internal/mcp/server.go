// The MCP server side: `yy mcp serve` exposes yy's workspace tools and its
// chats to another MCP client over stdio. It is the reverse of the client in
// this package: the person who starts it is intentionally sharing one project
// folder with that client, so file tools stay inside it (sandbox
// workspace_write) and shell commands are only offered with --allow-bash and
// still refuse red lines. Chats are limited to those recorded in the
// workspace, and every call is written to the audit trail. No approval dialog
// runs: the client is the person's own program. Only stdio is served; adding
// an HTTP listener later must bring authentication with it.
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

	"yy/internal/audit"
	"yy/internal/guard"
	"yy/internal/policy"
	"yy/internal/sandbox"
	"yy/internal/session"
	"yy/internal/shown"
	"yy/internal/tools"
	"yy/internal/transcript"
)

// NewToolServer builds the MCP server for one workspace folder and the
// person's chats. root defaults to the current folder when empty. yy_bash is
// only offered when allowBash is set.
func NewToolServer(root string, allowBash bool) *mcp.Server {
	return newToolServer(root, allowBash, nil, nil, false)
}

// NewRemoteToolServer builds the tool server for a paired remote device:
// allow is checked at registration and again on every call, so narrowing
// scopes takes effect on existing sessions; runBash runs a remote yy_bash
// command with approval and the OS sandbox. Unlike the stdio server, it lists
// and reads every chat on the desktop: the paired phone is a read-only view
// of the person's chats, while files and shell stay inside the remote
// workspace.
func NewRemoteToolServer(root string, allow func(tool string) bool, runBash func(context.Context, string, int) (string, error)) *mcp.Server {
	return newToolServer(root, false, allow, runBash, true)
}

func newToolServer(root string, allowBash bool, allow func(string) bool, runBash func(context.Context, string, int) (string, error), allSessions bool) *mcp.Server {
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
	auditMCP(audit.TypeTool, "mcp_serve", "start", fmt.Sprintf("workspace %s, bash %v", root, allowBash))

	text := func(s string) *mcp.CallToolResult {
		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: s}}}
	}
	fail := func(err error) *mcp.CallToolResult {
		return &mcp.CallToolResult{IsError: true, Content: []mcp.Content{&mcp.TextContent{Text: err.Error()}}}
	}
	add := func(name, desc string, props map[string]any, fn func(context.Context, json.RawMessage) (string, error)) {
		if allow != nil && !allow(name) {
			return
		}
		if props == nil {
			props = map[string]any{}
		}
		srv.AddTool(&mcp.Tool{
			Name:        name,
			Description: desc,
			InputSchema: map[string]any{"type": "object", "properties": props},
		}, func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			if allow != nil && !allow(name) {
				auditMCP(audit.TypeTool, name, "refused", "scope removed after session start")
				return fail(errors.New("tool is not allowed by the device's current scopes")), nil
			}
			detail := mcpCallDetail(name, req.Params.Arguments)
			out, err := fn(ctx, req.Params.Arguments)
			if err != nil {
				auditMCP(audit.TypeTool, name, "failed", detail+" · "+err.Error())
				return fail(err), nil
			}
			auditMCP(audit.TypeTool, name, "invoked", detail)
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

	if allowBash || (allow != nil && allow("yy_bash")) {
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
				if runBash != nil {
					return runBash(ctx, in.Command, in.TimeoutS)
				}
				args, _ := json.Marshal(map[string]string{"command": in.Command})
				if p := policy.Explain("bash", string(args)); p != nil {
					auditMCP(audit.TypeRedline, "yy_bash", "refused", p.Code)
					return "", errors.New(p.Refusal())
				}
				sh, err := tools.FindShell("")
				if err != nil {
					return "", err
				}
				timeout := tools.TimeoutFromSeconds(in.TimeoutS)
				res, err := sh.Exec(ctx, tools.ShellRun{
					Command:      in.Command,
					Dir:          root,
					Timeout:      timeout,
					MaxChars:     tools.DefaultOutputMaxChars,
					BlockProgram: guard.ProgramBlocker(),
				})
				if err != nil {
					return "", err
				}
				for _, program := range res.Blocked {
					auditMCP(audit.TypeFile, "yy_bash", "refused", "the program "+program+" is blocked by the program blacklist")
				}
				return tools.FormatShellResult(res, timeout, tools.DefaultOutputMaxChars), nil
			})
	}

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
			rootDir, err := transcript.RootDir()
			if err != nil {
				return "", err
			}
			infos, err := session.List(rootDir)
			if err != nil {
				return "", err
			}
			var b strings.Builder
			shown := 0
			for _, info := range infos {
				if !allSessions && !sessionInWorkspace(info.ID, info.Meta, root) {
					continue
				}
				if shown >= 100 {
					break
				}
				shown++
				updated := info.Meta.UpdatedAt
				if updated.IsZero() {
					updated = info.Meta.CreatedAt
				}
				fmt.Fprintf(&b, "%s\t%s\t%s\t%d turns\n", info.ID, sessionTitleLine(info.Meta.Title), updated.Format("2006-01-02 15:04"), info.Meta.Turn)
			}
			if shown == 0 {
				if allSessions {
					return "No chats yet.", nil
				}
				return "No chats in this workspace yet.", nil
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
			meta, err := session.Read(dir)
			if err != nil {
				return "", errors.New("chat not found in this workspace")
			}
			if !allSessions && !sessionInWorkspace(in.ID, meta, root) {
				return "", errors.New("chat not found in this workspace")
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
				// The compaction summary and its <compaction_archives>
				// pointer are context for the model, not a reply to show on
				// the phone: internal/shown holds the one filter.
				if string(m.Role) == "assistant" {
					text = shown.AssistantText(text)
					if text == "" {
						continue
					}
				}
				if string(m.Role) == "user" {
					// Harness notes and the <context> block a first message
					// carries are not what the person said: drop them before
					// truncating, so a long block can never push the real
					// message out or leave an unclosed <context> behind.
					if strings.HasPrefix(text, "[harness] ") {
						continue
					}
					text = strings.TrimSpace(stripSessionContext(text))
					if text == "" {
						continue
					}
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

// stripSessionContext drops the <context> block a chat's first user message
// carries, leaving what the person typed.
func stripSessionContext(text string) string {
	if !strings.HasPrefix(text, "<context>") {
		return text
	}
	const end = "</context>"
	if i := strings.Index(text, end); i >= 0 {
		return strings.TrimLeft(text[i+len(end):], "\r\n")
	}
	return ""
}
