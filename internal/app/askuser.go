package app

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"yy/internal/approval"
	"yy/internal/remote"
	"yy/internal/tools"
)

// userAskTimeout is how long ask_user waits for an answer before it gives
// up, as the approval dialog does.
var userAskTimeout = 10 * time.Minute

// What the model gets back from an ask_user call that the person did not
// answer with words. The wordings are distinct on purpose: a skipped
// question, a stopped run and a timeout are different events.
const (
	userAskAnswered  = "The user answered: "
	userAskDismissed = "The user skipped the question without answering. Continue with your best judgment, or ask again later."
	userAskStopped   = "The user did not answer: the run was stopped."
	userAskExpired   = "The user did not answer in time."
	userAskBusy      = "The user is already answering another question. Wait for that answer before asking again."
	userAskHeadless  = "No one is available to answer: this is a headless run. Decide with the information you have, or say what you still need."
)

// askReply is what the question dialog sends back: the person's answer, or
// busy when another question is still open.
type askReply struct {
	text string
	busy bool
}

// askResult is how the desktop question dialog ended: an answer or skip
// (text), another question already on the desktop (busy), the run stopping
// (stopped), the dialog timing out (expired), or no window at all (headless).
type askResult struct {
	text              string
	busy, stopped     bool
	expired, headless bool
}

// maxAskSteps is how many questions one ask_user call may ask.
const maxAskSteps = 6

// askOption is one suggested answer with what the model said about it: a
// line under the label, longer text shown on hover, and whether it is the
// suggested choice.
type askOption struct {
	label       string
	description string
	preview     string
	recommended bool
}

// askStep is one question of an ask_user call, with the options it offers
// cleaned, and whether several of them may be picked together.
type askStep struct {
	question    string
	options     []askOption
	multiSelect bool
}

// askOptionLabels is the options' labels, for the phone card and the
// answers the model reads.
func askOptionLabels(opts []askOption) []string {
	out := make([]string, 0, len(opts))
	for _, o := range opts {
		out = append(out, o.label)
	}
	return out
}

// askDraft is the answer being given to one step: the options picked and
// the person's own words.
type askDraft struct {
	picked []int
	custom string
}

// askDraftState is the questions of the call on show and the answers given
// to each step so far; the dialog signals mirror the step on show.
type askDraftState struct {
	steps  []askStep
	drafts []askDraft
}

// askUser asks the person one or more questions and waits for the answers:
// the dialog shows each question with its options as buttons and a field
// for an answer of the person's own; several questions are shown one step
// at a time with back and next navigation. It runs on the agent's
// goroutine. A remote turn offers the questions on both the desktop and
// the phone, whichever answers first.
func (a *app) askUser(ctx context.Context, in tools.AskUserInput) (string, error) {
	steps, err := askUserSteps(in)
	if err != nil {
		return toolText("", err)
	}
	if io := remote.TurnIOFrom(ctx); io != nil {
		return a.askUserRemoteSteps(ctx, io, steps)
	}
	return a.askUserLocal(ctx, steps), nil
}

// askUserSteps tidies the questions of an ask_user call: the single
// question and its options, then any further questions, with the options
// of each cleaned. A call without a question is an error, as is one that
// asks more than maxAskSteps questions.
func askUserSteps(in tools.AskUserInput) ([]askStep, error) {
	var steps []askStep
	if q := strings.TrimSpace(in.Question); q != "" {
		steps = append(steps, askStep{question: q, options: cleanAskOptions(in.Options), multiSelect: in.MultiSelect})
	}
	for _, s := range in.Questions {
		if q := strings.TrimSpace(s.Question); q != "" {
			steps = append(steps, askStep{question: q, options: cleanAskOptions(s.Options), multiSelect: s.MultiSelect})
		}
	}
	if len(steps) == 0 {
		return nil, errors.New("ask_user needs a question")
	}
	if len(steps) > maxAskSteps {
		return nil, fmt.Errorf("ask_user takes at most %d questions", maxAskSteps)
	}
	return steps, nil
}

// askUserText turns an answer (or an empty skip) into the tool result the
// model reads and notes the choice under the ask_user step.
func (a *app) askUserText(ctx context.Context, answer string) string {
	out := userAskDismissed
	if answer = strings.TrimSpace(answer); answer != "" {
		out = userAskAnswered + answer
	}
	a.noteAskChoice(ctx, askChoiceNote(out))
	return out
}

// askUserLocal runs one ask_user on the desktop dialog alone.
func (a *app) askUserLocal(ctx context.Context, steps []askStep) string {
	r := a.askUserDialogAsk(ctx, steps)
	switch {
	case r.busy:
		return userAskBusy
	case r.headless:
		return userAskHeadless
	case r.stopped:
		return userAskStopped
	case r.expired:
		return userAskExpired
	}
	return a.askUserText(ctx, r.text)
}

