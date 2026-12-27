package runtime

import (
	"time"

	"yy/internal/session"
)

// checkpointEvery is how often a running turn refreshes its checkpoint while
// text streams, so a turn killed mid-answer keeps the answer written so far.
const checkpointEvery = 2 * time.Second

// turnCheckpoint keeps turn-checkpoint.json current while a turn runs: the
// prompt being answered, the text written so far and how many tool calls
// happened. A process killed mid-turn leaves the file behind for the next
// start to quote in its recovery note; a finished turn removes it.
type turnCheckpoint struct {
	dir    string
	prompt string
	turn   int
	last   time.Time
}

// startTurnCheckpoint writes the first checkpoint right after turn_start.
func startTurnCheckpoint(dir, prompt string, turn int) *turnCheckpoint {
	cp := &turnCheckpoint{dir: dir, prompt: prompt, turn: turn}
	cp.save("", 0)
	return cp
}

// save writes the checkpoint atomically and stamps the throttle clock.
func (cp *turnCheckpoint) save(text string, toolCalls int) {
	cp.last = time.Now()
	_ = session.SaveCheckpoint(cp.dir, &session.Checkpoint{
		Turn: cp.turn, Prompt: cp.prompt, Text: text, ToolCalls: toolCalls, UpdatedAt: cp.last,
	})
}

// due reports whether enough time passed since the last checkpoint that a
// streamed text chunk should refresh it.
func (cp *turnCheckpoint) due() bool { return time.Since(cp.last) > checkpointEvery }

// close removes the checkpoint once the turn is over, finished or failed.
func (cp *turnCheckpoint) close() { _ = session.RemoveCheckpoint(cp.dir) }
