package app

import (
	"context"
	"os"
	"path/filepath"

	"github.com/microsoft/agent-framework-go/tool"
	"github.com/microsoft/agent-framework-go/tool/functool"

	"yy/internal/applog"
	"yy/internal/runtime"
	"yy/internal/tools"
	"yy/internal/transcript"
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
		env := tools.ScriptEnv{
			Workspace: ws,
			StoreDir:  scriptStoreDir(ws.Session),
			SaveLongOutput: func(full, out string) string {
				return a.saveLongOutput(ctx, "script", full, out, tools.ScriptMaxOutput)
			},
		}
		if a.cfgCopy().Tools.web() {
			env.Fetch = func(ctx context.Context, rawURL string) (string, error) {
				// Script fetches have no per-URL approval dialog: never let
				// the outer run_script approval allow an "ask" URL inside it.
				return fetchText(runtime.WithFetchAskPromptRequired(ctx), rawURL)
			}
		}
		return toolText(tools.RunScript(ctx, script, env))
	}))
}

// scriptStoreRoot is the folder holding every chat's run_script store.
func scriptStoreRoot() string {
	dir, err := yyhome.Dir()
	if err != nil || dir == "" {
		return ""
	}
	return filepath.Join(dir, "script-store")
}

// scriptStoreDir is the per-session folder run_script's store/load uses. It
// lives under yy's home folder, out of the workspace, its snapshots and the
// file sandbox.
func scriptStoreDir(session string) string {
	root := scriptStoreRoot()
	if root == "" {
		return ""
	}
	if session == "" {
		session = "default"
	}
	if !transcript.ValidSessionID(session) {
		return ""
	}
	return filepath.Join(root, session)
}

// removeScriptStore drops a deleted chat's run_script store; it is keyed by
// the chat id, so nothing else can reach it once the chat is gone.
func removeScriptStore(session string) {
	if session == "" {
		return
	}
	dir := scriptStoreDir(session)
	if dir == "" {
		return
	}
	if err := os.RemoveAll(dir); err != nil {
		applog.Printf("script store of chat %s not removed: %v", session, err)
	}
}
