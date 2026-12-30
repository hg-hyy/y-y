// The Diff tab's source: the chat's own changes (the default) or a
// read-only git diff of the chat's working folder (unstaged, staged,
// against HEAD, against a branch, or a worktree against its base), picked
// from the button in the panel's header. The choice lives in memory only
// and goes back to the chat's changes when another chat opens.
package app

import (
	"fmt"
	"strings"
	"sync"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"yy/internal/tools"
	"yy/internal/ui/kit"
)

// diffGitSig is the source picked for the Diff tab; nil until first used,
// so a test app built without newApp still works.
func (a *app) diffGitSig() *ui.Signal[gitDiffSelection] {
	if a.diffGit == nil {
		a.diffGit = ui.NewSignal(gitDiffSelection{})
	}
	return a.diffGit
}

// diffNoteSig says why a git source has nothing to show (empty when it
// has something or for the chat's own changes).
func (a *app) diffNoteSig() *ui.Signal[string] {
	if a.diffNote == nil {
		a.diffNote = ui.NewSignal("")
	}
	return a.diffNote
}

// resetDiffSource puts the Diff tab back on the chat's own changes and
// drops the view state kept for the chat that was on show.
func (a *app) resetDiffSource() {
	a.diffGitSig().Set(gitDiffSelection{})
	a.diffNoteSig().Set("")
	a.resetDiffView()
}

// setDiffSource picks the Diff tab's source and reads its changes off the
// window's thread: picking a git source runs git diff, which must not hold
// the click.
func (a *app) setDiffSource(sel gitDiffSelection) {
	a.diffGitSig().Set(sel)
	a.requestDiff()
}

// diffGitFactsCacheTTL is how long a folder's git facts are trusted before
// a background read refreshes them: branches can come and go while the
// window is open.
const diffGitFactsCacheTTL = 30 * time.Second

// diffGitFacts is what the Diff tab's source menu needs to know about the
// chat's folder: whether it is inside a git work tree, the folder git runs
// in and the branches a git source can compare against. Gathering it starts
// git, so it happens off the window's thread and the menu reads the cache.
type diffGitFacts struct {
	key   string
	root  string
	repo  bool
	bases []string
	at    time.Time
}

// diffGitFactsCache holds the git facts per chat folder (the project folder,
// or the worktree when the chat works in one). diffGitBusy marks the folders
// a background read is already gathering facts for.
type diffGitFactsCache struct {
	mu    sync.Mutex
	items map[string]diffGitFacts
	busy  map[string]bool
}

// diffGitFolder is the folder the chat's git sources read: its worktree
// when it works in one, otherwise its project folder.
func diffGitFolder(sid, worktree string, side bool, projectPath string) (string, bool) {
	if worktree != "" && (side || validWorktreeDir(sid, worktree)) {
		return worktree, true
	}
	return strings.TrimSpace(projectPath), false
}

// gitFolder is diffGitFolder over a snapshot.
func (s diffSnap) gitFolder() (string, bool) {
	return diffGitFolder(s.sid, s.worktree, s.side, s.projectPath)
}

// diffGitFolderOf is the folder of chat c.
func (a *app) diffGitFolderOf(c *conversation) (string, bool) {
	if c == nil {
		return "", false
	}
	projectPath := ""
	if p := a.projectByID(c.proj); p != nil {
		projectPath = p.path
	}
	return diffGitFolder(c.sid, c.worktree, c.side, projectPath)
}

// diffGitFolderNow is the folder of the chat on show.
func (a *app) diffGitFolderNow() (string, bool) {
	return a.diffGitFolderOf(a.cur)
}

// computeDiffGitFacts gathers a folder's git facts. It runs git, so it is
// called from a goroutine (or the synchronous refreshDiff).
func computeDiffGitFacts(folder string, inWorktree bool) diffGitFacts {
	f := diffGitFacts{key: folder, at: time.Now()}
	if folder == "" {
		return f
	}
	root := folder
	if !inWorktree {
		// The folder may sit inside the repository: git sources read from
		// the work tree's root.
		root = tools.GitRoot(folder)
	}
	f.root = root
	if root == "" || !isGitWorkTree(root) {
		return f
	}
	f.repo = true
	f.bases = worktreeBases(root)
	return f
}

