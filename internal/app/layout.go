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
// and width as the replies, inside the thread area's 24 DIP gutter, so the
// sheet stays over the conversation when the sidebar, the navigation rail
// or the panel is open. Before the thread is laid out it falls back to the
// chat width at the window's left edge.
func (a *app) sheetBox() (left, width float32) {
	if a.c != nil {
		_ = a.c.Size().Get() // follow the window's size
	}
	area := a.sel.doc.Bounds()
	if area.W <= 0 {
		return 0, a.chatWidth()
	}
	inner := area.W - 48
	w := a.chatWidth()
	if w > inner {
		w = inner
	}
	if w < 0 {
		w = 0
	}
	return area.X + 24 + (inner-w)/2, w
}
