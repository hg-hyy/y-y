// The change summary under a finished reply: how many files the turn
// changed and by how many lines, every changed file by name, and a way to
// open the Changes tab in the panel beside the chat.
package app

import (
	"fmt"
	"path/filepath"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"yy/internal/ui/kit"
)

// fileChange is one file a turn changed, summed over every step that
// touched it.
type fileChange struct {
	Path           string
	Name           string
	Added, Removed int
	Count          int
	// Kind is what the file is by its path, for the row's label and the
	// header's composition tooltip.
	Kind changeKind
}

// turnFileChanges collects the files a turn's steps changed, in the order
// they were first touched, with the added and removed lines summed over
// every step that touched each file. A step without a file change, or
// without details, contributes nothing.
func turnFileChanges(steps []*step) []fileChange {
	var out []fileChange
	for _, st := range steps {
		if st == nil || st.detail == nil {
			continue
		}
		d := st.detail.Peek().resolve()
		if !d.HasFile || d.File == "" {
			continue
		}
		found := false
		for i := range out {
			if sameFilePath(out[i].Path, d.File) {
				out[i].Added += d.Added
				out[i].Removed += d.Removed
				out[i].Count++
				found = true
				break
			}
		}
		if found {
			continue
		}
		out = append(out, fileChange{
			Path:    d.File,
			Name:    filepath.Base(d.File),
			Added:   d.Added,
			Removed: d.Removed,
			Count:   1,
			Kind:    changeKindOf(d.File),
		})
	}
	return out
}

// turnChangeTotals sums the added and removed lines of the changed files.
func turnChangeTotals(changes []fileChange) (added, removed int) {
	for _, c := range changes {
		added += c.Added
		removed += c.Removed
	}
	return added, removed
}

// turnChangesSummary is the card's title line: how many files changed.
func turnChangesSummary(n int) string {
	if n == 1 {
		return tr("Changed 1 file", "改动了 1 个文件")
	}
	return fmt.Sprintf(tr("Changed %d files", "改动了 %d 个文件"), n)
}

// turnChangesFold is the card's fold: it starts open, listing every
// changed file, and the title row folds it down to the title alone.
func (a *app) turnChangesFold(t *turn) *ui.Signal[bool] {
	if t.changesFolded == nil {
		t.changesFolded = ui.NewSignal(false)
	}
	return t.changesFolded
}

// turnChangesCard shows under a finished reply that changed files: the
// file count with the total added and removed lines, every changed file
// with its own counts that opens its own change, and a footer at the
// bottom right that opens the Changes tab. The title row folds the card
// down to the title alone and opens it again.
func (a *app) turnChangesCard(t *turn) {
	ui.Show(func() bool {
		return t != nil && t.done != nil && t.done.Get() && len(turnFileChanges(t.steps.Peek())) > 0
	}, func() {
		changes := turnFileChanges(t.steps.Peek())
		added, removed := turnChangeTotals(changes)
		root := a.stepRoot(t)
		fold := a.turnChangesFold(t)
		ui.Column().Style(s.Width(s.Fill), s.Padding(9, 12), s.Radius(12),
			s.Background(bgField), s.BorderWidth(1), s.BorderColor(fgLine), s.Gap(6)).Children(func() {
			ui.Dynamic(func() {
				// A dynamic block does not pass the outer gap down.
				ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
					a.turnChangesHeader(changes, added, removed, fold)
					ui.Show(func() bool { return !fold.Get() }, func() {
						for _, c := range changes {
							change := c
							ui.ButtonBase().Label(tr("Changes to ", "改动：")+change.Name).
								Tooltip(change.Kind.hint()+" · "+tr("Show this file's change", "查看这个文件的改动")).
								OnClick(func() { a.openTurnFileChange(change.Path, t.storeKey) }).
								Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(7), s.Padding(3, 6), s.MarginX(-6),
									s.Radius(7), s.Cursor(s.CursorPointer), s.Hover(s.Background(bgFieldHover))).
								Children(func() {
									ui.Text(change.Name).Style(s.FontSize(12), s.TextColor(fgText),
										s.MaxLines(1), s.NoShrink(true))
									ui.Text(changeDirText(root, change.Path)).Style(s.FontSize(11),
										s.TextColor(fgFaint), s.Grow(1), s.MinWidth(0), s.MaxLines(1),
										s.Ellipsis("…"))
									ui.Text(fmt.Sprintf("+%d", change.Added)).
										Style(s.FontSize(11), s.TextColor(fgStepAdd), s.MaxLines(1), s.NoShrink(true))
									ui.Text(fmt.Sprintf("-%d", change.Removed)).
										Style(s.FontSize(11), s.TextColor(fgDanger), s.MaxLines(1), s.NoShrink(true))
									ui.Text(change.Kind.label()).Style(s.FontSize(10), s.TextColor(fgMuted),
										s.Background(bgFieldHover), s.Padding(1, 5), s.Radius(999), s.NoShrink(true))
									ui.Icon(kit.ChevronRightIcon).Style(s.FontSize(10), s.TextColor(fgFaint))
								})
						}
						ui.ButtonBase().Label(tr("Open in panel", "在面板中打开")).
							Tooltip(tr("Open the Changes tab in the panel", "在面板中打开改动对比")).
							OnClick(a.openTurnChanges).
							Style(s.AlignSelf(s.End), s.Height(24), s.Padding(2, 4), s.Radius(6), s.Align(s.Center),
								s.Gap(3), s.Cursor(s.CursorPointer), s.Hover(s.Background(bgFieldHover))).
							Children(func() {
								ui.Text(tr("Open in panel", "在面板中打开")).Style(s.FontSize(12), s.TextColor(fgAccent))
								ui.Icon(kit.ChevronRightIcon).Style(s.FontSize(10), s.TextColor(fgAccent))
							})
					}, nil)
				})
			})
		})
	}, nil)
}

