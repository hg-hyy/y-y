// Diff: the file changes the agent made in the chat on show (or a
// read-only git diff of the working folder, staged changes, HEAD, a branch
// or a worktree against its base), shown with mygo's diff viewer one file
// at a time, unified or split, with an undo of the last turn's changes in
// the panel itself.
package app

import (
	"fmt"
	"path/filepath"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"yy/internal/ui/kit"
)

// The layouts the diff viewer shows in.
const (
	diffUnifiedLayout = iota
	diffSplitLayout
)

// The diff list's split: its default height above the diff, and the
// least room either pane keeps.
const (
	diffListDefaultH float32 = 172
	diffListMinH     float32 = 58
	diffDetailMinH   float32 = 120
)

// diffChange is one change kept in the file history for the chat on show:
// the file before and after the change, and whether an undo took it back.
type diffChange struct {
	ID      string // the history entry's id
	Path    string
	Name    string
	Turn    int
	Action  string // "Created", "Updated", "Edited", "Deleted" or "Renamed"
	Created bool
	Undone  bool
	Old     string // the file before the change
	New     string // the file after it: the next change's old text, or the file as it stands now
	Add     int    // lines added, for the +N count of the list and the detail
	Del     int    // lines deleted, for the -M count
	Err     string // why the change cannot be shown
	// At and Step are display-only: when the change was made and which
	// step of its turn it is, for the version timeline.
	At   time.Time
	Step int
}

// diffViewKey names what the diff viewer on show is made for: the change
// selected, the layout, the two versions compared, and the reading of the
// changes it came from.
type diffViewKey struct {
	ID     string
	Layout int
	Rev    int
	Cmp    diffCompare
}

// diffChangesLoader reads a chat's kept changes for refreshDiff; a test
// replaces it to count the reads a chat switch makes.
var diffChangesLoader = loadDiffChanges

// refreshDiff reads the changes of the Diff tab's source again and has the
// diff viewer made anew with them: the chat's kept file changes, or the
// read-only git diff of the source picked. The change on show stays
// selected while it is still there; otherwise the first is.
func (a *app) refreshDiff() {
	a.diffStale = false
	sid := ""
	root := ""
	if a.cur != nil {
		sid = a.cur.sid
		root = a.chatRoot(a.cur)
	}
	sel := a.diffGitSig().Peek()
	if sel.src == srcWorktreeBase && (a.cur == nil || a.cur.worktree == "") {
		// The chat left its worktree: the worktree source is gone.
		sel = gitDiffSelection{}
		a.diffGitSig().Set(sel)
	}
	var list []diffChange
	note := ""
	if sel.src == srcChat {
		list = diffChangesLoader(sid, root)
		var turns []*turn
		if a.turns != nil {
			turns = a.turns.Peek()
		}
		annotateDiffChanges(list, turns)
	} else {
		dir, base := a.gitDiffDirBase(sel)
		var err error
		list, err = loadGitDiffChanges(dir, sel, base)
		if err != nil {
			note = gitDiffErrText(err)
		}
	}
	a.diffNoteSig().Set(note)
	a.diffChanges.Set(list)
	want := a.diffSel.Peek()
	found := false
	for _, c := range list {
		if c.ID == want {
			found = true
			break
		}
	}
	if !found {
		if len(list) > 0 {
			a.diffSel.Set(list[0].ID)
		} else {
			a.diffSel.Set("")
		}
	}
	a.syncDiffView(list)
	a.diffRev.Update(func(n int) int { return n + 1 })
}

// showDiff opens the panel on the file changes of the chat on show.
func (a *app) showDiff() {
	a.panel.Set(true)
	a.refreshDiff()
	a.panelTab.Set(tabDiff)
}

// selectedDiffChange is the change the Diff tab shows: the one selected
// while it is still there, otherwise the newest.
func (a *app) selectedDiffChange() (diffChange, bool) {
	list := a.diffChanges.Peek()
	sel := a.diffSel.Peek()
	for _, c := range list {
		if c.ID == sel {
			return c, true
		}
	}
	if len(list) > 0 {
		return list[0], true
	}
	return diffChange{}, false
}

