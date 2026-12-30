package archtest

import (
	"go/ast"
	"strings"
	"testing"
)

// appFunc is one function of package app indexed for the command-path rule:
// its declaration and, for a method on *app, the receiver variable name.
type appFunc struct {
	decl *ast.FuncDecl
	recv string
}

// appFuncs indexes package app's functions and *app methods for the
// window-thread call-graph gates.
func appFuncs(t *testing.T) (map[string]*appFunc, map[string]*appFunc) {
	t.Helper()
	methods := map[string]*appFunc{}
	funcs := map[string]*appFunc{}
	walkProdGoFiles(t, func(f prodGoFile) {
		if !strings.HasPrefix(f.rel, "internal/app/") || f.file.Name.Name != "app" {
			return
		}
		for _, d := range f.file.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok || fd.Body == nil {
				continue
			}
			if fd.Recv == nil {
				funcs[fd.Name.Name] = &appFunc{decl: fd}
				continue
			}
			if len(fd.Recv.List) == 0 {
				continue
			}
			star, ok := fd.Recv.List[0].Type.(*ast.StarExpr)
			if !ok || identName(star.X) != "app" {
				continue
			}
			recv := ""
			if names := fd.Recv.List[0].Names; len(names) > 0 {
				recv = names[0].Name
			}
			methods[fd.Name.Name] = &appFunc{decl: fd, recv: recv}
		}
	})
	return methods, funcs
}

// syncCallsInBody calls fn on every call expression in body that is not
// inside a `go` statement: calls under `go` run on another goroutine and do
// not hold the window's thread.
func syncCallsInBody(body ast.Node, fn func(*ast.CallExpr)) {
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

// isModelCall reports whether call is a direct model call the window's
// thread must never wait on, and returns its display name. chatText is the
// app's streaming wrapper around runtime.ChatText; compactHistory runs the
// summarizer over a transcript and waits for the model.
func isModelCall(call *ast.CallExpr, recv string) (string, bool) {
	switch callee := call.Fun.(type) {
	case *ast.Ident:
		if callee.Name == "chatText" {
			return "chatText", true
		}
	case *ast.SelectorExpr:
		id, ok := callee.X.(*ast.Ident)
		if !ok {
			return "", false
		}
		if id.Name == "runtime" && callee.Sel.Name == "ChatText" {
			return "runtime.ChatText", true
		}
		if callee.Sel.Name == "CompactObserved" {
			return "CompactObserved", true
		}
		if recv != "" && id.Name == recv && callee.Sel.Name == "compactHistory" {
			return "compactHistory", true
		}
	}
	return "", false
}

// TestCommandPathNeverCallsTheModelOnTheWindowThread is the standing gate for
// the /handover freeze: a slash command runs on the window's thread, and a
// model call made there (chatText or the compaction summary) streams until
// the model answers, so a slow or stalled endpoint freezes yy. Every command
// handler reachable from app.command must either do no model call or make it
// in a `go` statement with its own timeout. The gate walks the app package's
// call graph from command() and fails on any synchronous model call, so a new
// command (or a handler that loses its `go`) fails here even without a test
// for that command.
func TestCommandPathNeverCallsTheModelOnTheWindowThread(t *testing.T) {
	methods, funcs := appFuncs(t)
	entry, ok := methods["command"]
	if !ok {
		t.Fatal("app.command was not found in internal/app")
	}
	type item struct {
		fn   *appFunc
		path string
	}
	seen := map[*ast.FuncDecl]bool{}
	queue := []item{{fn: entry, path: "command"}}
	seen[entry.decl] = true
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		var visit func(call *ast.CallExpr, path string)
		visit = func(call *ast.CallExpr, path string) {
			if name, bad := isModelCall(call, cur.fn.recv); bad {
				t.Errorf("%s: %s runs on the window's thread; run the model call in a goroutine with a timeout (see /handover, /compact, /memory tidy)", path, name)
				return
			}
			switch callee := call.Fun.(type) {
			case *ast.Ident:
				next := funcs[callee.Name]
				if next == nil || seen[next.decl] {
					return
				}
				seen[next.decl] = true
				queue = append(queue, item{fn: next, path: path + " -> " + callee.Name})
			case *ast.SelectorExpr:
				id, ok := callee.X.(*ast.Ident)
				if !ok || cur.fn.recv == "" || id.Name != cur.fn.recv {
					return
				}
				next := methods[callee.Sel.Name]
				if next == nil || seen[next.decl] {
					return
				}
				seen[next.decl] = true
				queue = append(queue, item{fn: next, path: path + " -> " + callee.Sel.Name})
			}
		}
		syncCallsInBody(cur.fn.decl.Body, func(call *ast.CallExpr) { visit(call, cur.path) })
	}
}

