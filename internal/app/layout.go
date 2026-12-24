package app

// chatWidth is how wide the conversation and the composer grow, matching
// WorkBuddy's chat column: 848 normally, 1008 on a wide screen (1681+). Both
// use it so the messages and the input field stay the same width; MaxWidth
// only caps them, so a narrow window shrinks. It reads the window size, so it
// follows a resize.
func (a *app) chatWidth() float32 {
	if a.c != nil && a.c.Size().Get().Width >= 1681 {
		return 1008
	}
	return 848
}

// sheetBox places a bottom sheet over the chat column: the same left edge
// and width as the replies, inside the thread's gutter (the 24 DIP left
// pad and the right pad that keeps the question rail clear), so the sheet
// stays over the conversation when the sidebar, the navigation rail or the
// panel is open. Before the thread is laid out it falls back to the chat
// width at the window's left edge.
func (a *app) sheetBox() (left, width float32) {
	if a.c != nil {
		_ = a.c.Size().Get() // follow the window's size
	}
	area := a.sel.doc.Bounds()
	if area.W <= 0 {
		return 0, a.chatWidth()
	}
	inner := area.W - 24 - a.chatRightPad()
	w := a.chatWidth()
	if w > inner {
		w = inner
	}
	if w < 0 {
		w = 0
	}
	return area.X + 24 + (inner-w)/2, w
}

// roomWidth is the room the chat and the panel share: the window less the
// chat list when it is open and the panel when it is open (with the line
// between the chat and the panel).
func (a *app) roomWidth() float32 {
	if a.c == nil {
		return 0
	}
	w := a.c.Size().Get().Width
	if a.sidebar.Get() {
		w -= a.sidebarW.Get()
	}
	if a.panel.Get() {
		w -= a.panelW.Get() + 1
	}
	return w
}

// chatRightPad is the right padding of the thread and the composer: 24
// normally, and enough to clear the question rail when the chat column is
// narrow enough for the rail to sit over it (the panel open, or a narrow
// window). On a wide window the column is centered left of the rail, so
// the padding stays 24 and the messages stay lined up with the composer.
func (a *app) chatRightPad() float32 {
	const base float32 = 24
	if a.questionCount() == 0 {
		return base
	}
	if a.roomWidth() >= a.chatWidth()+2*(navRailInset+navRailW) {
		return base
	}
	return navRailInset + navRailW + 4
}

// splitPanelWidth is the width the panel grows to for the split view: two
// code columns beside their line numbers need about 720 DIPs.
const splitPanelWidth float32 = 720

// panelWidthLimit is the widest the panel may be with the sidebar as it
// stands: the panel's maximum, the room beside the chat's minimum, and
// never under the panel's own minimum.
func (a *app) panelWidthLimit() float32 {
	limit := float32(maxPanelWidth)
	if a.sidebar.Get() {
		limit = maxPanelWidthWithSidebar
	}
	if a.c != nil {
		w := a.c.Size().Get().Width
		if a.sidebar.Get() {
			w -= a.sidebarW.Get()
		}
		if room := w - chatMinWidth - 1; room < limit {
			limit = room
		}
	}
	if limit < minPanelWidth {
		limit = minPanelWidth
	}
	return limit
}

// clampPanelWidth keeps the panel's width within what the layout shows
// with the sidebar as it stands, so the width the layout reasons with
// matches the width on screen when the sidebar comes back.
func (a *app) clampPanelWidth() {
	if a.c == nil {
		return
	}
	if limit := a.panelWidthLimit(); a.panelW.Peek() > limit {
		a.panelW.Set(limit)
	}
}

// diffSplitShown reports whether the diff's split view is on show: the
// panel open on the Diff tab with the split layout picked.
func (a *app) diffSplitShown() bool {
	return a.panel.Get() && a.panelTab.Get() == tabDiff && a.diffLayout.Get() == diffSplitLayout
}

// restoreSplitSidebar brings back the sidebar the split view folded away,
// once the split view is gone, and keeps the panel within the room the
// sidebar leaves it.
func (a *app) restoreSplitSidebar() {
	if !a.splitFoldedSidebar {
		return
	}
	a.splitFoldedSidebar = false
	a.sidebar.Set(true)
	a.clampPanelWidth()
}

// widenPanelForSplit grows the panel to splitPanelWidth, never shrinking
// it, when the split view is picked. Two sides need room for the line
// between them to be dragged: when the sidebar leaves the panel under
// that, the sidebar folds away for as long as the split view shows, and
// comes back with the panel kept inside the room it leaves.
func (a *app) widenPanelForSplit() {
	if !a.panel.Get() {
		return
	}
	if a.sidebar.Get() && a.panelWidthLimit() < splitPanelWidth {
		a.sidebar.Set(false)
		a.splitFoldedSidebar = true
	}
	want := min(float32(splitPanelWidth), a.panelWidthLimit())
	if a.panelW.Peek() < want {
		a.panelW.Set(want)
	}
}