// askUserDialogAsk opens the desktop question dialog and waits for an
// answer, a skip, the run stopping or the dialog timing out. When the
// question goes away without an answer (the run stopped, or it timed out),
// words already typed in the dialog go back to the composer as a draft.
func (a *app) askUserDialogAsk(ctx context.Context, steps []askStep) askResult {
	return a.askUserDialogRun(ctx, steps, true)
}

// askUserDialogRun is askUserDialogAsk with restore saying whether a
// stopped or expired dialog gives its typed words back to the composer. A
// remote turn whose question the phone answered clears the desktop dialog
// without restoring, since the question was answered elsewhere.
func (a *app) askUserDialogRun(ctx context.Context, steps []askStep, restore bool) askResult {
	if a.c == nil {
		return askResult{headless: true}
	}
	reply := make(chan askReply, 1)
	a.post(func() {
		if a.userAskReply != nil {
			reply <- askReply{busy: true}
			return
		}
		a.userAskState.steps = steps
		a.userAskState.drafts = make([]askDraft, len(steps))
		a.userAskIndex.Set(0)
		a.userAskTotal.Set(len(steps))
		a.userAskLoad(0)
		a.userAskCollapsed.Set(false)
		a.userAskReply = reply
		a.userAskOpen.Set(true)
		// The dialog is in the window; a notification tells the person when
		// the window is out of sight.
		a.notifyQuestion(steps[0].question)
	})
	closeDialog := func() {
		a.post(func() {
			if a.userAskReply == reply {
				a.userAskReply = nil
				a.userAskOpen.Set(false)
			}
		})
	}
	select {
	case r := <-reply:
		if r.busy {
			return askResult{busy: true}
		}
		return askResult{text: r.text}
	case <-ctx.Done():
		// The run was stopped: close the dialog and tell the model nobody
		// answered.
		if restore {
			a.restoreAskDraft()
		}
		closeDialog()
		return askResult{stopped: true}
	case <-time.After(userAskTimeout):
		if restore {
			a.restoreAskDraft()
		}
		closeDialog()
		return askResult{expired: true}
	}
}

// askUserRemote asks a remote turn's question. On the desktop (a window is
// open) the question dialog and the phone card appear together: the first
// answer wins, the other closes, and a desktop that is busy with another
// question leaves the phone as the only answerer. Without a window the phone
// is asked directly. Timeout or a stopped run reaches the model the same way
// a local question does.
func (a *app) askUserRemote(ctx context.Context, io remote.TurnIO, st askStep) (string, error) {
	req := remote.QuestionRequest{Question: st.question, Options: askOptionLabels(st.options), Multi: st.multiSelect}
	if a.c == nil {
		answer, answered := io.AskQuestion(ctx, req)
		switch {
		case !answered:
			if ctx.Err() != nil {
				return userAskStopped, nil
			}
			return userAskExpired, nil
		}
		return a.askUserText(ctx, answer), nil
	}
	dctx, cancel := context.WithCancel(ctx)
	defer cancel()
	desk := make(chan askResult, 1)
	go func() { desk <- a.askUserDialogRun(dctx, []askStep{st}, false) }()
	type phoneAnswer struct {
		answer   string
		answered bool
	}
	phone := make(chan phoneAnswer, 1)
	go func() {
		ans, ok := io.AskQuestion(ctx, req)
		phone <- phoneAnswer{ans, ok}
	}()
	for {
		select {
		case r := <-desk:
			if r.busy || r.headless {
				// The desktop cannot take this question; the phone can.
				desk = nil
				continue
			}
			cancel()
			if r.stopped || r.expired {
				// The run stopped or the question timed out: words typed on
				// the desktop go back to the composer.
				a.restoreAskDraft()
				io.CloseQuestion("", "desktop")
				if r.expired {
					return userAskExpired, nil
				}
				return userAskStopped, nil
			}
			io.CloseQuestion(r.text, "desktop")
			return a.askUserText(ctx, r.text), nil
		case p := <-phone:
			cancel()
			if desk != nil {
				<-desk
			}
			if !p.answered {
				if ctx.Err() != nil {
					return userAskStopped, nil
				}
				return userAskExpired, nil
			}
			return a.askUserText(ctx, p.answer), nil
		case <-ctx.Done():
			a.restoreAskDraft()
			cancel()
			return userAskStopped, nil
		}
	}
}