// lexicalModelCall names a call that waits on the model: chatText, the
// streaming wrapper, and the compaction path (compactHistory and the
// Compactor.CompactObserved it calls).
func lexicalModelCall(call *ast.CallExpr) (string, bool) {
	switch callee := call.Fun.(type) {
	case *ast.Ident:
		if callee.Name == "chatText" {
			return "chatText", true
		}
	case *ast.SelectorExpr:
		id, ok := callee.X.(*ast.Ident)
		if !ok {
			return "", false
		}
		if id.Name == "runtime" && callee.Sel.Name == "ChatText" {
			return "runtime.ChatText", true
		}
		if callee.Sel.Name == "compactHistory" || callee.Sel.Name == "CompactObserved" {
			return callee.Sel.Name, true
		}
	}
	return "", false
}

// stackHasGo reports whether a call under stack sits inside a `go` statement.
func stackHasGo(stack []ast.Node) bool {
	for _, n := range stack {
		if _, ok := n.(*ast.GoStmt); ok {
			return true
		}
	}
	return false
}

// stackInCompactHook reports whether a call under stack is the value of the
// runtime.Core Compact field: the turn runtime invokes it on the turn's own
// goroutine, next to its model calls.
func stackInCompactHook(stack []ast.Node) bool {
	for _, n := range stack {
		if kv, ok := n.(*ast.KeyValueExpr); ok {
			if id, ok := kv.Key.(*ast.Ident); ok && id.Name == "Compact" {
				return true
			}
		}
	}
	return false
}

// TestAppModelCallsSitInGoroutines is the lexical companion gate: outside the
// llm.go wrapper and compactrun.go's own compaction implementation, every
// chatText, runtime.ChatText, compactHistory or CompactObserved call in
// internal/app must sit inside a `go` statement. The turn's Compact hook is
// allowed too, since the runtime runs it on the turn's goroutine with its
// model calls. This catches a synchronous model call added in a helper no
// command calls yet, such as a new background feature wired to a button
// instead of a slash command.
func TestAppModelCallsSitInGoroutines(t *testing.T) {
	walkProdGoFiles(t, func(f prodGoFile) {
		if !strings.HasPrefix(f.rel, "internal/app/") || f.rel == "internal/app/llm.go" {
			return
		}
		check := func(node ast.Node) {
			var stack []ast.Node
			ast.Inspect(node, func(n ast.Node) bool {
				if n == nil {
					stack = stack[:len(stack)-1]
					return false
				}
				stack = append(stack, n)
				call, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				name, bad := lexicalModelCall(call)
				if !bad || stackHasGo(stack) {
					return true
				}
				if f.rel == "internal/app/compactrun.go" &&
					(name == "compactHistory" || name == "CompactObserved") {
					return true
				}
				if (name == "compactHistory" || name == "CompactObserved") && stackInCompactHook(stack) {
					return true
				}
				t.Errorf("%s: %s is called outside a goroutine; run the model call in the background with a timeout", f.rel, name)
				return true
			})
		}
		for _, d := range f.file.Decls {
			switch decl := d.(type) {
			case *ast.FuncDecl:
				if decl.Body != nil {
					check(decl.Body)
				}
			case *ast.GenDecl:
				for _, spec := range decl.Specs {
					if vs, ok := spec.(*ast.ValueSpec); ok {
						for _, v := range vs.Values {
							check(v)
						}
					}
				}
			}
		}
	})
}

// callsContextTimeout reports whether node calls context.WithTimeout or
// context.WithDeadline.
func callsContextTimeout(node ast.Node) bool {
	found := false
	ast.Inspect(node, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		if sel, ok := call.Fun.(*ast.SelectorExpr); ok {
			if id, ok := sel.X.(*ast.Ident); ok && id.Name == "context" &&
				(sel.Sel.Name == "WithTimeout" || sel.Sel.Name == "WithDeadline") {
				found = true
			}
		}
		return !found
	})
	return found
}