// diffPanel is the Diff tab: its header with the view switch and the undo
// button, the changed files, and the change on show.
func (a *app) diffPanel() {
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Height(38), s.Align(s.Center), s.Gap(4),
			s.Padding(0, 5)).Children(func() {
			ui.Row().Style(s.Grow(1), s.Align(s.Center), s.Gap(6), s.Padding(0, 4)).Children(func() {
				ui.Icon(kit.DiffIcon).Style(s.FontSize(13), s.TextColor(fgMuted))
				ui.Text(tr("Changes", "改动")).Style(s.FontSize(12), s.TextColor(fgText), s.MaxLines(1))
				a.diffSourceButton()
			})
			a.iconToggleButton(func() string {
				if a.diffLayout.Get() == diffUnifiedLayout {
					return tr("Split view", "分栏视图")
				}
				return tr("Unified view", "统一视图")
			}, func() *ui.SVG {
				if a.diffLayout.Get() == diffUnifiedLayout {
					return kit.SplitIcon
				}
				return kit.UnifiedIcon
			}, func() {
				if a.diffLayout.Peek() == diffUnifiedLayout {
					a.diffLayout.Set(diffSplitLayout)
					a.widenPanelForSplit()
				} else {
					a.diffLayout.Set(diffUnifiedLayout)
					a.restoreSplitSidebar()
				}
			})
			a.iconButton(tr("Undo last turn", "撤销上一轮改动"), kit.UndoIcon, a.undoFiles)
		})
		// The worktree source is where a worktree chat's branch goes back to
		// its base: the merge and discard actions sit just under the header.
		ui.Show(func() bool {
			return a.diffGitSig().Get().src == srcWorktreeBase && a.cur != nil && a.cur.worktree != ""
		}, func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6), s.Padding(0, 10, 6, 10)).Children(func() {
				ui.Spacer()
				ui.Button(func() string { return mergeTargetLabel(a.cur) }).
					OnClick(func() { a.askMergeWorktree(a.cur) })
				ui.Button(tr("Discard worktree…", "丢弃工作树…")).
					OnClick(func() { a.askDiscardWorktree(a.cur) })
			})
		}, nil)
		ui.Box().Style(s.Height(1), s.Background(fgLine))
		ui.Show(func() bool {
			a.diffGitSig().Get()
			return len(a.diffChanges.Get()) == 0
		}, func() {
			ui.Column().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Padding(20)).Children(func() {
				ui.Text(func() string { return a.diffEmptyText() }).
					Style(s.FontSize(11.5), s.TextColor(fgFaint), s.MaxLines(3))
			})
		}, a.diffBody)
	})
}

// diffBody is the changes tab with something to show: the changed files
// above, the change on show below, with a divider between them that the
// user drags to give either pane more room. The list never grows past
// its rows.
func (a *app) diffBody() {
	limits := func(h int) ui.SplitLimits {
		return ui.SplitLimits{FirstMin: diffListMinH, FirstMax: float32(h), SecondMin: diffDetailMinH}
	}
	sp := ui.SplitVertical(a.diffView().listH, func() {
		ui.DynamicOn(func() int {
			if a.diffGitSig().Get().src == srcChat {
				return 1
			}
			return 0
		}, func(kind int) {
			if kind == 1 {
				a.diffFileList()
			} else {
				a.diffGitList()
			}
		})
	}, a.diffDetail).
		Limits(limits(a.diffListContentH())).
		Reset(diffListDefaultH)
	sp.Style(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0))
	ui.Watch(func() int { return a.diffListContentH() }, func(h, _ int) {
		sp.Limits(limits(h))
	})
}

// diffListContentH is the height the changed files list needs for all of
// its rows: the summary line above them and the rows, the chat's files
// with the timelines open (30 high for a file, 26 for a version), or a
// git source's flat rows (30 each), with the list's padding and gaps.
func (a *app) diffListContentH() int {
	rows, height := 0, 22+8
	if a.diffGitSig().Get().src == srcChat {
		files := groupDiffFiles(a.diffChanges.Get())
		open := a.diffOpenSig().Get()
		for _, f := range files {
			rows++
			height += 30
			if open[f.Key] {
				n := len(diffVersions(f))
				rows += n
				height += 26 * n
			}
		}
	} else {
		rows = len(a.diffChanges.Get())
		height += 30 * rows
	}
	if rows > 0 {
		height += rows - 1
	}
	return height
}

// diffGitList is a git source's list: the changed files newest first as
// flat rows, scrolling when there are many.
func (a *app) diffGitList() {
	ui.DynamicOn(func() int { return len(a.diffChanges.Get()) }, func(n int) {
		ui.Row().Style(s.Width(s.Fill), s.Height(22), s.Align(s.Center), s.Padding(0, 10)).Children(func() {
			ui.Text(func() string { return diffSummaryText(a.diffChanges.Get()) }).
				Style(s.FontSize(10.5), s.TextColor(fgFaint), s.MaxLines(1))
		})
		ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Padding(4), s.Gap(1)).Children(func() {
				ui.For(a.diffChanges, func(c diffChange) string { return c.ID }, func(c diffChange) {
					a.diffRow(c)
				})
			})
		})
	})
}

