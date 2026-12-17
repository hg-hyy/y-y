package app

import (
	"context"
	"path/filepath"

	"github.com/microsoft/agent-framework-go/tool"
	"github.com/microsoft/agent-framework-go/tool/functool"

	"yy/internal/tools"
	"yy/internal/yyhome"
)

// runScriptTool is run_script: one read-only JavaScript program over the
// workspace whose printed output is the only thing the model sees. Folding
// many reads, searches and fetches into one call keeps their intermediate
// text out of the transcript and the context window.
func runScriptTool(a *app) tool.Tool {
	return tool.ApprovalRequiredFunc(functool.MustNew(functool.Config{
		Name:        "run_script",
		Description: "Run a read-only JavaScript snippet (read, search, fetch, store, load, print); only its output returns.",
		ArgName:     "script",
	}, func(ctx context.Context, script string) (string, error) {
		ws := a.workspace(ctx)
		env := tools.ScriptEnv{Workspace: ws, StoreDir: scriptStoreDir(ws.Session)}
		if a.cfg.Tools.web() {
			env.Fetch = fetchText
		}
		return toolText(tools.RunScript(ctx, script, env))
	}))
}

// scriptStoreDir is the per-session folder run_script's store/load uses. It
// lives under yy's home folder, out of the workspace, its snapshots and the
// file sandbox.
func scriptStoreDir(session string) string {
	dir, err := yyhome.Dir()
	if err != nil || dir == "" {
		return ""
	}
	if session == "" {
		session = "default"
	}
	return filepath.Join(dir, "script-store", session)
}
