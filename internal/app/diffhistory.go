// Diff: the chat's changes grouped by file. Each file shows its version
// timeline (v0, the version each edit left behind, and the file as it
// stands now), any two versions can be compared, and the detail shows the
// edit or the comparison picked. The data is what the file history and the
// turn snapshots already keep: nothing new is stored.
package app

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

// diffCompare says which two versions of one file the Diff tab compares.
// From alone, with To empty, means the second version is being picked.
type diffCompare struct {
	File string
	From string
	To   string
}

// Active reports whether both versions of a comparison are picked.
func (c diffCompare) Active() bool { return c.From != "" && c.To != "" }

// Picking reports whether the user is choosing the second version.
func (c diffCompare) Picking() bool { return c.From != "" && c.To == "" }

// diffFile is one file of the chat's changes with its changes oldest
// first, for the version timeline of the Diff tab.
type diffFile struct {
	Key     string
	Path    string
	Name    string
	Changes []diffChange
}

// diffVersion is one node of a file's timeline: v0, the file before its
// first edit in the chat, or the version an edit left behind, the newest
// of which is the file as it stands now. Change is the index of the change
// that made the version in its file's Changes, -1 for v0.
type diffVersion struct {
	ID     string
	Name   string
	Change int
	At     time.Time
	Turn   int
	Step   int
	Add    int
	Del    int
	Action string
	Undone bool
	Err    string
	Text   string
}

// diffV0ID names the v0 node of a file.
func diffV0ID(fileKey string) string { return "v0:" + fileKey }

// diffViewState is the Diff tab's view state beyond the fields on app: the
// two versions compared, the files whose timeline is open and the timeline
// node picked. It hangs off the worktree dialog's lazily made state so
// app's struct keeps its line budget.
type diffViewState struct {
	cmp  *ui.Signal[diffCompare]
	open *ui.Signal[map[string]bool]
	node *ui.Signal[string]
	// listH is the height of the changed-files list above the diff, which
	// the divider between the two panes drags; sb is the diff's own
	// scroll bar and mm its minimap, only one of which shows at a time.
	// splitPct is the share of the split view's width the old side takes,
	// as the user last dragged it: a viewer made anew keeps the sides so.
	listH    *ui.Signal[float32]
	splitPct float32
	sb       diffScrollbar
	mm       diffMinimap
}

// diffView returns the Diff tab's view state, made on first use.
func (a *app) diffView() *diffViewState {
	d := a.worktreeUI()
	if d.diff == nil {
		d.diff = &diffViewState{
			cmp:   ui.NewSignal(diffCompare{}),
			open:  ui.NewSignalFunc[map[string]bool](map[string]bool{}, nil),
			node:  ui.NewSignal(""),
			listH: ui.NewSignal(diffListDefaultH),
		}
	}
	return d.diff
}

// diffCmpSig is the version comparison on show.
func (a *app) diffCmpSig() *ui.Signal[diffCompare] { return a.diffView().cmp }

// diffOpenSig holds the files whose timeline is open, by file key.
func (a *app) diffOpenSig() *ui.Signal[map[string]bool] { return a.diffView().open }

// diffNodeSig is the timeline node picked: a change's id, or v0's id.
func (a *app) diffNodeSig() *ui.Signal[string] { return a.diffView().node }

// resetDiffView clears the version comparison and the open files when the
// chat or the Diff tab's source changes.
func (a *app) resetDiffView() {
	a.diffCmpSig().Set(diffCompare{})
	a.diffOpenSig().Set(map[string]bool{})
	a.diffNodeSig().Set("")
}

// groupDiffFiles groups the chat's changes by file, oldest change first
// within a file. Files keep the order of their newest change in list,
// which is newest first.
func groupDiffFiles(list []diffChange) []diffFile {
	idx := map[string]int{}
	var out []diffFile
	for _, c := range list {
		key := diffPathKey(c.Path)
		i, ok := idx[key]
		if !ok {
			i = len(out)
			idx[key] = i
			out = append(out, diffFile{Key: key, Path: c.Path, Name: c.Name})
		}
		out[i].Changes = append(out[i].Changes, c)
	}
	for i := range out {
		ch := out[i].Changes
		for l, r := 0, len(ch)-1; l < r; l, r = l+1, r-1 {
			ch[l], ch[r] = ch[r], ch[l]
		}
	}
	return out
}

// diffVersions is a file's timeline, oldest first: v0 before the first
// edit, then the version each change left behind.
func diffVersions(f diffFile) []diffVersion {
	n := len(f.Changes)
	if n == 0 {
		return nil
	}
	out := make([]diffVersion, 0, n+1)
	out = append(out, diffVersion{
		ID: diffV0ID(f.Key), Name: "v0", Change: -1,
		Text: f.Changes[0].Old, Err: f.Changes[0].Err,
	})
	for i, c := range f.Changes {
		name := fmt.Sprintf("v%d", i+1)
		if i == n-1 {
			name = tr("current", "当前")
		}
		out = append(out, diffVersion{
			ID: c.ID, Name: name, Change: i, At: c.At, Turn: c.Turn, Step: c.Step,
			Add: c.Add, Del: c.Del, Action: c.Action, Undone: c.Undone, Err: c.Err, Text: c.New,
		})
	}
	return out
}

