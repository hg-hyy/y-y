// The ask_user dialog: the answers being given to each step, the step
// navigation for several questions, and the draft the person typed that
// goes back to the composer when the question goes away.
package app

import (
	"fmt"
	"sort"
	"strings"
)

// userAskAnswer closes the dialog with an answer; an empty answer is the
// skip button or a dismissal.
func (a *app) userAskAnswer(text string) {
	r := a.userAskReply
	a.userAskReply = nil
	a.userAskState.steps = nil
	a.userAskState.drafts = nil
	a.userAskPicked.Set(nil)
	a.userAskOpen.Set(false)
	if r != nil {
		r <- askReply{text: text}
	}
}

// userAskLoad shows step i: its question and options, whether several
// options may be picked together, and the answer given to it so far.
func (a *app) userAskLoad(i int) {
	if i < 0 || i >= len(a.userAskState.steps) {
		return
	}
	st := a.userAskState.steps[i]
	d := a.userAskState.drafts[i]
	a.userAskQuestion.Set(st.question)
	a.userAskOptions.Set(st.options)
	a.userAskMulti.Set(st.multiSelect)
	a.userAskCustom.Set(d.custom)
	a.userAskPicked.Set(append([]int(nil), d.picked...))
}

// userAskSave keeps the answer of the step on show before moving on.
func (a *app) userAskSave() {
	i := a.userAskIndex.Peek()
	if i < 0 || i >= len(a.userAskState.drafts) {
		return
	}
	a.userAskState.drafts[i] = askDraft{
		picked: append([]int(nil), a.userAskPicked.Peek()...),
		custom: a.userAskCustom.Peek(),
	}
}

// userAskGo shows step i of the question dialog, keeping the answers given
// so far.
func (a *app) userAskGo(i int) {
	if i < 0 || i >= len(a.userAskState.steps) || i == a.userAskIndex.Peek() {
		return
	}
	a.userAskSave()
	a.userAskIndex.Set(i)
	a.userAskLoad(i)
}

// userAskPrev and userAskNext move between the questions of the dialog.
func (a *app) userAskPrev() { a.userAskGo(a.userAskIndex.Peek() - 1) }
func (a *app) userAskNext() { a.userAskGo(a.userAskIndex.Peek() + 1) }

// userAskPrimary is the dialog's main button: it moves to the next
// question while there is one, and sends the answers on the last.
func (a *app) userAskPrimary() {
	if a.userAskIndex.Peek() < a.userAskTotal.Peek()-1 {
		a.userAskGo(a.userAskIndex.Peek() + 1)
		return
	}
	a.userAskSubmit()
}

// userAskStepText is the answer of one step: the options picked and the
// typed words last, or empty when the step was left unanswered.
func userAskStepText(opts []askOption, picked []int, custom string) string {
	text := strings.TrimSpace(custom)
	sep := tr(", ", "、")
	var parts []string
	for _, i := range picked {
		if i >= 0 && i < len(opts) {
			parts = append(parts, opts[i].label)
		}
	}
	if len(parts) > 0 {
		answer := strings.Join(parts, sep)
		if text != "" {
			answer += sep + text
		}
		text = answer
	}
	return text
}

// userAskCombined joins the answers of every step for the model: one step
// sends its answer alone, several send one "N) question => answer" line
// each, with an unanswered step marked as skipped.
func userAskCombined(steps []askStep, answers []string) string {
	if len(steps) == 1 {
		return answers[0]
	}
	parts := make([]string, 0, len(steps))
	for i, st := range steps {
		ans := strings.TrimSpace(answers[i])
		if ans == "" {
			ans = "(skipped)"
		}
		parts = append(parts, fmt.Sprintf("%d) %s => %s", i+1, st.question, ans))
	}
	return strings.Join(parts, "\n")
}

// userAskAllEmpty reports whether no step has an answer: the step on show
// is read from its signals, the others from the saved drafts.
func (a *app) userAskAllEmpty() bool {
	i := a.userAskIndex.Get()
	for j, st := range a.userAskState.steps {
		var d askDraft
		if j == i {
			d = askDraft{picked: a.userAskPicked.Get(), custom: a.userAskCustom.Get()}
		} else if j < len(a.userAskState.drafts) {
			d = a.userAskState.drafts[j]
		}
		if userAskStepText(st.options, d.picked, d.custom) != "" {
			return false
		}
	}
	return true
}

// userAskToggle picks one of the options. A single-answer question keeps
// one pick: clicking another option moves the pick to it. A multi-select
// question toggles the option, so several can be picked together; the picks
// keep the options' own order.
func (a *app) userAskToggle(i int) {
	if !a.userAskMulti.Get() {
		a.userAskPicked.Set([]int{i})
		return
	}
	a.userAskPicked.Update(func(p []int) []int {
		out := make([]int, 0, len(p)+1)
		found := false
		for _, v := range p {
			if v == i {
				found = true
				continue
			}
			out = append(out, v)
		}
		if !found {
			out = append(out, i)
		}
		sort.Ints(out)
		return out
	})
}

// userAskSubmit sends the answers: the step on show is saved first, and
// nothing is sent while every step is unanswered.
func (a *app) userAskSubmit() {
	a.userAskSave()
	if len(a.userAskState.steps) == 0 {
		return
	}
	answers := make([]string, len(a.userAskState.steps))
	any := false
	for i, st := range a.userAskState.steps {
		d := a.userAskState.drafts[i]
		answers[i] = userAskStepText(st.options, d.picked, d.custom)
		if answers[i] != "" {
			any = true
		}
	}
	if !any {
		return
	}
	a.userAskAnswer(userAskCombined(a.userAskState.steps, answers))
}

// userAskDraftText is what the dialog holds so far as one piece of text for
// the composer: the answer of the single question, or one
// "question => answer" line per answered question. It saves the step on
// show first.
func (a *app) userAskDraftText() string {
	a.userAskSave()
	steps := a.userAskState.steps
	var parts []string
	for i, st := range steps {
		if i >= len(a.userAskState.drafts) {
			break
		}
		d := a.userAskState.drafts[i]
		text := userAskStepText(st.options, d.picked, d.custom)
		if text == "" {
			continue
		}
		if len(steps) == 1 {
			parts = append(parts, text)
			continue
		}
		parts = append(parts, st.question+" => "+text)
	}
	return strings.Join(parts, "\n")
}

// restoreAskDraft puts what the person already gave a question back in the
// composer when the question goes away without an answer: the run was
// stopped, or the dialog timed out. A draft already in the composer is kept,
// and the question's words follow on a new line. A skipped question is an
// answer, so nothing is restored for it.
func (a *app) restoreAskDraft() {
	if a.c == nil {
		return
	}
	a.post(func() {
		text := a.userAskDraftText()
		if text == "" {
			return
		}
		if cur := strings.TrimSpace(a.draft.Peek()); cur != "" {
			a.draft.Set(cur + "\n" + text)
			return
		}
		a.draft.Set(text)
	})
}