// turnChangesHeader is the card's title row: the file count with the
// totals, and a chevron that folds the card down to the title and opens
// it again.
func (a *app) turnChangesHeader(changes []fileChange, added, removed int, fold *ui.Signal[bool]) {
	summary := turnChangesSummary(len(changes))
	tip := tr("Show or hide the changed files", "展开或收起改动文件")
	if comp := turnChangeComposition(changes); comp != "" {
		tip += " · " + comp
	}
	ui.ButtonBase().Label(summary).
		Tooltip(tip).
		OnClick(func() { fold.Set(!fold.Peek()) }).
		Style(s.Width(s.Fill), s.Height(30), s.Align(s.Center), s.Gap(7), s.Padding(0), s.Radius(7),
			s.Cursor(s.CursorPointer), s.Hover(s.Background(bgFieldHover))).
		Children(func() {
			ui.Icon(kit.DiffIcon).Style(s.FontSize(13), s.TextColor(fgMuted))
			ui.Text(summary).
				Style(s.FontSize(12.5), s.FontWeight(s.Medium), s.TextColor(fgText),
					s.Grow(1), s.MinWidth(0), s.MaxLines(1))
			ui.Text(fmt.Sprintf("+%d", added)).Style(s.FontSize(11.5), s.TextColor(fgStepAdd), s.MaxLines(1))
			ui.Text(fmt.Sprintf("-%d", removed)).Style(s.FontSize(11.5), s.TextColor(fgDanger), s.MaxLines(1))
			ui.Icon(func() *ui.SVG {
				if fold.Get() {
					return kit.ChevronRightIcon
				}
				return kit.ChevronDownIcon
			}).Style(s.FontSize(11), s.TextColor(fgMuted))
		})
}

// changeDirText is the folder a changed file sits in: relative to the
// chat's root when the file is inside it, else shortened from home; empty
// when the file is at the root itself.
func changeDirText(root, file string) string {
	dir := filepath.Dir(file)
	if root != "" {
		if rel, err := filepath.Rel(root, dir); err == nil && !strings.HasPrefix(rel, "..") {
			if rel == "." {
				return ""
			}
			return filepath.ToSlash(rel)
		}
	}
	if dir == "." || dir == "" || dir == file {
		return ""
	}
	return filepath.ToSlash(shortPath(dir))
}

// openTurnChanges opens the panel on its Changes tab.
func (a *app) openTurnChanges() {
	a.refreshDiff()
	a.panel.Set(true)
	a.panelTab.Set(tabDiff)
}

// openTurnFileChange opens the Changes tab on the change turn made to
// file, falling back to the newest change of the file or the file itself.
func (a *app) openTurnFileChange(file string, turn int) {
	if file == "" {
		return
	}
	a.refreshDiff()
	for _, c := range a.diffChanges.Peek() {
		if c.Turn == turn && sameFilePath(c.Path, file) {
			a.diffSel.Set(c.ID)
			a.panel.Set(true)
			a.panelTab.Set(tabDiff)
			return
		}
	}
	a.openStepFile(file)
}
