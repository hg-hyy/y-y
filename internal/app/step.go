package app

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// step is one line of what the agent did: a tool call, or a longer thought.
type step struct {
	id     int
	callID string
	// tool is the name of the tool the call runs, when the stream named it.
	tool string
	// lead, strong and tail read as one line: "Read **3 dashboards**".
	lead, strong, tail string
	// note, when set, is a second line under the step: what the person chose
	// in ask_user, or the receipt of an approval answer.
	note    *ui.Signal[string]
	started time.Time
	doneAt  time.Time
	done    *ui.Signal[bool]
	// open shows the call's arguments and answer under the row.
	open *ui.Signal[bool]
	// detail carries what the call was given and answered, and for a file
	// call the file it changed and how many lines it added and removed.
	detail   *ui.Signal[stepDetail]
	diffOpen *ui.Signal[bool] // inline diff fold, nil until first used
}

// duration is how long the step took, or has been running.
func (s *step) duration(now time.Time) string {
	end := now
	if s.done.Peek() {
		end = s.doneAt
	}
	return formatSpan(end.Sub(s.started))
}
