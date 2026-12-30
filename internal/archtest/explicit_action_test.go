package archtest

import (
	"go/ast"
	"testing"
)

// explicitActionRoots are the click and command handlers that run on the
// window's thread: sending a message into a pending worktree, a preview
// page's message back, /worktree, the Diff refresh and /diff, opening files
// and docs, the explorer's folder and file clicks, and selecting a project.
// Every call reachable from them on the window's thread, callbacks and post
// landings included, must stay off disk reads, git and other process starts,
// session/workspace locks and the network; background work belongs in a
// goroutine that lands through post.
var explicitActionRoots = []string{
	"send",
	"artifactSend",
	"createPendingWorktree",
	"startWorktreeCreate",
	"startWorktreeCreateCommand",
	"startWorktreeOff",
	"startWorktreeList",
	"worktreeCommand",
	"refreshDiff",
	"refreshDiffThen",
	"requestDiff",
	"requestDiffThen",
	"diffCommand",
	"openStepFile",
	"openDocPaths",
	"openDoc",
	"dirUp",
	"pickDir",
	"fileRow",
	"openFile",
	"openTextFile",
	"selectProject",
	"openFolderInPanel",
}

// explicitActionBoundaries are the documented synchronous boundaries of
// those actions: functions that either have their own gate and tests
// (openConversation: TestOpenPathNeverBlocksOnDiskOrLocks; command dispatch:
// TestCommandPathNeverCallsTheModelOnTheWindowThread and each command's own
// gate), or that were accepted before this gate and are not what it guards
// (persistMeta's small meta.json write, openFileIn's small-file read up to
// asyncOpenBytes, sending starting its turn's store).
var explicitActionBoundaries = map[string]bool{
	"persistMeta":      true,
	"convMeta":         true,
	"defaultWorkspace": true,
	"openFileIn":       true,
	"beginSendWith":    true,
	"command":          true,
	"askTrust":         true,
	"enqueueNext":      true,
	"openConversation": true,
	"hydrateSmall":     true,
	"hydrateWarm":      true,
	"notice":           true,
	"fileMenu":         true,
	"revealInExplorer": true,
	// expandCommand resolves a skill or custom command in the message
	// before sending (pre-existing synchronous step, not a worktree, Diff
	// or file-open boundary).
	"expandCommand": true,
}

// callsOnWindowThreadAndCallbacks calls fn on every call expression that
// runs on the window's thread, inside function literals too (button and
// watch callbacks and post landings), leaving out goroutine bodies.
func callsOnWindowThreadAndCallbacks(body ast.Node, fn func(*ast.CallExpr)) {
	ast.Inspect(body, func(n ast.Node) bool {
		if _, ok := n.(*ast.GoStmt); ok {
			return false
		}
		if call, ok := n.(*ast.CallExpr); ok {
			fn(call)
		}
		return true
	})
}

// TestExplicitActionsNeverBlockOnDiskOrGit is the standing gate for the
// explicit action boundaries: sending a message into a pending worktree,
// /worktree, the Diff refresh (and /diff), opening files and docs, and the
// explorer's folder and file clicks must not read the disk, start git or
// hold a lock on the window's thread. They run their reads in goroutines
// and land through post; this walks each root's synchronous path (including
// callbacks and post closures) and fails on a blocking call.
func TestExplicitActionsNeverBlockOnDiskOrGit(t *testing.T) {
	methods, funcs := appFuncs(t)
	type item struct {
		fn   *appFunc
		path string
	}
	seen := map[*ast.FuncDecl]bool{}
	var queue []item
	for _, name := range explicitActionRoots {
		fn := methods[name]
		if fn == nil {
			t.Fatalf("app.%s was not found in internal/app", name)
		}
		if !seen[fn.decl] {
			seen[fn.decl] = true
			queue = append(queue, item{fn: fn, path: name})
		}
	}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		callsOnWindowThreadAndCallbacks(cur.fn.decl.Body, func(call *ast.CallExpr) {
			if name, bad := isBlockingWindowCall(call); bad {
				t.Errorf("%s: %s runs on the window's thread; move it to a goroutine and land through post", cur.path, name)
				return
			}
			switch callee := call.Fun.(type) {
			case *ast.Ident:
				if explicitActionBoundaries[callee.Name] {
					return
				}
				next := funcs[callee.Name]
				if next == nil || seen[next.decl] {
					return
				}
				seen[next.decl] = true
				queue = append(queue, item{fn: next, path: cur.path + " -> " + callee.Name})
			case *ast.SelectorExpr:
				id, ok := callee.X.(*ast.Ident)
				if !ok || cur.fn.recv == "" || id.Name != cur.fn.recv {
					return
				}
				if explicitActionBoundaries[callee.Sel.Name] {
					return
				}
				next := methods[callee.Sel.Name]
				if next == nil || seen[next.decl] {
					return
				}
				seen[next.decl] = true
				queue = append(queue, item{fn: next, path: cur.path + " -> " + callee.Sel.Name})
			}
		})
	}
}