// askUserRemoteSteps asks a remote turn's questions: one step is the same
// single question on the phone and desktop; several are asked in order and
// their answers joined for the model.
func (a *app) askUserRemoteSteps(ctx context.Context, io remote.TurnIO, steps []askStep) (string, error) {
	if len(steps) == 1 {
		return a.askUserRemote(ctx, io, steps[0])
	}
	answers := make([]string, len(steps))
	any := false
	for i, st := range steps {
		out, err := a.askUserRemote(ctx, io, st)
		if err != nil {
			return out, err
		}
		switch {
		case strings.HasPrefix(out, userAskAnswered):
			answers[i] = strings.TrimPrefix(out, userAskAnswered)
			any = true
		case out == userAskDismissed:
			// Skipped on the phone or desktop: this step has no answer.
		default:
			// Busy, stopped or expired: the call ends the same way.
			return out, nil
		}
	}
	if !any {
		return a.askUserText(ctx, ""), nil
	}
	return a.askUserText(ctx, userAskCombined(steps, answers)), nil
}

// askNumberPrefix matches numbering a model already put at the start of an
// option ("1. ", "(2) ", "3、"), which the dialog adds itself.
var askNumberPrefix = regexp.MustCompile(`^(?:\(\d+\)|\d+\s*[\.、\):：])\s*`)

// cleanAskOptions tidies the options a model offered: no numbering of its
// own, no label repeated at the start ("篮球 篮球", "中餐 中餐，我更喜欢中餐"),
// and no duplicates. What is left reads as one choice; the description,
// preview and recommended mark of each option are kept as the model gave
// them, with only their edges trimmed.
func cleanAskOptions(in []tools.AskOption) []askOption {
	out := make([]askOption, 0, len(in))
	seen := map[string]bool{}
	for _, o := range in {
		label := cleanAskOption(o.Label)
		if label == "" || seen[label] {
			continue
		}
		seen[label] = true
		out = append(out, askOption{
			label:       label,
			description: strings.TrimSpace(o.Description),
			preview:     strings.TrimSpace(o.Preview),
			recommended: o.Recommended,
		})
	}
	return out
}

// cleanAskOption tidies one option: it drops numbering the model wrote and a
// first word repeated right after it, keeping the fuller phrase once.
func cleanAskOption(s string) string {
	s = strings.TrimSpace(askNumberPrefix.ReplaceAllString(strings.TrimSpace(s), ""))
	fields := strings.Fields(s)
	if len(fields) < 2 {
		return s
	}
	first := fields[0]
	rest := strings.TrimSpace(strings.TrimPrefix(s, first))
	if !strings.HasPrefix(rest, first) {
		return s
	}
	rest = strings.TrimSpace(strings.TrimPrefix(rest, first))
	if rest == "" {
		return first
	}
	// "中餐 中餐，我更喜欢中餐" → "中餐，我更喜欢中餐": keep the word when what
	// follows starts with punctuation that belonged to it.
	if r, _ := utf8.DecodeRuneInString(rest); strings.ContainsRune("，,、。.;；:：-—", r) {
		return first + rest
	}
	return rest
}

// askChoiceNote is the line the chat shows under the ask_user step for a
// tool result: what the person chose, or that they skipped the question.
// Several questions show one line per question with its answer after it.
func askChoiceNote(result string) string {
	switch {
	case strings.HasPrefix(result, userAskAnswered):
		return askChoiceText(strings.TrimPrefix(result, userAskAnswered))
	case result == userAskDismissed:
		return tr("Dismissed", "已跳过")
	}
	return ""
}

// askChoiceText is the note for an answer: one question shows the choice
// alone, since the step above already shows the question; several steps
// show each question on its own line with its answer on the next line.
func askChoiceText(answer string) string {
	lines := strings.Split(answer, "\n")
	if len(lines) == 1 {
		return tr("You chose: ", "你选择了：") + answer
	}
	out := make([]string, 0, len(lines)*2)
	for _, ln := range lines {
		q, a, ok := splitAskStepLine(ln)
		if !ok {
			out = append(out, ln)
			continue
		}
		if a == "(skipped)" {
			a = tr("(skipped)", "（未回答）")
		}
		out = append(out, q, a)
	}
	return strings.Join(out, "\n")
}

// splitAskStepLine splits one "N) question => answer" line of a multi-step
// answer into its question and answer.
func splitAskStepLine(line string) (question, answer string, ok bool) {
	rest := strings.TrimSpace(line)
	i := strings.Index(rest, ") ")
	if i <= 0 {
		return "", "", false
	}
	for _, r := range rest[:i] {
		if r < '0' || r > '9' {
			return "", "", false
		}
	}
	question, answer, ok = strings.Cut(rest[i+2:], " => ")
	if !ok {
		return "", "", false
	}
	return strings.TrimSpace(question), strings.TrimSpace(answer), true
}

// noteAskChoice adds a line under the ask_user step saying what the person
// chose, so the chat shows the answer beside the question.
func (a *app) noteAskChoice(ctx context.Context, note string) {
	if note == "" {
		return
	}
	callID := approval.CallIDFromContext(ctx)
	rc := runFrom(ctx)
	if callID == "" || rc == nil || rc.onNote == nil {
		return
	}
	rc.onNote(callID, note)
}
