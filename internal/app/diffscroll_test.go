package app

import (
	"encoding/json"
	"fmt"
	"math"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// diffScrollApp builds an app on a git project with files changed files,
// each lines lines long with a change every tenth line, and opens the
// Diff tab on its unstaged changes: the first file's diff is longer than
// the viewer's room.
func diffScrollApp(t *testing.T, files, lines int) (*app, *ui.Tester) {
	t.Helper()
	dir := newGitDiffRepo(t)
	write := func(changed bool) {
		for i := range files {
			var b strings.Builder
			for l := range lines {
				if changed && l%10 == 0 {
					fmt.Fprintf(&b, "changed %d of file %d\n", l, i)
				} else {
					fmt.Fprintf(&b, "line %d of file %d\n", l, i)
				}
			}
			writeTestFile(t, filepath.Join(dir, fmt.Sprintf("f%02d.txt", i)), b.String())
		}
	}
	write(false)
	runTestGit(t, dir, "add", "-A")
	runTestGit(t, dir, "commit", "-q", "-m", "base")
	write(true)
	_, baseURL := newFakeModel(t, modelTurn{text: "ok"})
	a, tt := projectApp(t, dir, baseURL)
	a.panel.Set(true)
	a.panelTab.Set(tabDiff)
	setDiffSourceWait(t, tt, a, gitDiffSelection{src: srcUnstaged})
	tt.Frame()
	return a, tt
}

// diffScrollBar returns the diff's scroll bar's bounds in the window.
func diffScrollBar(t *testing.T, tt *ui.Tester) ui.Rect {
	t.Helper()
	for _, ai := range tt.AccessAll() {
		if ai.Name == tr("Diff scroll bar", "改动滚动条") {
			return ai.Bounds
		}
	}
	t.Fatalf("no diff scroll bar: %q", tt.Texts())
	return ui.Rect{}
}

// diffListDivider returns the bounds of the divider between the changed
// files list and the diff: the horizontal Divider of the panel.
func diffListDivider(t *testing.T, tt *ui.Tester) ui.Rect {
	t.Helper()
	for _, ai := range tt.AccessAll() {
		if ai.Name == "Divider" && ai.Bounds.W > ai.Bounds.H {
			return ai.Bounds
		}
	}
	t.Fatalf("no divider between the changed files and the diff: %+v", tt.AccessAll())
	return ui.Rect{}
}

// TestDiffScrollbarScrollsLongDiff checks the scroll bar beside a long
// diff: it shows at the top, dragging its thumb scrolls the diff, the
// wheel over the diff moves the thumb, a click on the track below it
// scrolls to the end, and the wheel over the bar scrolls back. The
// viewer's own bar, with the green change marks, stays off.
func TestDiffScrollbarScrollsLongDiff(t *testing.T) {
	a, tt := diffScrollApp(t, 1, 200)
	d := a.diffState
	if d == nil {
		t.Fatal("no diff viewer was made")
	}
	if d.NoScrollbars || !d.KeepScrollbars {
		t.Fatal("the viewer hides its scroll bars or drops their thumbs, want its horizontal bar kept")
	}
	if d.ScrollY() != 0 {
		t.Fatalf("the diff starts scrolled to %v", d.ScrollY())
	}
	sb := &a.diffView().sb
	if sb.maxY <= 0 || sb.thumb.H <= 0 {
		t.Fatalf("the long diff has no scroll bar: maxY %v thumb %+v", sb.maxY, sb.thumb)
	}
	bar := diffScrollBar(t, tt)
	if bar.W != diffBarWidth || bar.H < 100 {
		t.Fatalf("the scroll bar is %+v, want %v wide beside the diff", bar, diffBarWidth)
	}
	if sb.thumb.H >= bar.H {
		t.Fatalf("the thumb is %v high in a %v high bar, want it shorter than the track", sb.thumb.H, bar.H)
	}
	if sb.thumb.Y < diffBarInset || sb.thumb.Y > diffBarInset+0.5 {
		t.Fatalf("the thumb starts at %v, want the top of the track %v", sb.thumb.Y, diffBarInset)
	}

	// Dragging the thumb down scrolls the diff, and the thumb with it.
	start := ui.Point{X: bar.X + bar.W/2, Y: bar.Y + sb.thumb.Y + sb.thumb.H/2}
	tt.Drag(start, ui.Point{X: start.X, Y: start.Y + 60})
	tt.Frame()
	room := bar.H - 2*diffBarInset - sb.thumb.H
	want := float64(60/room) * sb.maxY
	if got := d.ScrollY(); got < want-1 || got > want+1 {
		t.Fatalf("dragging the thumb 60 down scrolled the diff to %v, want %v", got, want)
	}
	thumbTop := sb.thumb.Y
	if thumbTop < diffBarInset+55 || thumbTop > diffBarInset+65 {
		t.Fatalf("the thumb moved to %v, want about %v", thumbTop, diffBarInset+60)
	}

	// The wheel over the diff scrolls it and the thumb follows.
	before := d.ScrollY()
	tt.Scroll(ui.Point{X: bar.X - 60, Y: bar.Y + bar.H/2}, 0, 120)
	tt.Frame()
	if got := d.ScrollY(); got <= before {
		t.Fatalf("the wheel over the diff scrolled it from %v to %v", before, got)
	}
	if sb.thumb.Y <= thumbTop {
		t.Fatalf("the thumb stayed at %v while the diff scrolled to %v", sb.thumb.Y, d.ScrollY())
	}

	// A click on the track below the thumb scrolls to the end.
	tt.ClickAt(ui.Point{X: bar.X + bar.W/2, Y: bar.Y + bar.H - 3})
	if got, max := d.ScrollY(), sb.maxY; got < max-1 || got > max+1 {
		t.Fatalf("a click at the bottom of the track scrolled the diff to %v, want %v", got, max)
	}
	tt.Frame()
	if sb.thumb.Y+sb.thumb.H > bar.H-diffBarInset+0.5 {
		t.Fatalf("the thumb ends at %v, past the track's end %v", sb.thumb.Y+sb.thumb.H, bar.H-diffBarInset)
	}

	// The wheel over the bar itself scrolls the diff back up.
	before = d.ScrollY()
	tt.Scroll(ui.Point{X: bar.X + bar.W/2, Y: bar.Y + bar.H/2}, 0, -120)
	tt.Frame()
	if got := d.ScrollY(); got >= before {
		t.Fatalf("the wheel over the bar left the diff at %v, from %v", got, before)
	}
}

// TestDiffListSplitDrags drags the divider between the changed files
// list and the diff: the list grows and shrinks by the drag, stops at
// its rows when dragged down, and keeps its minimum and the diff's
// minimum when dragged up.
func TestDiffListSplitDrags(t *testing.T) {
	a, tt := diffScrollApp(t, 12, 4)
	view := a.diffView()
	if got := view.listH.Peek(); got != diffListDefaultH {
		t.Fatalf("the list starts %v high, want %v", got, diffListDefaultH)
	}
	drag := func(dy float32) {
		t.Helper()
		div := diffListDivider(t, tt)
		if div.W < 100 || div.H < 4 || div.H > 8 {
			t.Fatalf("the list divider is %+v, want a thin horizontal divider across the panel", div)
		}
		from := ui.Point{X: div.X + div.W/2, Y: div.Y + div.H/2}
		tt.Drag(from, ui.Point{X: from.X, Y: from.Y + dy})
		tt.Frame()
	}
	// Down 40: the list grows 40, the diff gives it the room.
	drag(40)
	if got := view.listH.Peek(); got != diffListDefaultH+40 {
		t.Fatalf("dragging the divider 40 down put the list at %v, want %v", got, diffListDefaultH+40)
	}
	// Far down: the list stops at its rows.
	drag(600)
	if got, max := view.listH.Peek(), float32(a.diffListContentH()); got != max {
		t.Fatalf("dragging the divider to the bottom put the list at %v, want its rows' height %v", got, max)
	}
	// Far up: the list keeps diffListMinH, and the diff keeps its room.
	drag(-600)
	if got := view.listH.Peek(); got != diffListMinH {
		t.Fatalf("dragging the divider to the top put the list at %v, want %v", got, diffListMinH)
	}
	div := diffListDivider(t, tt)
	bar := diffScrollBar(t, tt)
	if detail := bar.Y + bar.H + 8 - (div.Y + div.H); detail < diffDetailMinH-2 {
		t.Fatalf("the diff kept %v high, want at least %v", detail, diffDetailMinH)
	}
}

// TestDiffListTimelineKeepsDiffScroll collapses and opens the version
// timeline in the list of the chat's changes while its long diff is
// scrolled: the list's divider gives the extra rows room or takes it
// back, and the diff on show, its viewer and its scroll position stay as
// they were.
func TestDiffListTimelineKeepsDiffScroll(t *testing.T) {
	dir := t.TempDir()
	var before, after strings.Builder
	for i := range 200 {
		fmt.Fprintf(&before, "line %d\n", i)
		fmt.Fprintf(&after, "changed %d\n", i)
	}
	writeTestFile(t, filepath.Join(dir, "x.txt"), before.String())
	after1 := strings.Replace(before.String(), "line 0", "first", 1)
	edit1, _ := json.Marshal(map[string]string{"path": "x.txt", "old_text": "line 0", "new_text": "first"})
	edit2, _ := json.Marshal(map[string]string{"path": "x.txt", "old_text": after1, "new_text": after.String()})
	_, baseURL := newFakeModel(t,
		modelTurn{call: &modelCall{id: "call-1", name: "edit_file", args: string(edit1)}},
		modelTurn{text: "edited"},
		modelTurn{call: &modelCall{id: "call-2", name: "edit_file", args: string(edit2)}},
		modelTurn{text: "rewrote it"},
	)
	a, tt := projectApp(t, dir, baseURL)
	sendPrompt(t, tt, "edit x")
	waitTurnDone(t, tt, a, 2)
	sendPrompt(t, tt, "rewrite x")
	waitTurnDone(t, tt, a, 4)
	sendPrompt(t, tt, "/diff")
	waitDiffReady(t, tt, a)
	tt.Frame()
	tt.Frame()
	d := a.diffState
	if d == nil {
		t.Fatal("no diff viewer was made")
	}
	if got := d.New.String(); got != after.String() {
		t.Fatalf("the viewer's new side is %d bytes, want the 200 line rewrite on show", len(got))
	}
	sb := &a.diffView().sb
	if sb.maxY <= 0 {
		t.Fatalf("the long diff does not scroll: maxY %v", sb.maxY)
	}
	bar := diffScrollBar(t, tt)
	tt.Scroll(ui.Point{X: bar.X - 60, Y: bar.Y + bar.H/2}, 0, 200)
	tt.Frame()
	y := d.ScrollY()
	if y <= 0 {
		t.Fatalf("the wheel over the diff left it at %v", y)
	}
	// The file of the change on show opens its timeline by itself.
	files := groupDiffFiles(a.diffChanges.Peek())
	key := files[0].Key
	versions := len(diffVersions(files[0]))
	if !a.diffOpenSig().Peek()[key] {
		t.Fatalf("the timeline of the file on show is closed: %+v", a.diffOpenSig().Peek())
	}
	rows := a.diffListContentH()
	divY := diffListDivider(t, tt).Y

	// Collapsing the timeline takes its version rows out of the list,
	// and the divider moves up with them.
	clickDiffFileRow(t, tt, "x.txt")
	if a.diffOpenSig().Peek()[key] {
		t.Fatalf("the timeline stayed open: %+v", a.diffOpenSig().Peek())
	}
	if got := a.diffListContentH(); got != rows-27*versions {
		t.Fatalf("the list's rows went from %v to %v, want %v 26 high version rows and their gaps gone",
			rows, got, versions)
	}
	if got := diffListDivider(t, tt).Y; got != divY-27*float32(versions) {
		t.Fatalf("the divider moved from %v to %v, want it up by the %v rows' %v", divY, got, versions, 27*versions)
	}
	if a.diffState != d || d.ScrollY() != y {
		t.Fatalf("collapsing the timeline made the viewer anew or scrolled it to %v, want %v", d.ScrollY(), y)
	}

	// Opening it again puts them back, and the diff still stays put.
	clickDiffFileRow(t, tt, "x.txt")
	if !a.diffOpenSig().Peek()[key] {
		t.Fatalf("the timeline did not open: %+v", a.diffOpenSig().Peek())
	}
	if got := a.diffListContentH(); got != rows {
		t.Fatalf("the list's rows went back to %v, want %v", got, rows)
	}
	if got := diffListDivider(t, tt).Y; got != divY {
		t.Fatalf("the divider went back to %v, want %v", got, divY)
	}
	if a.diffState != d || d.ScrollY() != y {
		t.Fatalf("opening the timeline made the viewer anew or scrolled it to %v, want %v", d.ScrollY(), y)
	}
}

// TestDiffHorizontalScrollbarScrollsWideLines checks the viewer's own
// horizontal bar, kept along the bottom for lines wider than the diff:
// the wide lines scroll sideways with a sideways wheel and come back.
func TestDiffHorizontalScrollbarScrollsWideLines(t *testing.T) {
	dir := newGitDiffRepo(t)
	write := func(changed bool) {
		var b strings.Builder
		for l := range 40 {
			prefix := "line"
			if changed && l%10 == 0 {
				prefix = "changed"
			}
			fmt.Fprintf(&b, "%s %d %s\n", prefix, l, strings.Repeat("wide ", 80))
		}
		writeTestFile(t, filepath.Join(dir, "wide.txt"), b.String())
	}
	write(false)
	runTestGit(t, dir, "add", "-A")
	runTestGit(t, dir, "commit", "-q", "-m", "base")
	write(true)
	_, baseURL := newFakeModel(t, modelTurn{text: "ok"})
	a, tt := projectApp(t, dir, baseURL)
	a.panel.Set(true)
	a.panelTab.Set(tabDiff)
	setDiffSourceWait(t, tt, a, gitDiffSelection{src: srcUnstaged})
	tt.Frame()
	d := a.diffState
	if d == nil {
		t.Fatal("no diff viewer was made")
	}
	if d.NoScrollbars || !d.KeepScrollbars {
		t.Fatal("the viewer hides its scroll bars or drops their thumbs, want its horizontal bar kept")
	}
	maxX := d.MaxScrollX(editor.DiffNew)
	if maxX <= 0 {
		t.Fatalf("the wide lines have no room to scroll sideways: max %v", maxX)
	}
	bar := diffScrollBar(t, tt)
	p := ui.Point{X: bar.X - 200, Y: bar.Y + bar.H/2}
	tt.Scroll(p, 120, 0)
	if got := d.ScrollX(editor.DiffNew); got <= 0 {
		t.Fatalf("the sideways wheel over the diff left it at %v, want it scrolled right", got)
	}
	tt.Scroll(p, -maxX-200, 0)
	if got := d.ScrollX(editor.DiffNew); got != 0 {
		t.Fatalf("scrolling back left the diff at %v, want 0", got)
	}
}

// TestDiffSplitKeepsDragShare drags the divider between the sides of the
// split view: the line follows the pointer, and the share it was dragged
// to stays when the viewer is made anew as the changes are read again.
func TestDiffSplitKeepsDragShare(t *testing.T) {
	a, tt := diffScrollApp(t, 2, 30)
	a.diffLayout.Set(diffSplitLayout)
	a.widenPanelForSplit()
	tt.Frame()
	tt.Frame()
	d := a.diffState
	if d == nil || d.Layout != editor.DiffSplit {
		t.Fatalf("the split view did not take: %v", d)
	}
	findDiv := func() ui.Rect {
		for _, ai := range tt.AccessAll() {
			if ai.Role == ui.RoleSplitter && ai.Bounds.W < 12 && ai.Bounds.Y > 100 {
				return ai.Bounds
			}
		}
		return ui.Rect{}
	}
	div := findDiv()
	if div.W == 0 {
		t.Fatal("no divider between the sides of the split view")
	}
	from := ui.Point{X: div.X + div.W/2, Y: div.Y + div.H/2}
	tt.Drag(from, ui.Point{X: from.X + 40, Y: from.Y})
	tt.Frame()
	pct := d.SplitPercent
	if pct <= 50 {
		t.Fatalf("dragging the divider 40 right put the old side at %.2f%%, want past half", pct)
	}
	moved := findDiv()
	if moved.X <= div.X {
		t.Fatalf("the divider stayed at %v after dragging right from %v", moved.X, div.X)
	}
	// Reading the changes again makes the viewer anew: the sides stay
	// where they were dragged.
	a.refreshDiff()
	waitDiffReady(t, tt, a)
	tt.Frame()
	nd := a.diffState
	if nd == d {
		t.Fatal("refreshDiff kept the viewer, want it made anew")
	}
	if nd == nil || nd.Layout != editor.DiffSplit {
		t.Fatalf("the viewer came back in another layout: %v", nd)
	}
	if got := nd.SplitPercent; got < pct-0.01 || got > pct+0.01 {
		t.Fatalf("the viewer came back with the old side at %.2f%%, want the dragged %.2f%%", got, pct)
	}
	if got := findDiv(); got.X < moved.X-1.5 || got.X > moved.X+1.5 {
		t.Fatalf("the divider jumped from %v to %v after the refresh", moved.X, got.X)
	}
}

// TestDiffSplitDragFollowsPointer drags the divider of the split view a
// long way on a 1200 DIP window with the sidebar open and the minimap on:
// the sidebar folds away for the split view so the two sides have room,
// the divider stays under the pointer for the whole drag rather than
// stopping at the sides' least width while the pointer runs on, and the
// sidebar comes back when unified view returns.
func TestDiffSplitDragFollowsPointer(t *testing.T) {
	a, tt := diffScrollApp(t, 1, 120)
	tt.Resize(1200, 760)
	a.sidebarW.Set(335)
	a.panelW.Set(minPanelWidth)
	a.prefsUI().minimap.Set(true)
	tt.Frame()
	if err := tt.Click("Split view"); err != nil {
		t.Fatalf("no split view button: %v", err)
	}
	tt.Frame()
	tt.Frame()
	if a.sidebar.Peek() {
		t.Fatal("the sidebar stayed open, leaving the split view no room to drag")
	}
	if got := a.panelW.Peek(); got != splitPanelWidth {
		t.Fatalf("split view left the panel %v wide, want %v", got, splitPanelWidth)
	}
	findDiv := func() ui.Rect {
		for _, ai := range tt.AccessAll() {
			if ai.Role == ui.RoleSplitter && ai.Bounds.W < 12 && ai.Bounds.Y > 100 {
				return ai.Bounds
			}
		}
		return ui.Rect{}
	}
	div := findDiv()
	if div.W == 0 {
		t.Fatal("no divider between the sides of the split view")
	}
	start := ui.Point{X: div.X + div.W/2, Y: div.Y + div.H/2}
	tt.PressButton(start, 0, 1)
	tt.Frame()
	for i := 1; i <= 6; i++ {
		ptr := ui.Point{X: start.X - float32(i)*20, Y: start.Y}
		tt.MoveTo(ptr)
		tt.Frame()
		got := findDiv()
		if math.Abs(float64(got.X+got.W/2-ptr.X)) > 1.5 {
			t.Fatalf("step %d: the divider is at %v while the pointer is at %v", i, got.X+got.W/2, ptr.X)
		}
	}
	tt.ReleaseButton(ui.Point{X: start.X - 120, Y: start.Y}, 0)
	tt.Frame()
	if err := tt.Click("Unified view"); err != nil {
		t.Fatalf("no unified view button: %v", err)
	}
	tt.Frame()
	if !a.sidebar.Peek() {
		t.Fatal("the sidebar stayed folded after unified view came back")
	}
	if got, want := a.panelW.Peek(), float32(1200-335-chatMinWidth-1); got != want {
		t.Fatalf("unified view left the panel %v wide, want %v", got, want)
	}
}

// clickDiffFileRow presses a file row of the panel's changes list: the
// wide button named name, as the chat's own cards may show the name too.
func clickDiffFileRow(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	for _, ai := range tt.AccessAll() {
		if ai.Name == name && ai.Role == ui.RoleButton && ai.Bounds.W > 100 {
			tt.ClickAt(ai.Bounds.Center())
			tt.Frame()
			return
		}
	}
	t.Fatalf("no file row %q in the changes list", name)
}