// cachedDiffGitFacts returns a folder's cached facts, fresh or stale.
func (a *app) cachedDiffGitFacts(folder string) (diffGitFacts, bool) {
	if folder == "" {
		return diffGitFacts{}, false
	}
	a.diffGitFacts.mu.Lock()
	defer a.diffGitFacts.mu.Unlock()
	f, ok := a.diffGitFacts.items[folder]
	return f, ok
}

// storeDiffGitFacts caches a folder's facts, keeping the map small.
func (a *app) storeDiffGitFacts(f diffGitFacts) {
	if f.key == "" {
		return
	}
	a.diffGitFacts.mu.Lock()
	defer a.diffGitFacts.mu.Unlock()
	if a.diffGitFacts.items == nil || len(a.diffGitFacts.items) >= 16 {
		a.diffGitFacts.items = map[string]diffGitFacts{}
	}
	a.diffGitFacts.items[f.key] = f
}

// ensureDiffGitFacts returns a folder's fresh facts, gathering them when
// they are missing or older than diffGitFactsCacheTTL. It runs git; call it
// off the window's thread or from the synchronous refreshDiff.
func (a *app) ensureDiffGitFacts(folder string, inWorktree bool) diffGitFacts {
	if f, ok := a.cachedDiffGitFacts(folder); ok && time.Since(f.at) < diffGitFactsCacheTTL {
		return f
	}
	if folder == "" {
		return diffGitFacts{}
	}
	f := computeDiffGitFacts(folder, inWorktree)
	a.storeDiffGitFacts(f)
	return f
}

// prefetchDiffGitFacts gathers the chat on show's git facts in the
// background, unless they are cached fresh or a read is already on its way;
// the source menu calls it instead of running git on the window's thread.
func (a *app) prefetchDiffGitFacts() {
	folder, inWorktree := a.diffGitFolderNow()
	if folder == "" {
		return
	}
	a.diffGitFacts.mu.Lock()
	if f, ok := a.diffGitFacts.items[folder]; ok && time.Since(f.at) < diffGitFactsCacheTTL {
		a.diffGitFacts.mu.Unlock()
		return
	}
	if a.diffGitFacts.busy[folder] {
		a.diffGitFacts.mu.Unlock()
		return
	}
	if a.diffGitFacts.busy == nil {
		a.diffGitFacts.busy = map[string]bool{}
	}
	a.diffGitFacts.busy[folder] = true
	a.diffGitFacts.mu.Unlock()
	go func() {
		defer func() {
			a.diffGitFacts.mu.Lock()
			delete(a.diffGitFacts.busy, folder)
			a.diffGitFacts.mu.Unlock()
		}()
		a.ensureDiffGitFacts(folder, inWorktree)
	}()
}

// diffSourceName is what the source button and the menu call sel.
func (a *app) diffSourceName(sel gitDiffSelection) string {
	switch sel.src {
	case srcUnstaged:
		return tr("Unstaged", "未暂存")
	case srcStaged:
		return tr("Staged", "已暂存")
	case srcHead:
		return tr("Against HEAD", "对 HEAD")
	case srcRef:
		return tr("Against ", "对 ") + sel.ref
	case srcWorktreeBase:
		base := "HEAD"
		if c := a.cur; c != nil {
			base = baseOrHEAD(c.worktreeBase)
		}
		return tr("Worktree vs ", "工作树 vs ") + base
	}
	return tr("This chat", "本次聊天")
}

// diffSourceLabel is the source button's label; it reads the source signal
// so the button redraws when the source changes.
func (a *app) diffSourceLabel() string {
	return a.diffSourceName(a.diffGitSig().Get())
}

// diffSourceButton sits beside the Diff tab's title and opens the menu of
// sources: the chat's own changes always, then the git sources the chat's
// working folder offers. A folder that is not a git repository lists only
// the chat's changes.
func (a *app) diffSourceButton() {
	ui.ButtonBase().Label(tr("Diff source", "改动来源")).
		PopoverMenuButton(func(m *ui.Menu) { a.diffSourceMenu(m) },
			ui.PopoverMenuButtonOptions{Placement: ui.Placement{Align: s.Start}}).
		Style(s.Padding(2, 6), s.Gap(4), s.Radius(6), s.Cursor(s.CursorPointer),
			s.Hover(s.Background(bgFieldHover))).
		Children(func() {
			ui.Text(func() string { return a.diffSourceLabel() }).
				Style(s.FontSize(11), s.TextColor(fgMuted), s.MaxLines(1))
			ui.Icon(kit.ChevronDownIcon).Style(s.FontSize(10), s.TextColor(fgFaint))
		})
}

