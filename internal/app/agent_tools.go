// The tools the model may call, and the surface switches that decide which
// of them are mounted this session.
package app

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/microsoft/agent-framework-go/tool"
	"github.com/microsoft/agent-framework-go/tool/functool"

	"yy/internal/approval"
	"yy/internal/audit"
	"yy/internal/desktop"
	"yy/internal/runtime"
	"yy/internal/tools"
	"yy/internal/toolsurface"
)

// surfaceOptions is the tool surface this session offers: the config's group
// switches, whether this platform has the desktop tools, and whether the MCP
// gateway is mounted.
func (a *app) surfaceOptions() toolsurface.Options {
	return a.cfgCopy().surfaceOptions(desktop.Supported(), a.requestToolsOn())
}

// toolsOn reports whether the tool surface enables the named tool.
func (a *app) toolsOn(name string) bool {
	for _, t := range toolsurface.Enabled(a.surfaceOptions()) {
		if t == name {
			return true
		}
	}
	return false
}

// requestToolsOn reports whether request_tools is mounted with the MCP
// servers' tools: plan and grill mode start no MCP server, and without a
// configured, mounted server there is nothing to request.
func (a *app) requestToolsOn() bool {
	cfg := a.cfgCopy()
	return !a.readOnlyOn() && cfg.MCP.mountTools() && len(enabledMCPServers(cfg.MCPServers)) > 0
}

// planOn reports whether the session-only read-only plan mode is on.
func (a *app) planOn() bool {
	return a.planMode != nil && a.planMode.Peek()
}

// planTools are the read-only tools plan mode mounts.
func (a *app) planTools() []tool.Tool {
	list := []tool.Tool{
		tool.ApprovalRequiredFunc(functool.MustNew(functool.Config{
			Name:        "read_file",
			Description: "Read a text file in the workspace, up to 8000 chars; use offset or tail.",
		}, func(ctx context.Context, in tools.ReadInput) (string, error) {
			return a.readFile(ctx, in)
		})),
		functool.MustNew(functool.Config{
			Name:        "open_artifact",
			Description: "Show a workspace file you wrote in yy's side panel: HTML and SVG open in the untrusted preview, Markdown and other text in the editor. Interactive HTML can call yy.send(text) to post a message back to its chat.",
		}, func(ctx context.Context, in tools.OpenArtifactInput) (string, error) {
			return a.openArtifactPath(ctx, in.Path)
		}),
		functool.MustNew(functool.Config{
			Name:        "calculate",
			Description: "Evaluate an arithmetic expression and return the number.",
			ArgName:     "expression",
		}, func(ctx context.Context, expression string) (string, error) {
			v, err := eval(expression)
			if err != nil {
				return toolText("", err)
			}
			return fmt.Sprintf("%s = %s", strings.TrimSpace(expression), formatNumber(v)), nil
		}),
		tool.ApprovalRequiredFunc(functool.MustNew(functool.Config{
			Name:        "rg",
			Description: "Search the workspace with ripgrep (file:line:text).",
		}, func(ctx context.Context, in tools.RGInput) (string, error) {
			return toolText(a.workspace(ctx).Search(ctx, in))
		})),
		a.searchChatsTool(),
	}
	if a.toolsOn("fetch_url") {
		list = append(list,
			tool.ApprovalRequiredFunc(functool.MustNew(functool.Config{
				Name:        "fetch_url",
				Description: "Read the text of an http/https page or text file.",
				ArgName:     "url",
			}, func(ctx context.Context, url string) (string, error) {
				if a.approval != nil && a.mode() == approval.Unsafe {
					ctx = runtime.WithFetchAskAllowed(ctx)
				}
				return toolText(fetchText(ctx, url))
			})),
			tool.ApprovalRequiredFunc(functool.MustNew(functool.Config{
				Name:        "web_search",
				Description: "Search the web; return titles, URLs and snippets.",
			}, func(ctx context.Context, in tools.SearchInput) (string, error) {
				return toolText(webSearch(ctx, in.Query, in.MaxResults))
			})),
		)
	}
	list = append(list, functool.MustNew(functool.Config{
		Name:        "now",
		Description: "Return the current local date, time and UTC offset.",
	}, func(ctx context.Context, _ struct{}) (string, error) {
		return nowText(time.Now()), nil
	}), functool.MustNew(functool.Config{
		Name:        "ask_user",
		Description: "Ask the user; options become buttons and they can type their own answer. Pass several questions in questions to show them as steps with back and next navigation.",
	}, func(ctx context.Context, in tools.AskUserInput) (string, error) {
		return a.askUser(ctx, in)
	}))
	if a.toolsOn("memory_read") {
		list = append(list, a.memoryReadTools()...)
		list = append(list, a.worklogReadTools()...)
	}
	return list
}

// readFile runs read_file and, when the read succeeds, records the path in
// the chat's read set so write_file may later overwrite that file without
// being refused as a blind overwrite. A failed read records nothing; a
// refusal for being outside the workspace carries the next step the model can
// tell the person.
func (a *app) readFile(ctx context.Context, in tools.ReadInput) (string, error) {
	ws := a.workspace(ctx)
	out, err := ws.Read(in.Path, in.Offset, in.Tail)
	if err == nil {
		ws.MarkRead(in.Path)
	}
	return a.readResult(ctx, in.Path, out, err)
}