// TestModelGoroutinesHaveTimeouts requires every goroutine in internal/app
// that waits on the model (directly or through compactHistory /
// CompactObserved) to run under its own context timeout, created in the
// goroutine or in the function that starts it. A background model call
// without a deadline can hang until the process exits, leaving its command
// blocked with a pending notice; removing the WithTimeout line from
// /handover, /compact or /memory tidy fails here.
func TestModelGoroutinesHaveTimeouts(t *testing.T) {
	walkProdGoFiles(t, func(f prodGoFile) {
		if !strings.HasPrefix(f.rel, "internal/app/") || f.file.Name.Name != "app" {
			return
		}
		for _, d := range f.file.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok || fd.Body == nil {
				continue
			}
			fnTimed := callsContextTimeout(fd.Body)
			ast.Inspect(fd.Body, func(n ast.Node) bool {
				gs, ok := n.(*ast.GoStmt)
				if !ok {
					return true
				}
				var names []string
				ast.Inspect(gs, func(m ast.Node) bool {
					if call, ok := m.(*ast.CallExpr); ok {
						if name, bad := lexicalModelCall(call); bad {
							names = append(names, name)
						}
					}
					return true
				})
				if len(names) > 0 && !fnTimed && !callsContextTimeout(gs) {
					t.Errorf("%s: goroutine calling %s has no context.WithTimeout or WithDeadline; give the model call its own deadline",
						f.rel, strings.Join(names, ", "))
				}
				return true
			})
		}
	})
}

// windowHotFuncs are the app functions that run on the window's thread on
// every chat list refresh, every sidebar render, every clock tick and every
// chat header render. They must stay bounded: no disk read, signature check,
// session or workspace lock, process start (git included), network call or
// model call may be reachable from them. The chat list ordering once read and
// verified one meta.json per chat on every refresh (lastActive), which froze
// the window for hundreds of milliseconds with a few hundred chats; the chat
// header once ran git for the branch badge on the frame after a turn ended.
var windowHotFuncs = []string{
	"tick",
	"refreshChats",
	"orderChats",
	"chatsIn",
	"lastActive",
	"latestChat",
	"convMeter",
	"visibleChats",
	"visibleProjectChats",
	"projectHasVisibleChats",
	"chatsView",
	"projectGroup",
	"convRow",
	"branchBadge",
	"branchBadgeOf",
	"dropBranchBadge",
	"dropBranchBadges",
	// The Diff source menu and the composer's worktree menu open on a
	// click: they must read cached git facts, not start git on the window's
	// thread.
	"diffSourceMenu",
	"worktreeMenuItems",
}

// isBlockingWindowCall names a call that blocks the window's thread when it
// runs there: file and session metadata I/O, session and workspace locks,
// process or git starts, network calls and model calls.
func isBlockingWindowCall(call *ast.CallExpr) (string, bool) {
	switch callee := call.Fun.(type) {
	case *ast.Ident:
		switch callee.Name {
		case "chatText":
			return "chatText", true
		case "runGit", "runGitLimited", "runGitReadOnly", "gitBranchQuery",
			"isGitWorkTree", "worktreeBases", "loadGitDiffChanges", "loadGitDiffChangesIn",
			"worktreeBranchExists", "worktreeBranchState":
			// git runs as a subprocess; starting one on the window's thread
			// can stall the frame for hundreds of milliseconds on Windows.
			return callee.Name, true
		case "loadDir", "scanDir", "createWorktree", "removeWorktree", "worktreeOffBlock",
			"worktreeListText", "worktreeListTextFor", "worktreeRisk", "worktreeUnmerged",
			"worktreeDirty", "gitRootOf", "parseXlsxPath", "readFile", "statFile":
			// Folder scans, worktree git work, workbook parsing and file
			// reads that the explicit actions run in goroutines.
			return callee.Name, true
		}
		return "", false
	case *ast.SelectorExpr:
		switch callee.Sel.Name {
		case "loadDir", "scanDir", "createWorktree", "removeWorktree", "worktreeOffBlock",
			"worktreeListText", "worktreeListTextFor", "worktreeRisk", "openXlsxPath":
			return callee.Sel.Name, true
		}
		pkg, ok := callee.X.(*ast.Ident)
		if !ok {
			return "", false
		}
		name := pkg.Name + "." + callee.Sel.Name
		switch pkg.Name {
		case "session":
			switch callee.Sel.Name {
			case "Read", "List", "Acquire", "Fork", "Events", "LoadState", "AppendEvent", "Repair", "RootDir", "TrashDir":
				return name, true
			}
		case "transcript":
			switch callee.Sel.Name {
			case "ReadMeta", "WriteMeta", "Open", "SessionDir", "Remove", "Fork", "RootDir":
				return name, true
			}
		case "os":
			switch callee.Sel.Name {
			case "ReadFile", "ReadDir", "Open", "OpenFile", "Stat", "Lstat", "WriteFile", "Remove", "RemoveAll",
				"Rename", "MkdirAll", "Create", "CreateTemp", "Readlink", "Symlink", "Chmod", "Chown", "Truncate", "Mkdir":
				return name, true
			}
		case "exec":
			if callee.Sel.Name == "Command" || callee.Sel.Name == "CommandContext" {
				return name, true
			}
		case "filelock", "workspacelock":
			if callee.Sel.Name == "Acquire" || callee.Sel.Name == "TryAcquire" {
				return name, true
			}
		case "tools":
			switch callee.Sel.Name {
			case "FindShell", "GitRoot", "Run", "RunGit":
				return name, true
			}
		case "net":
			if callee.Sel.Name == "Dial" || callee.Sel.Name == "DialTimeout" {
				return name, true
			}
		case "http":
			if callee.Sel.Name == "Get" || callee.Sel.Name == "Post" || callee.Sel.Name == "Head" {
				return name, true
			}
		case "runtime":
			if callee.Sel.Name == "ChatText" {
				return name, true
			}
		}
	}
	return "", false
}

