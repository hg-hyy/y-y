// Diff: the chat's files as a list, each with its version timeline, and
// the comparison of any two versions of one file. The list replaces the
// flat rows of the chat's changes; the git sources keep their flat rows.
package app

import (
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"yy/internal/ui/kit"
)

// diffFileSummaryText is the line above the chat's files: how many files
// changed and the lines added and deleted over all of their edits.
func diffFileSummaryText(files []diffFile) string {
	add, del := 0, 0
	for _, f := range files {
		a, d := diffFileTotal(f)
		add += a
		del += d
	}
	return fmt.Sprintf(tr("%d files, +%d -%d", "%d 个文件，+%d -%d"), len(files), add, del)
}

// diffCountTexts adds the +N and -M counts of a change, a version or a
// file that has lines to count.
func diffCountTexts(add, del int) {
	if add == 0 && del == 0 {
		return
	}
	ui.Text(fmt.Sprintf("+%d", add)).Style(s.FontSize(10.5), s.TextColor(fgStepAdd), s.NoShrink(true), s.MaxLines(1))
	ui.Text(fmt.Sprintf("-%d", del)).Style(s.FontSize(10.5), s.TextColor(fgDanger), s.NoShrink(true), s.MaxLines(1))
}

// diffEditCountText names how many edits a file has in the chat.
func diffEditCountText(n int) string {
	if n == 1 {
		return tr("1 edit", "1 次编辑")
	}
	return fmt.Sprintf(tr("%d edits", "%d 次编辑"), n)
}

// diffTurnRangeText names the turns a file changed in.
func diffTurnRangeText(first, last int) string {
	if first == last {
		return fmt.Sprintf(tr("turn %d", "第 %d 轮"), first)
	}
	return fmt.Sprintf(tr("turns %d–%d", "第 %d–%d 轮"), first, last)
}

// diffNodeMeta names where a version was made: the turn, the step within
// the turn and the time of the saved copy, or that v0 is the file before
// the first edit.
func diffNodeMeta(v diffVersion) string {
	if v.Change < 0 {
		return tr("before the first edit", "首次编辑前")
	}
	turn := v.Turn
	if turn <= 0 {
		turn = 1
	}
	step := v.Step
	if step <= 0 {
		step = 1
	}
	if v.At.IsZero() {
		return fmt.Sprintf(tr("turn %d · step %d", "第 %d 轮 · 步骤 %d"), turn, step)
	}
	return fmt.Sprintf(tr("turn %d · step %d · %s", "第 %d 轮 · 步骤 %d · %s"), turn, step, v.At.Local().Format("15:04:05"))
}

// diffNodeTooltip says what pressing a timeline node does, or why the
// version cannot be shown.
func diffNodeTooltip(v diffVersion) string {
	if v.Err != "" {
		return v.Err
	}
	if v.Change < 0 {
		return tr("The file before the first edit in this chat", "本次聊天首次编辑前的文件")
	}
	return tr("Show this edit", "查看这次编辑")
}

// diffFileList is the chat source's list: one row per changed file, with
// its version timeline under it while open.
func (a *app) diffFileList() {
	ui.DynamicOn(func() [2]int {
		open := a.diffOpenSig().Get()
		h := 17
		for k, v := range open {
			if !v {
				continue
			}
			for i := 0; i < len(k); i++ {
				h = h*31 + int(k[i])
			}
			h = h*31 + 7
		}
		return [2]int{a.diffRev.Get(), h}
	}, func(key [2]int) {
		files := groupDiffFiles(a.diffChanges.Peek())
		open := a.diffOpenSig().Peek()
		rows := 0
		for _, f := range files {
			rows++
			if open[f.Key] {
				rows += len(diffVersions(f))
			}
		}
		// A few rows at most: the list scrolls when a chat changed many
		// files, leaving the diff below its room.
		h := float32(rows*28 + 8)
		if h > 220 {
			h = 220
		}
		ui.Row().Style(s.Width(s.Fill), s.Height(22), s.Align(s.Center), s.Padding(0, 10)).Children(func() {
			ui.Text(func() string { return diffFileSummaryText(files) }).
				Style(s.FontSize(10.5), s.TextColor(fgFaint), s.MaxLines(1))
		})
		ui.ScrollView().Style(s.Width(s.Fill), s.Height(h), s.MinHeight(0)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Padding(4), s.Gap(1)).Children(func() {
				for _, f := range files {
					a.diffFileRow(f)
					if !open[f.Key] {
						continue
					}
					for _, v := range diffVersions(f) {
						a.diffNodeRow(f, v)
					}
				}
			})
		})
	})
}