// diffRow is one changed file in the changes list: a press shows its diff.
// Its label names the turn for the chat's changes, so two changes of one
// file are told apart; every row shows the lines added and deleted (+N -M).
func (a *app) diffRow(c diffChange) {
	selected := func() bool { return a.diffSel.Get() == c.ID }
	turn := fmt.Sprintf(tr("turn %d", "第 %d 轮"), c.Turn)
	label := c.Name
	if c.Turn > 0 {
		label += " (" + turn + ")"
	}
	ui.ButtonBase().Label(label).Tooltip(c.Path).OnClick(func() { a.diffSel.Set(c.ID) }).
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
			ui.Icon(kit.FileIcon).Style(s.FontSize(13), s.TextColor(func() s.Color {
				if c.Undone {
					return fgFaint
				}
				return fgAccent
			}))
			ui.Text(c.Name).Style(s.Grow(1), s.MinWidth(0), s.FontSize(12), s.TextColor(fgText), s.MaxLines(1))
			a.diffStatsTexts(c)
			ui.Text(artifactActionName(c.Action)).Style(s.FontSize(10), s.TextColor(fgMuted),
				s.Padding(2, 6), s.Radius(999), s.Background(bgField))
			if c.Undone {
				ui.Text(tr("Undone", "已撤销")).Style(s.FontSize(10), s.TextColor(fgMuted),
					s.Padding(2, 6), s.Radius(999), s.Background(bgField))
			}
			if c.Turn > 0 {
				ui.Text(turn).Style(s.FontSize(10), s.TextColor(fgFaint))
			}
		})
}

// diffStatsTexts adds the +N and -M counts of a change that can be shown
// and has lines to count; a binary or unreadable change shows none.
func (a *app) diffStatsTexts(c diffChange) {
	if c.Err != "" || (c.Add == 0 && c.Del == 0) {
		return
	}
	ui.Text(fmt.Sprintf("+%d", c.Add)).Style(s.FontSize(10.5), s.TextColor(fgStepAdd), s.MaxLines(1), s.NoShrink(true))
	ui.Text(fmt.Sprintf("-%d", c.Del)).Style(s.FontSize(10.5), s.TextColor(fgDanger), s.MaxLines(1), s.NoShrink(true))
}

// diffDetail is the change on show, or the comparison of two versions of
// its file: its file and status, then the diff viewer, or why there is
// none.
func (a *app) diffDetail() {
	ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
		ui.DynamicOn(func() diffViewKey {
			return diffViewKey{ID: a.diffSel.Get(), Layout: a.diffLayout.Get(), Rev: a.diffRev.Get(), Cmp: a.diffCmpSig().Get()}
		}, func(k diffViewKey) {
			if prev := a.diffState; prev != nil && prev.Layout == editor.DiffSplit && prev.SplitPercent > 0 {
				a.diffView().splitPct = prev.SplitPercent
			}
			a.diffState = nil
			if k.Cmp.Active() {
				a.diffCompareDetail(k)
				return
			}
			c, ok := a.selectedDiffChange()
			if !ok {
				return
			}
			chat := a.diffGitSig().Peek().src == srcChat
			ui.Column().Style(s.Width(s.Fill), s.Gap(6), s.Padding(8, 10)).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
					if scope := a.diffSourceScope(); scope != "" {
						ui.Text(scope).Style(s.FontSize(10), s.TextColor(fgMuted), s.Padding(2, 6), s.Radius(6),
							s.Background(bgField), s.NoShrink(true), s.MaxLines(1))
					}
					// The path sits on its own tinted strip, in the main
					// text color, so it stays readable and never collides
					// with the badges beside it on a narrow panel.
					ui.Text(shortPath(c.Path)).Style(s.Grow(1), s.MinWidth(0), s.FontSize(11),
						s.TextColor(fgText), s.Background(bgField), s.Padding(2, 6), s.Radius(6),
						s.MaxLines(1), s.Ellipsis("…"))
					a.diffStatsTexts(c)
					ui.Text(artifactActionName(c.Action)).Style(s.FontSize(10), s.TextColor(fgMuted),
						s.Padding(2, 6), s.Radius(999), s.Background(bgField), s.NoShrink(true))
					if c.Undone {
						ui.Text(tr("Undone", "已撤销")).Style(s.FontSize(10), s.TextColor(fgMuted),
							s.Padding(2, 6), s.Radius(999), s.Background(bgField), s.NoShrink(true))
					}
				})
				if chat && !c.Undone && c.Err == "" && !k.Cmp.Picking() {
					ui.Row().Style(s.Width(s.Fill), s.Justify(s.End)).Children(func() {
						ui.Button(tr("Compare versions…", "对比其他版本")).OnClick(func() { a.startDiffCompare(c) })
					})
				}
				if k.Cmp.Picking() {
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
						ui.Text(tr("Pick another version to compare with.", "请选择另一个版本进行对比。")).
							Style(s.Grow(1), s.MinWidth(0), s.FontSize(10), s.TextColor(fgMuted), s.MaxLines(1))
						ui.Button(tr("Cancel", "取消")).OnClick(a.cancelDiffCompare)
					})
				}
			})
			if c.Undone {
				ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Align(s.Center),
					s.Justify(s.Center), s.Padding(20)).Children(func() {
					ui.Text(fmt.Sprintf(tr("This change was undone: the file is back to how it was before turn %d.",
						"该改动已撤销：文件已恢复到第 %d 轮之前的状态。"), c.Turn)).
						Style(s.FontSize(11.5), s.TextColor(fgFaint), s.MaxLines(4))
				})
				return
			}
			if c.Err != "" {
				ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Align(s.Center),
					s.Justify(s.Center), s.Padding(20)).Children(func() {
					ui.Text(c.Err).Style(s.FontSize(11.5), s.TextColor(fgDanger), s.MaxLines(4))
				})
				return
			}
			a.diffViewer(k, c.Old, c.New, c.Path, chat)
		})
	})
}

