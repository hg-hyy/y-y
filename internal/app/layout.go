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