// callsOnTheWindowThread calls fn on every call expression in body that runs
// immediately on the window's thread: calls under `go` and calls inside
// function literals (button and watch callbacks the framework runs later)
// are left out.
func callsOnTheWindowThread(body ast.Node, fn func(*ast.CallExpr)) {
	ast.Inspect(body, func(n ast.Node) bool {
		switch n.(type) {
		case *ast.GoStmt, *ast.FuncLit:
			return false
		}
		if call, ok := n.(*ast.CallExpr); ok {
			fn(call)
		}
		return true
	})
}

// TestOpenPathExplorerNeverBlocks: following the chat into its project
// (followProject, run by openConversationNow) must not read the folder on
// the window's thread; requestDir scans in a goroutine and lands through
// post. loadDir stays for explicit folder clicks and startup.
func TestOpenPathExplorerNeverBlocks(t *testing.T) {
	methods, funcs := appFuncs(t)
	root := methods["followProject"]
	if root == nil {
		t.Fatal("app.followProject was not found in internal/app")
	}
	type item struct {
		fn   *appFunc
		path string
	}
	seen := map[*ast.FuncDecl]bool{root.decl: true}
	queue := []item{{fn: root, path: "followProject"}}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		callsOnTheWindowThread(cur.fn.decl.Body, func(call *ast.CallExpr) {
			blocked := false
			switch callee := call.Fun.(type) {
			case *ast.Ident:
				if callee.Name == "scanDir" || callee.Name == "loadDir" {
					t.Errorf("%s: %s runs on the window's thread; scan the folder in requestDir's goroutine", cur.path, callee.Name)
					blocked = true
				}
			case *ast.SelectorExpr:
				if callee.Sel.Name == "scanDir" || callee.Sel.Name == "loadDir" {
					t.Errorf("%s: %s runs on the window's thread; scan the folder in requestDir's goroutine", cur.path, callee.Sel.Name)
					blocked = true
				}
			}
			if blocked {
				return
			}
			if name, bad := isBlockingWindowCall(call); bad {
				t.Errorf("%s: %s runs on the window's thread and can block the explorer follow", cur.path, name)
				return
			}
			switch callee := call.Fun.(type) {
			case *ast.Ident:
				if callee.Name == "defaultWorkspace" {
					// Cached per window and made once on first use; not part of
					// the folder follow's scan.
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
				if callee.Sel.Name == "defaultWorkspace" {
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

// openPathFuncs are the app functions that run when a chat opens or
// switches: the switch itself, its background hydrate start, the explorer
// follow, the preview restore and the Diff tab refresh. Their synchronous
// path must not touch the disk, locks, git or the network; background work
// belongs in goroutines that land through post. hydrateSmall (fewer than
// asyncHydrateTurns stored turns, bounded read), openFileIn's small-file
// branch (files up to asyncOpenBytes), convMeta and the per-window cached
// defaultWorkspace are the documented synchronous boundaries.
var openPathFuncs = []string{
	"openConversationNow",
	"hydrate",
	"followProject",
	"requestDir",
	"restoreChatPreview",
	"refreshDiffIfShown",
	"refreshDiffIfStale",
	"requestDiff",
	"setDiffSource",
	"pickWorktreeBase",
	"openFile",
	"openTextFile",
}

// TestOpenPathNeverBlocksOnDiskOrLocks keeps disk, session and workspace
// locks, git or other process starts, network calls and model calls off the
// synchronous path that opens or switches chats.
func TestOpenPathNeverBlocksOnDiskOrLocks(t *testing.T) {
	methods, funcs := appFuncs(t)
	syncBoundaries := map[string]bool{
		"hydrateSmall":     true, // <= asyncHydrateTurns-1 stored turns, bounded read
		"hydrateWarm":      true, // store already loaded: re-takes the lock, rereads only if changed on disk
		"openFileIn":       true, // reads only files up to asyncOpenBytes on the window thread
		"convMeta":         true, // cached meta, reads meta.json once on a miss
		"defaultWorkspace": true, // cached per window after the first make
	}
	type item struct {
		fn   *appFunc
		path string
	}
	seen := map[*ast.FuncDecl]bool{}
	var queue []item
	for _, name := range openPathFuncs {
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
		callsOnTheWindowThread(cur.fn.decl.Body, func(call *ast.CallExpr) {
			if name, bad := isBlockingWindowCall(call); bad {
				t.Errorf("%s: %s runs on the window's thread on the open path; move it to a goroutine and land through post", cur.path, name)
				return
			}
			switch callee := call.Fun.(type) {
			case *ast.Ident:
				if syncBoundaries[callee.Name] {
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
				if syncBoundaries[callee.Sel.Name] {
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

// TestSidebarEvaluatesProjectChatsOncePerRender: the project group's empty
// check used to call visibleProjectChats and its list called it again, so
// every sidebar frame sorted the project's chats and read their meta twice.
// The empty check must not order the chats; the group orders them once.
func TestSidebarEvaluatesProjectChatsOncePerRender(t *testing.T) {
	methods, _ := appFuncs(t)
	count := func(fn *appFunc) int {
		n := 0
		ast.Inspect(fn.decl.Body, func(node ast.Node) bool {
			call, ok := node.(*ast.CallExpr)
			if !ok {
				return true
			}
			switch callee := call.Fun.(type) {
			case *ast.SelectorExpr:
				if callee.Sel.Name == "visibleProjectChats" {
					n++
				}
			case *ast.Ident:
				if callee.Name == "visibleProjectChats" {
					n++
				}
			}
			return true
		})
		return n
	}
	group := methods["projectGroup"]
	if group == nil {
		t.Fatal("app.projectGroup was not found in internal/app")
	}
	if n := count(group); n > 1 {
		t.Errorf("projectGroup calls visibleProjectChats %d times in one render; order the project's chats once", n)
	}
	check := methods["projectHasVisibleChats"]
	if check == nil {
		t.Fatal("app.projectHasVisibleChats was not found in internal/app")
	}
	if n := count(check); n > 0 {
		t.Errorf("projectHasVisibleChats calls visibleProjectChats %d times; the empty check must not order the chats", n)
	}
}

// TestWindowHotPathsNeverBlockOnDiskOrLocks is the standing gate for the
// window freezes: every function reachable from the chat list ordering,
// sidebar rendering and ticker (windowHotFuncs) must not call file or
// session metadata I/O, session or workspace locks, process starts, network
// calls or model calls. convMeta is the one allowed boundary: it serves the
// meta cached on the chat and reads meta.json only once on a cache miss.
func TestWindowHotPathsNeverBlockOnDiskOrLocks(t *testing.T) {
	methods, funcs := appFuncs(t)
	type item struct {
		fn   *appFunc
		path string
	}
	seen := map[*ast.FuncDecl]bool{}
	var queue []item
	for _, name := range windowHotFuncs {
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
		var visit func(call *ast.CallExpr, path string)
		visit = func(call *ast.CallExpr, path string) {
			if name, bad := isBlockingWindowCall(call); bad {
				t.Errorf("%s: %s runs on the window's thread and can block it; keep it off the list refresh, render and tick path", path, name)
				return
			}
			switch callee := call.Fun.(type) {
			case *ast.Ident:
				if callee.Name == "convMeta" {
					return
				}
				next := funcs[callee.Name]
				if next == nil || seen[next.decl] {
					return
				}
				seen[next.decl] = true
				queue = append(queue, item{fn: next, path: path + " -> " + callee.Name})
			case *ast.SelectorExpr:
				id, ok := callee.X.(*ast.Ident)
				if !ok || cur.fn.recv == "" || id.Name != cur.fn.recv {
					return
				}
				if callee.Sel.Name == "convMeta" {
					return
				}
				next := methods[callee.Sel.Name]
				if next == nil || seen[next.decl] {
					return
				}
				seen[next.decl] = true
				queue = append(queue, item{fn: next, path: path + " -> " + callee.Sel.Name})
			}
		}
		callsOnTheWindowThread(cur.fn.decl.Body, func(call *ast.CallExpr) { visit(call, cur.path) })
	}
}