// diffViewer makes the diff viewer for oldText -> newText read-only and
// keeps it in a.diffState. With hunkActions the viewer offers on each hunk
// a button that undoes that hunk in the file on disk; only the chat's own
// changes offer it.
func (a *app) diffViewer(k diffViewKey, oldText, newText, path string, hunkActions bool) {
	layout := editor.DiffUnified
	if k.Layout == diffSplitLayout {
		layout = editor.DiffSplit
	}
	view := a.diffView()
	d := &editor.DiffState{
		Old:      editor.NewBuffer(oldText),
		New:      editor.NewBuffer(newText),
		Layout:   layout,
		Editable: false,
		// The viewer keeps its own scroll bars for the horizontal one,
		// which long lines scroll sideways with, its thumb showing with
		// the pointer away. The vertical bar, with the viewer's green
		// change marks, runs under the app's own column at the right (the
		// plain scroll bar or the minimap), which paints the panel's
		// ground over it.
		KeepScrollbars: true,
		HunkActions:    hunkActions,
	}
	if layout == editor.DiffSplit {
		// The sides stay where the user dragged the line between them,
		// across the viewer being made anew as the changes are read again.
		d.SplitPercent = view.splitPct
	}
	if hunkActions {
		d.RenderHunkActions = a.renderDiffHunkActions
	}
	if lang := editor.LanguageFor(filepath.Base(path)); lang != nil {
		d.Old.SetLanguage(lang)
		d.New.SetLanguage(lang)
	}
	a.diffState = d
	sb, mm := &view.sb, &view.mm
	sb.reset(d)
	mm.reset(d)
	d.OnView = func() {
		if d.Layout == editor.DiffSplit && d.SplitPercent > 0 {
			view.splitPct = d.SplitPercent
		}
		sb.repaint()
		mm.repaint()
	}
	ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Padding(0, 8, 8, 8)).Children(func() {
		ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0),
			s.Background(bgField), s.Radius(10), s.BorderWidth(1), s.BorderColor(fgBorder),
			s.Overflow(s.Clip)).Children(func() {
			// The viewer takes the whole box: the app's own column (the
			// minimap switch picks it) lies over the viewer's vertical bar
			// at the right, and the viewer's horizontal bar runs along the
			// bottom, short of that column.
			ui.Box().Style(s.Grow(1), s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0),
				s.Position(s.Relative)).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0)).Children(func() {
					editor.DiffView(d).Style(s.Grow(1), s.MinWidth(0), s.Height(s.Fill), s.MinHeight(0))
					// The minimap's room beside the code, kept out of the
					// viewer's width so the column never covers the text.
					ui.Box().Style(s.Width(func() float32 {
						if a.minimapOn() {
							return diffMiniW
						}
						return 0
					}), s.Height(s.Fill), s.NoShrink(true))
				})
				ui.DynamicOn(func() bool { return a.minimapOn() }, func(on bool) {
					if on {
						// The minimap takes the vertical bar's place: the
						// bar is covered beside it, and takes no pointer.
						ui.Box().Style(s.Position(s.Absolute), s.Top(0), s.Bottom(0), s.Right(diffMiniW),
							s.Width(diffViewerBarW), s.Background(bgField)).
							OnPointer(func(ui.PointerEvent) {})
						mm.view()
					} else {
						sb.view()
					}
				})
			})
		})
	})
}