// toolsMinimal reports whether only the basic tools are mounted: read_file,
// write_file, edit_file, bash and rg. Unsafe mode always mounts them, and
// /tools on does for the session.
func (a *app) toolsMinimal() bool {
	if a.approval != nil && a.mode() == approval.Unsafe {
		return true
	}
	return a.toolsOnly != nil && a.toolsOnly.Peek()
}

// tools are the functions the model may call. Tools that write, execute or
// reach the network are marked approval-required: the approval middleware
// decides from the mode whether they run on their own or ask the user first.
// The tools themselves do no policy checks; the guard and the approval flow
// stand in front of them.
func (a *app) tools() []tool.Tool {
	if a.readOnlyOn() && !a.toolsMinimal() {
		return a.planTools()
	}
	list := []tool.Tool{
		tool.ApprovalRequiredFunc(functool.MustNew(functool.Config{
			Name:        "read_file",
			Description: "Read a text file in the workspace, up to 8000 chars; use offset or tail.",
		}, func(ctx context.Context, in tools.ReadInput) (string, error) {
			return a.readFile(ctx, in)
		})),
		tool.ApprovalRequiredFunc(functool.MustNew(functool.Config{
			Name:        "write_file",
			Description: "Create or overwrite a workspace text file with the given content.",
		}, func(ctx context.Context, in tools.WriteInput) (string, error) {
			ws := a.workspace(ctx)
			out, err := ws.Write(in.Path, in.Content)
			if err == nil {
				// A file this chat wrote is known to it, so a later write
				// to the same path is not a blind overwrite.
				ws.MarkRead(in.Path)
				a.auditEvent(ctx, audit.TypeFile, "write_file", "write", in.Path)
				a.reportArtifact(ctx, "write_file", in.Path, in.Content, out, ws.Root)
			} else if errors.Is(err, tools.ErrUnreadOverwrite) {
				// The model tried to overwrite a file this chat never read:
				// the write is refused, and the audit trail keeps the path.
				a.auditEvent(ctx, audit.TypeFile, "write_file", "refused", in.Path)
			}
			return a.writeResult(ctx, "write_file", in.Path, out, err)
		})),
		tool.ApprovalRequiredFunc(functool.MustNew(functool.Config{
			Name:        "edit_file",
			Description: "Replace exact old_text with new_text in a workspace file (backup first).",
		}, func(ctx context.Context, in tools.EditInput) (string, error) {
			ws := a.workspace(ctx)
			out, err := ws.Edit(in.Path, in.OldText, in.NewText, in.ReplaceAll)
			if err == nil {
				ws.MarkRead(in.Path)
				a.auditEvent(ctx, audit.TypeFile, "edit_file", "edit", in.Path)
				a.reportArtifact(ctx, "edit_file", in.Path, "", out, ws.Root)
			}
			return a.writeResult(ctx, "edit_file", in.Path, out, err)
		})),
		tool.ApprovalRequiredFunc(functool.MustNew(functool.Config{
			Name:        "bash",
			Description: "Run a shell command in the workspace; return output and exit code.",
		}, func(ctx context.Context, in tools.BashInput) (string, error) {
			return a.runBash(ctx, in)
		})),
		functool.MustNew(functool.Config{
			Name:        "open_artifact",
			Description: "Show a workspace file you wrote in yy's side panel: HTML and SVG open in the untrusted preview, Markdown and other text in the editor. Interactive HTML can call yy.send(text) to post a message back to its chat.",
		}, func(ctx context.Context, in tools.OpenArtifactInput) (string, error) {
			return a.openArtifactPath(ctx, in.Path)
		}),
		functool.MustNew(functool.Config{
			Name:        "calculate",
			Description: "Evaluate an arithmetic expression and return the number.",
			ArgName:     "expression",
		}, func(ctx context.Context, expression string) (string, error) {
			v, err := eval(expression)
			if err != nil {
				return toolText("", err)
			}
			return fmt.Sprintf("%s = %s", strings.TrimSpace(expression), formatNumber(v)), nil
		}),
		tool.ApprovalRequiredFunc(functool.MustNew(functool.Config{
			Name:        "rg",
			Description: "Search the workspace with ripgrep (file:line:text).",
		}, func(ctx context.Context, in tools.RGInput) (string, error) {
			return toolText(a.workspace(ctx).Search(ctx, in))
		})),
		a.searchChatsTool(),
	}
	if a.toolsMinimal() {
		// Basic tools only: read_file, write_file, edit_file, bash and rg.
		// rg is made after open_artifact and calculate, so it is picked out
		// by its place in the list rather than cut off with the first four.
		return []tool.Tool{list[0], list[1], list[2], list[3], list[6]}
	}
	if a.toolsOn("fetch_url") {
		list = append(list,
			tool.ApprovalRequiredFunc(functool.MustNew(functool.Config{
				Name:        "fetch_url",
				Description: "Read the text of an http/https page or text file.",
				ArgName:     "url",
			}, func(ctx context.Context, url string) (string, error) {
				if a.approval != nil && a.mode() == approval.Unsafe {
					ctx = runtime.WithFetchAskAllowed(ctx)
				}
				return toolText(fetchText(ctx, url))
			})),
			tool.ApprovalRequiredFunc(functool.MustNew(functool.Config{
				Name:        "web_search",
				Description: "Search the web; return titles, URLs and snippets.",
			}, func(ctx context.Context, in tools.SearchInput) (string, error) {
				return toolText(webSearch(ctx, in.Query, in.MaxResults))
			})),
		)
	}
	if a.toolsOn("browser_open") {
		list = append(list,
			tool.ApprovalRequiredFunc(functool.MustNew(functool.Config{
				Name:        "browser_open",
				Description: "Open a URL or local HTML file in the right-panel browser and wait.",
			}, func(ctx context.Context, in tools.BrowserOpenInput) (string, error) {
				return a.browserOpen(ctx, in)
			})),
			tool.ApprovalRequiredFunc(functool.MustNew(functool.Config{
				Name:        "browser_snapshot",
				Description: "Read the right-panel page: title, URL, text, numbered elements.",
			}, func(ctx context.Context, in tools.BrowserSnapshotInput) (string, error) {
				return a.browserSnapshot(ctx, in)
			})),
			browserScreenshotTool(a),
			tool.ApprovalRequiredFunc(functool.MustNew(functool.Config{
				Name:        "browser_click",
				Description: "Click an element by snapshot ref or CSS selector.",
			}, func(ctx context.Context, in tools.BrowserClickInput) (string, error) {
				return a.browserClick(ctx, in)
			})),
			tool.ApprovalRequiredFunc(functool.MustNew(functool.Config{
				Name:        "browser_type",
				Description: "Type text into a page input; optionally press Enter.",
			}, func(ctx context.Context, in tools.BrowserTypeInput) (string, error) {
				return a.browserType(ctx, in)
			})),
			tool.ApprovalRequiredFunc(functool.MustNew(functool.Config{
				Name:        "browser_eval",
				Description: "Run JavaScript in the right-panel page and return its result.",
			}, func(ctx context.Context, in tools.BrowserEvalInput) (string, error) {
				return a.browserEval(ctx, in)
			})),
		)
	}
	if a.toolsOn("desktop_screenshot") {
		list = append(list, desktopTools(a)...)
	}
	if a.toolsOn("run_script") {
		list = append(list, runScriptTool(a))
	}
	if a.toolsOn("memory_read") {
		list = append(list, a.memoryTools()...)
		list = append(list, a.worklogTools()...)
	}
	list = append(list, functool.MustNew(functool.Config{
		Name:        "now",
		Description: "Return the current local date, time and UTC offset.",
	}, func(ctx context.Context, _ struct{}) (string, error) {
		return nowText(time.Now()), nil
	}))
	if a.toolsOn("ssh") {
		list = append(list, tool.ApprovalRequiredFunc(functool.MustNew(functool.Config{
			Name:        "ssh",
			Description: "Run a shell command on a remote host over SSH (host key checked).",
		}, func(ctx context.Context, in tools.SSHInput) (string, error) {
			return a.runSSH(ctx, in)
		})))
	}
	if a.toolsOn("ssh_file") {
		list = append(list, tool.ApprovalRequiredFunc(functool.MustNew(functool.Config{
			Name:        "ssh_file",
			Description: "Read, write or list a remote path over SFTP (op: read/write/list).",
		}, func(ctx context.Context, in tools.SSHFileInput) (string, error) {
			return toolText(tools.RunSSHFile(ctx, in))
		})))
	}
	list = append(list, functool.MustNew(functool.Config{
		Name:        "ask_user",
		Description: "Ask the user; options become buttons and they can type their own answer. Pass several questions in questions to show them as steps with back and next navigation.",
	}, func(ctx context.Context, in tools.AskUserInput) (string, error) {
		return a.askUser(ctx, in)
	}))
	if a.toolsOn("skill_install") {
		list = append(list, tool.ApprovalRequiredFunc(functool.MustNew(functool.Config{
			Name:        "skill_install",
			Description: "Install a skill from SKILL.md text into the user's skills folder.",
		}, func(ctx context.Context, in tools.SkillInstallInput) (string, error) {
			return a.skillInstall(in)
		})))
	}
	if a.toolsOn("mcp_add") {
		list = append(list, tool.ApprovalRequiredFunc(functool.MustNew(functool.Config{
			Name:        "mcp_add",
			Description: "Add a stdio or HTTP MCP server to config.json (replaces same name).",
		}, func(ctx context.Context, in tools.MCPAddInput) (string, error) {
			return a.mcpAdd(in)
		})))
	}
	if a.toolsOn("research") {
		list = append(list, a.researchTool(), a.fanoutTool())
	}
	if a.toolsOn("library_add") {
		list = append(list, a.libraryTools()...)
	}
	list = append(list, a.asyncTools()...)
	return list
}