// diffFileRow is one file of the chat source: a press shows its newest
// change and opens or closes its version timeline.
func (a *app) diffFileRow(f diffFile) {
	open := a.diffOpenSig().Peek()[f.Key]
	selected := func() bool {
		sel := a.diffSel.Get()
		for _, c := range f.Changes {
			if c.ID == sel {
				return true
			}
		}
		return false
	}
	chevron := kit.ChevronRightIcon
	if open {
		chevron = kit.ChevronDownIcon
	}
	add, del := diffFileTotal(f)
	ui.ButtonBase().Label(f.Name).Tooltip(f.Path).OnClick(func() { a.clickDiffFile(f) }).
		Style(s.Width(s.Fill), s.Height(30), s.Align(s.Center), s.Gap(8), s.Padding(0, 8),
			s.Radius(7), s.Cursor(s.CursorPointer),
			s.Background(func() s.Color {
				if selected() {
					return bgFieldHover
				}
				return s.Transparent
			}),
			s.Hover(s.Background(bgField))).
		Children(func() {
			ui.Icon(chevron).Style(s.FontSize(11), s.TextColor(fgFaint))
			ui.Icon(kit.FileIcon).Style(s.FontSize(13), s.TextColor(fgAccent))
			ui.Text(f.Name).Style(s.Grow(1), s.MinWidth(0), s.FontSize(12), s.TextColor(fgText), s.MaxLines(1))
			ui.Text(diffEditCountText(len(f.Changes))).Style(s.FontSize(10), s.TextColor(fgMuted), s.NoShrink(true), s.MaxLines(1))
			diffCountTexts(add, del)
			if first, last := diffFileTurns(f); first > 0 {
				ui.Text(diffTurnRangeText(first, last)).Style(s.FontSize(10), s.TextColor(fgFaint), s.NoShrink(true), s.MaxLines(1))
			}
		})
}

// diffNodeRow is one version of a file in its timeline: the name of the
// version, when and where it was made, and the lines its edit added and
// deleted. A press shows that edit, or picks the version to compare with
// while a comparison is being picked.
func (a *app) diffNodeRow(f diffFile, v diffVersion) {
	selected := func() bool {
		cmp := a.diffCmpSig().Get()
		if cmp.From != "" {
			return cmp.From == v.ID || cmp.To == v.ID
		}
		if v.Change >= 0 {
			return a.diffSel.Get() == f.Changes[v.Change].ID
		}
		return a.diffNodeSig().Get() == v.ID
	}
	nameColor := fgMuted
	if v.Change >= 0 && v.Change == len(f.Changes)-1 {
		nameColor = fgAccent
	}
	ui.ButtonBase().Label(v.Name).Tooltip(diffNodeTooltip(v)).OnClick(func() { a.clickDiffNode(f, v) }).
		Style(s.Width(s.Fill), s.Height(26), s.Align(s.Center), s.Gap(8), s.Padding(0, 8),
			s.Radius(7), s.Cursor(s.CursorPointer),
			s.Background(func() s.Color {
				if selected() {
					return bgFieldHover
				}
				return s.Transparent
			}),
			s.Hover(s.Background(bgField))).
		Children(func() {
			ui.Box().Style(s.Width(14))
			ui.Text(v.Name).Style(s.FontSize(11), s.TextColor(nameColor), s.NoShrink(true), s.MaxLines(1))
			ui.Text(diffNodeMeta(v)).Style(s.Grow(1), s.MinWidth(0), s.FontSize(10), s.TextColor(fgFaint), s.MaxLines(1))
			if v.Err == "" {
				diffCountTexts(v.Add, v.Del)
			}
			if v.Change >= 0 {
				ui.Text(artifactActionName(v.Action)).Style(s.FontSize(10), s.TextColor(fgMuted),
					s.Padding(2, 6), s.Radius(999), s.Background(bgField))
				if v.Undone {
					ui.Text(tr("Undone", "已撤销")).Style(s.FontSize(10), s.TextColor(fgMuted),
						s.Padding(2, 6), s.Radius(999), s.Background(bgField))
				}
			}
		})
}

