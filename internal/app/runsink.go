package app

import "yy/internal/compact"

// runSink receives what a run streams: its text (cumulative), a reset of the
// text, the steps of its tool calls, the model's reasoning, and what each
// call was given and answered.
type runSink struct {
	text       func(string)
	resetText  func()
	step       func(callID, lead, strong, tail string)
	endStep    func(callID string)
	think      func(string)
	resetThink func()
	stepCall   func(callID, name, args string)
	stepResult func(callID, result string)
	// note receives the result of an automatic compaction of the run, so
	// the chat can say its history was compacted.
	note func(compact.Result)
	// outcome receives how the turn ended, so the chat can say the model
	// gave no answer or an empty reply and offer to continue.
	outcome func(turnOutcome)
}

// Text, ResetText, Step and EndStep satisfy the runtime kernel's Sink: a nil
// callback is simply not called.
func (s runSink) Text(full string) {
	if s.text != nil {
		s.text(full)
	}
}

func (s runSink) ResetText() {
	if s.resetText != nil {
		s.resetText()
	}
}

func (s runSink) Step(callID, lead, strong, tail string) {
	if s.step != nil {
		s.step(callID, lead, strong, tail)
	}
}

func (s runSink) EndStep(callID string) {
	if s.endStep != nil {
		s.endStep(callID)
	}
}

// Think, ResetThink, StepCall and StepResult carry what the details view
// shows; a sink that leaves them nil (the headless one) ignores them.
func (s runSink) Think(full string) {
	if s.think != nil {
		s.think(full)
	}
}

func (s runSink) ResetThink() {
	if s.resetThink != nil {
		s.resetThink()
	}
}

func (s runSink) StepCall(callID, name, args string) {
	if s.stepCall != nil {
		s.stepCall(callID, name, args)
	}
}

func (s runSink) StepResult(callID, result string) {
	if s.stepResult != nil {
		s.stepResult(callID, result)
	}
}