// diffSourceMenu fills the source menu for the chat on show. It runs on the
// window's thread when the menu opens, so it reads the cached git facts and
// never starts git: when the folder's facts are not in yet it lists the
// chat's own source and asks for the facts in the background.
func (a *app) diffSourceMenu(m *ui.Menu) {
	sel := a.diffGitSig().Peek()
	m.Item(tr("This chat", "本次聊天")).Radio(sel.src == srcChat).
		OnClick(func() { a.setDiffSource(gitDiffSelection{}) })
	folder, _ := a.diffGitFolderNow()
	facts, ok := a.cachedDiffGitFacts(folder)
	if !ok {
		a.prefetchDiffGitFacts()
		m.Separator()
		m.Item(tr("Checking git…", "正在检查 git…")).Disabled(true)
		return
	}
	if time.Since(facts.at) >= diffGitFactsCacheTTL {
		// Show what is known at once; the branches refresh for the next open.
		a.prefetchDiffGitFacts()
	}
	if !facts.repo {
		return
	}
	m.Separator()
	m.Item(tr("Unstaged", "未暂存")).Radio(sel.src == srcUnstaged).
		OnClick(func() { a.setDiffSource(gitDiffSelection{src: srcUnstaged}) })
	m.Item(tr("Staged", "已暂存")).Radio(sel.src == srcStaged).
		OnClick(func() { a.setDiffSource(gitDiffSelection{src: srcStaged}) })
	m.Item(tr("Against HEAD", "对 HEAD")).Radio(sel.src == srcHead).
		OnClick(func() { a.setDiffSource(gitDiffSelection{src: srcHead}) })
	if len(facts.bases) == 0 {
		m.Item(tr("Against branch…", "对分支…")).Disabled(true).
			Subtitle(tr("No branches yet", "还没有分支"))
	} else {
		m.Submenu(tr("Against branch…", "对分支…"), func(sm *ui.Menu) {
			for _, b := range facts.bases {
				base := b
				sm.Item(base).Checked(sel.src == srcRef && sel.ref == base).
					OnClick(func() { a.setDiffSource(gitDiffSelection{src: srcRef, ref: base}) })
			}
		})
	}
	c := a.cur
	if c != nil && c.worktree != "" && (c.side || validWorktreeDir(c.sid, c.worktree)) {
		m.Item(tr("Worktree vs ", "工作树 vs ") + baseOrHEAD(c.worktreeBase)).
			Radio(sel.src == srcWorktreeBase).
			OnClick(func() { a.setDiffSource(gitDiffSelection{src: srcWorktreeBase}) })
	}
}

// diffEmptyText is the Diff tab's empty state: why the chosen git source
// has nothing to show, or that the source has no changes.
func (a *app) diffEmptyText() string {
	if note := a.diffNoteSig().Get(); note != "" {
		return note
	}
	if a.diffGitSig().Get().src == srcChat {
		return tr("No file changes recorded in this chat yet.", "当前聊天还没有文件修改记录。")
	}
	return tr("No changes to show for this source.", "该来源没有改动。")
}

// diffSourceScope is the range the detail header names before the file
// path: empty for the chat's own changes, the source or the two ends of
// the comparison for a git source.
func (a *app) diffSourceScope() string {
	sel := a.diffGitSig().Peek()
	switch sel.src {
	case srcUnstaged:
		return tr("Unstaged", "未暂存")
	case srcStaged:
		return tr("Staged", "已暂存")
	case srcHead:
		return "HEAD"
	case srcRef:
		return sel.ref + "...HEAD"
	case srcWorktreeBase:
		base := "HEAD"
		if c := a.cur; c != nil {
			base = baseOrHEAD(c.worktreeBase)
		}
		return base + "...HEAD"
	}
	return ""
}

// diffSummaryText is the line above the changed files: how many files the
// source changed and the lines added and deleted over all of them; binary
// and unreadable entries are counted as files but add no lines.
func diffSummaryText(list []diffChange) string {
	add, del := 0, 0
	for _, c := range list {
		if c.Err != "" {
			continue
		}
		add += c.Add
		del += c.Del
	}
	return fmt.Sprintf(tr("%d files, +%d -%d", "%d 个文件，+%d -%d"), len(list), add, del)
}