// clickDiffFile picks a file: its newest change is shown, and its timeline
// opens or closes.
func (a *app) clickDiffFile(f diffFile) {
	a.diffCmpSig().Set(diffCompare{})
	if n := len(f.Changes); n > 0 {
		newest := f.Changes[n-1]
		a.diffSel.Set(newest.ID)
		a.diffNodeSig().Set(newest.ID)
	}
	open := a.diffOpenSig()
	m := open.Peek()
	next := make(map[string]bool, len(m)+1)
	for k, v := range m {
		next[k] = v
	}
	next[f.Key] = !m[f.Key]
	open.Set(next)
}

// clickDiffNode picks a version: while a comparison is being picked the
// version becomes its other side; otherwise the edit that made it is shown
// and any comparison ends.
func (a *app) clickDiffNode(f diffFile, v diffVersion) {
	cmp := a.diffCmpSig().Peek()
	if cmp.Picking() {
		if cmp.From == v.ID {
			a.diffCmpSig().Set(diffCompare{})
			a.toast(tr("Pick another version to compare with.", "请选择另一个版本进行对比。"))
			return
		}
		a.diffCmpSig().Set(diffCompare{File: f.Key, From: cmp.From, To: v.ID})
		a.pickDiffNode(f, v)
		return
	}
	a.diffCmpSig().Set(diffCompare{})
	a.pickDiffNode(f, v)
}

// pickDiffNode makes v the node and the edit that made it the change on
// show; v0 is right before the oldest edit, so that edit is shown.
func (a *app) pickDiffNode(f diffFile, v diffVersion) {
	a.diffNodeSig().Set(v.ID)
	if v.Change >= 0 {
		a.diffSel.Set(f.Changes[v.Change].ID)
	} else if len(f.Changes) > 0 {
		a.diffSel.Set(f.Changes[0].ID)
	}
}

// startDiffCompare begins picking the second version to compare with the
// version on show: the next version pressed is the other side.
func (a *app) startDiffCompare(c diffChange) {
	for _, f := range groupDiffFiles(a.diffChanges.Peek()) {
		if !fileHasChange(f, c.ID) {
			continue
		}
		from := a.diffNodeSig().Peek()
		if from != c.ID && from != diffV0ID(f.Key) {
			from = c.ID
		}
		a.diffCmpSig().Set(diffCompare{File: f.Key, From: from})
		return
	}
}

// cancelDiffCompare ends a comparison, or the picking of one.
func (a *app) cancelDiffCompare() {
	a.diffCmpSig().Set(diffCompare{})
}

// diffCompareDetail shows the two versions picked in the diff viewer: the
// first on the old side and the second on the new side, read-only, with no
// hunk actions.
func (a *app) diffCompareDetail(k diffViewKey) {
	f, from, to, ok := compareIn(groupDiffFiles(a.diffChanges.Peek()), k.Cmp)
	if !ok {
		return
	}
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Padding(8, 10)).Children(func() {
		ui.Text(from.Name+" → "+to.Name).Style(s.FontSize(10), s.TextColor(fgFaint), s.NoShrink(true), s.MaxLines(1))
		ui.Text(shortPath(f.Path)).Style(s.Grow(1), s.MinWidth(0), s.FontSize(11), s.TextColor(fgMuted), s.MaxLines(1))
		if from.Err == "" && to.Err == "" {
			diffCountTexts(diffTextStats(from.Text, to.Text))
		}
		ui.Button(tr("Cancel", "取消")).OnClick(a.cancelDiffCompare)
	})
	for _, side := range []diffVersion{from, to} {
		if side.Err == "" {
			continue
		}
		ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Align(s.Center),
			s.Justify(s.Center), s.Padding(20)).Children(func() {
			ui.Text(side.Err).Style(s.FontSize(11.5), s.TextColor(fgDanger), s.MaxLines(4))
		})
		return
	}
	a.diffViewer(k, from.Text, to.Text, f.Path, false)
}