// diffFileTotal is the lines the file's changes added and deleted over
// every edit in the chat; a change that cannot be shown adds none.
func diffFileTotal(f diffFile) (add, del int) {
	for _, c := range f.Changes {
		if c.Err != "" {
			continue
		}
		add += c.Add
		del += c.Del
	}
	return add, del
}

// diffFileTurns is the first and last turn that changed the file, zero
// when the changes have no turn.
func diffFileTurns(f diffFile) (first, last int) {
	for _, c := range f.Changes {
		if c.Turn <= 0 {
			continue
		}
		if first == 0 || c.Turn < first {
			first = c.Turn
		}
		if c.Turn > last {
			last = c.Turn
		}
	}
	return first, last
}

// fileHasChange reports whether the file has the change with id.
func fileHasChange(f diffFile, id string) bool {
	if id == "" {
		return false
	}
	for _, c := range f.Changes {
		if c.ID == id {
			return true
		}
	}
	return false
}

// compareIn finds the file and the two versions of a comparison among the
// files.
func compareIn(files []diffFile, cmp diffCompare) (diffFile, diffVersion, diffVersion, bool) {
	for _, f := range files {
		if f.Key != cmp.File {
			continue
		}
		var from, to diffVersion
		okFrom, okTo := false, false
		for _, v := range diffVersions(f) {
			if v.ID == cmp.From {
				from, okFrom = v, true
			}
			if v.ID == cmp.To {
				to, okTo = v, true
			}
		}
		if okFrom && okTo {
			return f, from, to, true
		}
	}
	return diffFile{}, diffVersion{}, diffVersion{}, false
}

// annotateDiffChanges fills the display-only fields of the chat's changes:
// when each change happened (the saved copy's time, or the turn's start
// for a snapshot change) and the step a saved copy is within its turn and
// file, oldest first.
func annotateDiffChanges(list []diffChange, turns []*turn) {
	began := map[int]time.Time{}
	for _, t := range turns {
		if t != nil && t.storeKey > 0 && !t.began.IsZero() {
			began[t.storeKey] = t.began
		}
	}
	type group struct {
		path string
		turn int
	}
	steps := map[group][]int{}
	for i := range list {
		c := &list[i]
		if strings.HasPrefix(c.ID, "snapshot:") {
			c.At = began[c.Turn]
			continue
		}
		g := group{diffPathKey(c.Path), c.Turn}
		steps[g] = append(steps[g], i)
	}
	for _, idxs := range steps {
		sort.SliceStable(idxs, func(i, j int) bool { return list[idxs[i]].ID < list[idxs[j]].ID })
		for k, i := range idxs {
			list[i].Step = k + 1
		}
	}
	for i := range list {
		if list[i].Step == 0 {
			list[i].Step = 1
		}
	}
}

// syncDiffView keeps the version comparison, the node picked and the open
// files in step with the changes read again: a comparison whose file or
// version is gone is dropped, the node picked follows the change on show,
// and the file of the change on show opens the first time it is seen.
func (a *app) syncDiffView(list []diffChange) {
	if a.diffGitSig().Peek().src != srcChat {
		if a.diffCmpSig().Peek() != (diffCompare{}) {
			a.diffCmpSig().Set(diffCompare{})
		}
		if a.diffNodeSig().Peek() != "" {
			a.diffNodeSig().Set("")
		}
		return
	}
	files := groupDiffFiles(list)
	if cmp := a.diffCmpSig().Peek(); cmp != (diffCompare{}) {
		if _, _, _, ok := compareIn(files, cmp); !ok {
			a.diffCmpSig().Set(diffCompare{})
		}
	}
	sel := a.diffSel.Peek()
	node := a.diffNodeSig().Peek()
	valid := false
	for _, f := range files {
		if !fileHasChange(f, sel) {
			continue
		}
		if node == diffV0ID(f.Key) || fileHasChange(f, node) {
			valid = true
		}
		// Open the file of the change on show the first time it is seen,
		// so its timeline is visible without a click.
		open := a.diffOpenSig()
		m := open.Peek()
		if _, seen := m[f.Key]; !seen {
			next := make(map[string]bool, len(m)+1)
			for k, v := range m {
				next[k] = v
			}
			next[f.Key] = true
			open.Set(next)
		}
		break
	}
	if !valid {
		if sel != "" {
			a.diffNodeSig().Set(sel)
		} else if node != "" {
			a.diffNodeSig().Set("")
		}
	}
}
