// What a turn that ended without an answer shows in the chat: the notice
// above its reply, the Continue button that asks the model for the
// conclusion, and the stats callback that carries the outcome to both.
package app

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"yy/internal/transcript"
)

// outcomeRecorder is the core's RecordStats callback: it records the turn's
// metrics and hands the outcome to the run's sink, so the chat can show what
// an answerless or empty turn left.
func (a *app) outcomeRecorder(sink runSink) func(*transcript.Store, transcript.Meta, turnOutcome, time.Duration, int, bool, int64, int64) {
	return func(store *transcript.Store, before transcript.Meta, outcome turnOutcome, elapsed time.Duration, tools int, hasProject bool, modelMS, toolMS int64) {
		a.recordTurnStats(store, before, outcome, elapsed, tools, hasProject, modelMS, toolMS)
		if sink.outcome != nil {
			sink.outcome(outcome)
		}
	}
}

// outcomeNotice is the line a chat shows above the reply for a turn that
// ended without an answer or with an empty one, and whether the turn offers
// the Continue button.
func outcomeNotice(o turnOutcome) (note string, answerless bool) {
	switch o {
	case outcomeNoFinalAnswer:
		return tr("The model called tools but gave no final answer; a fallback summary of the work is shown instead. Click Continue to ask for the conclusion.",
			"工具已执行，但模型没有给出文字结论；已在会话中写入兜底小结。点击“继续”让它补充结论。"), true
	case outcomeEmpty:
		return tr("The model returned no content (retried once automatically).", "模型未返回内容（已自动重试 1 次）。"), true
	case outcomeToolBudget:
		return tr("This turn reached its tool call limit; the work so far is kept. Click Continue to start a new turn with a fresh budget.",
			"本轮已达到工具调用上限，已完成的工作已保留。点击“继续”开始新一轮（工具调用次数重新计算）。"), true
	case outcomeAnnounced:
		return tr("The model only described the next step and did not take it. Click Continue to have it do that step.",
			"模型只说明了下一步要做什么，却没有执行。点击“继续”让它接着完成。"), true
	}
	return "", false
}

// replyContinue is the Continue button under a reply whose turn ended without
// an answer: one press sends a short follow-up asking for the conclusion and
// the next step.
func (a *app) replyContinue(t *turn) {
	label := tr("Continue", "继续")
	ui.ButtonBase().Label(label).Tooltip(label).OnClick(func() { a.continueTurn(t) }).
		Style(s.Padding(4, 10), s.Radius(12), s.Background(bgField), s.BorderWidth(1),
			s.BorderColor(fgLine), s.Cursor(s.CursorPointer), s.Hover(s.Background(bgFieldHover))).
		Children(func() {
			ui.Text(label).Style(s.FontSize(12), s.TextColor(fgAccent), s.MaxLines(1))
		})
}

// continueTurn sends a short follow-up in the chat of t, asking the model to
// give the conclusion and next step of a turn that ended without an answer,
// or to carry on a task whose turn ran out of its tool budget.
func (a *app) continueTurn(t *turn) {
	if t == nil || a.busy.Get() {
		return
	}
	if c := a.conversationOf(t); c != nil && c != a.cur {
		return
	}
	text := continueTextFor(t)
	a.beginSend(text)
}

// continueTextFor picks the follow-up a Continue press sends: the plain
// "give the conclusion" line for an answerless turn, or "continue from where
// you stopped" for a budget-stopped, announced or interrupted turn.
func continueTextFor(t *turn) string {
	text := tr("Please give the conclusion and the next step.", "请给出结论和下一步。")
	if t != nil && t.outcome != nil {
		switch t.outcome.Peek() {
		case string(outcomeToolBudget), string(outcomeAnnounced), string(outcomeInterrupted):
			text = tr("Please continue the task from where you stopped.", "请从这里继续完成任务。")
		}
	}
	return text
}
