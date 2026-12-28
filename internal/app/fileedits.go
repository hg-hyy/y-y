// The file-changes switch: when off, steps that change files are hidden
// from a reply's step list and left out of its step count.
package app

import (
	"fmt"
	"time"
)

// showFileEdits reports whether file-changing steps show in the step list.
func (a *app) showFileEdits() bool { return a.prefsUI().showFileEdits.Get() }

// stepHidden reports whether st is a file-changing step hidden by the
// switch.
func (a *app) stepHidden(st *step) bool {
	if a.showFileEdits() || st == nil || st.detail == nil {
		return false
	}
	return st.detail.Get().resolve().HasFile
}

// visibleSteps are the steps of t the switch leaves in the list.
func (a *app) visibleSteps(t *turn) []*step {
	steps := t.steps.Peek()
	if a.showFileEdits() {
		return steps
	}
	out := make([]*step, 0, len(steps))
	for _, st := range steps {
		if !a.stepHidden(st) {
			out = append(out, st)
		}
	}
	return out
}

// stepFolded is the app's fold rule: a hidden step is not folded, any other
// step follows stepFolded. Reading the call's detail subscribes the row to
// the call's name arriving: a step is streamed before its call is named, and
// whether it folds depends on that name (ask_user never folds).
func (a *app) stepFolded(st *step, open bool) bool {
	if a.stepHidden(st) {
		return false
	}
	if st.detail != nil {
		st.detail.Get()
	}
	return stepFolded(st, open)
}

// foldableSteps is foldableSteps over the steps the switch shows.
func (a *app) foldableSteps(t *turn) int {
	n := 0
	for _, st := range a.visibleSteps(t) {
		if stepFolded(st, false) {
			n++
		}
	}
	return n
}

// workedFor is workedFor over the steps the switch shows: the same lines,
// with hidden file steps left out of the count.
func (a *app) workedFor(t *turn, now time.Time) string {
	n := len(a.visibleSteps(t))
	finished := t.done.Get()
	if finished {
		n = a.foldableSteps(t)
		switch {
		case !t.finishedAt.IsZero():
			now = t.finishedAt
		case t.usage.ElapsedMS > 0:
			now = t.began.Add(time.Duration(t.usage.ElapsedMS) * time.Millisecond)
		default:
			if n == 0 {
				return ""
			}
			return fmt.Sprintf(tr("%d steps", "%d 步"), n)
		}
	}
	span := formatSpan(now.Sub(t.began))
	switch {
	case n == 0 && finished:
		return tr("Completed in ", "已完成 ") + span
	case n == 0:
		return tr("Worked for ", "已工作 ") + span
	case finished:
		return fmt.Sprintf(tr("Completed in %s · %d steps", "已完成 %s · %d 步"), span, n)
	default:
		return fmt.Sprintf(tr("Worked for %s · %d steps", "已工作 %s · %d 步"), span, n)
	}
}
