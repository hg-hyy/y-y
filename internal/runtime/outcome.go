package runtime

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/microsoft/agent-framework-go/message"

	"yy/internal/applog"
)

// Turn outcome notes and classification: how a finished or stopped turn is
// recorded in the session journal and in the log, and the harness lines a
// truncated, empty or answerless turn leaves for the model.
const (
	// ContinueTurnNote asks the model to resume a reply cut off by the
	// output token limit, without repeating what it already wrote.
	ContinueTurnNote = "[harness] your previous answer was cut off by the output token limit. Continue it from exactly where it stopped, without repeating what you already wrote."
	// CostCapNote replaces the stopped-turn note when the cost cap ends a
	// turn, so the model knows why it stopped and what is still allowed.
	CostCapNote = "[harness] this turn stopped at the cost cap: it spent %s of the %s limit. The work above is kept; answer the user with what you have, or raise cost.max_per_turn_usd in config.json to allow more."
	// EmptyTurnNote tells the model its previous turn ended with neither an
	// answer nor a tool call, so the next request is not a silent retry.
	EmptyTurnNote = "[harness] the previous turn ended without any answer text or tool call. Answer the user's message directly next time."
	// EmptyRetryNote asks the model to answer again after a response with
	// neither answer text nor a tool call, within the same turn.
	EmptyRetryNote = "[harness] the previous response was empty: it carried neither answer text nor a tool call. Answer the user's question directly now."
	// NoFinalAnswerNote asks the model, in one short Chinese message, for the
	// result and next step after a turn that ran tools but wrote no answer.
	NoFinalAnswerNote = "[harness] 你刚才调用了工具，但没有给出最终回复。请用中文简短说明：工具执行的结果与结论，以及下一步建议。"
	// AnnounceNote asks the model to take the step it just announced: its
	// last reply described what it would do next without calling a tool, so
	// the turn ended without doing it.
	AnnounceNote = "[harness] your last message announced the next step but called no tool, so the turn ended without taking it. Call the tools for that step now, or give the final answer if the task is already done; do not reply with another announcement."
	// WallClockNote replaces the stopped-turn note when the per-turn
	// wall-clock limit ends a turn: it names what was done (how many tool
	// calls, the last one) and says the rest of the task was left undone.
	WallClockNote = "[harness] this turn hit its %s wall-clock limit and was stopped. Done: %d tool call(s)%s. Not done: whatever the task still needs after that point; the work above is kept. Continue from it when the user asks, or raise tools.max_turn_seconds in config.json."
	// FailedTurnNote replaces the stopped-turn note when the model request
	// failed part way through a turn: the messages above are kept, so the
	// next message continues from the completed work instead of starting
	// over and paying for the same exploration again.
	FailedTurnNote = "[harness] the model request failed before this turn finished. The messages above are what the user asked and what had already been done; continue from them if the next message refers to this task."
)

// TurnOutcome is how a turn ended, written to the session journal's turn_end
// event and to yy.log.
type TurnOutcome string

const (
	// OutcomeDone is a turn that answered with text, or reasoned without
	// needing an answer (reasoning-only is not an empty turn).
	OutcomeDone TurnOutcome = "done"
	// OutcomeTruncated is a turn whose last answer still hit the output
	// token limit after the one continuation attempt.
	OutcomeTruncated TurnOutcome = "truncated"
	// OutcomeEmpty is a turn that produced no text, no tool call and no
	// reasoning: the model "thought" and stopped, which is not a success.
	OutcomeEmpty TurnOutcome = "empty"
	// OutcomeNoFinalAnswer is a turn that called tools but ended with no
	// answer text, even after the one runtime continuation prompt: the work
	// ran but the user got no written conclusion.
	OutcomeNoFinalAnswer TurnOutcome = "no_final_answer"
	// OutcomeStopped is a turn the user stopped.
	OutcomeStopped TurnOutcome = "stopped"
	// OutcomeCostCapped is a turn stopped by the per-turn cost cap.
	OutcomeCostCapped TurnOutcome = "cost_capped"
	// OutcomeTimedOut is a turn stopped by the per-turn wall-clock limit.
	OutcomeTimedOut TurnOutcome = "timed_out"
	// OutcomeToolBudget is a turn that ran out of its tool call budget: a
	// call was refused for it, so the work may be incomplete even when the
	// model wrote an answer with the progress so far. The chat offers
	// Continue, which starts a new turn with a fresh budget.
	OutcomeToolBudget TurnOutcome = "tool_budget"
	// OutcomeAnnounced is a turn whose last reply only announced the next
	// step without calling a tool, so the task stopped short even after the
	// runtime asked it once to act: the chat offers Continue.
	OutcomeAnnounced TurnOutcome = "announced"
)

// ClassifyTurn names how a finished turn ended from its last finish reason,
// the length of the answer text, the number of tool calls it made and whether
// the model reasoned at all.
func ClassifyTurn(finish string, textLen, toolCalls int, reasoned bool) TurnOutcome {
	switch {
	case finish == "length":
		return OutcomeTruncated
	case textLen == 0 && toolCalls > 0:
		return OutcomeNoFinalAnswer
	case textLen == 0 && toolCalls == 0 && !reasoned:
		return OutcomeEmpty
	}
	return OutcomeDone
}

// askAgain asks the model once, within the same turn, to redo what its last
// reply left undone: what names the case and why the action for the log, and
// note is the harness line put before the retry. A failed retry is logged
// and returned, so the turn ends with it as before.
func (c *Core) askAgain(run func([]*message.Message) error, conv int, note, what, why string) error {
	applog.Printf("%s (chat %d, model %s): %s", what, conv, c.Model, why)
	if cerr := run([]*message.Message{c.UserMessage(note, false)}); cerr != nil {
		applog.Printf("continuation failed (chat %d, model %s): %v", conv, c.Model, cerr)
		return cerr
	}
	return nil
}

// replyTracker keeps the latest model reply's text and tool call count: how
// a turn ended depends on what its last reply did, not on the turn's totals,
// because an earlier reply that called tools says nothing about the last one.
type replyTracker struct {
	text      strings.Builder
	tools     int
	last      string
	lastTools int
}

// textPart records streamed answer text of the reply in progress.
func (r *replyTracker) textPart(s string) { r.text.WriteString(s) }

// toolCall records a tool call the reply in progress made.
func (r *replyTracker) toolCall() { r.tools++ }

// result closes the reply whose tool calls just finished: the model's next
// reply starts from a clean slate after the tool results go back to it.
func (r *replyTracker) result() { r.close() }

// end closes the reply in progress when the provider reports it stopped
// generating. A tool-call finish reason can arrive before the assembled
// calls themselves, so it leaves the tracker open for the call update that
// follows; a provider that reports no finish reason leaves the last finished
// reply in place.
func (r *replyTracker) end(finish string) {
	if finish == "" || finish == "tool_calls" {
		return
	}
	r.close()
}

// close records the reply in progress as the last finished one. An empty
// segment (no text and no tool call) closes nothing, so a stray closing
// update cannot erase the reply that just finished.
func (r *replyTracker) close() {
	if r.text.Len() == 0 && r.tools == 0 {
		return
	}
	r.last = r.text.String()
	r.lastTools = r.tools
	r.text.Reset()
	r.tools = 0
}

// announced reports whether the last finished reply announced a step it did
// not take: no tool call, and text that reads as an announcement.
func (r *replyTracker) announced() bool {
	return r.lastTools == 0 && LooksLikeAnnouncement(r.last)
}

// reset drops the reply in progress and the last finished one, for a retry
// that starts the answer over.
func (r *replyTracker) reset() {
	r.text.Reset()
	r.tools = 0
	r.last = ""
	r.lastTools = 0
}

// announcementCues are phrases that, in a reply with no tool call, mean the
// model is about to describe a step it means to take rather than report a
// result. The closings are stripped first, so a finished answer ending in
// "让我知道" or "let me know" never counts as an announcement.
var announcementCues = []string{
	"我来", "让我", "我这就", "接下来我", "下面我", "下一步我", "现在开始",
	"现在就", "现在先", "现在去", "先来", "马上开始",
	"let me ", "i'll now", "now i'll", "now i will", "i will now",
	"next, i'll", "next, i will", "i'm going to", "i am going to", "i'm about to",
}

// announcementClosings are the polite endings of a finished answer.
var announcementClosings = []string{"让我知道", "let me know"}

// planCues introduce a plan in a short reply that states it after a colon
// ("现在真实玩一局：先…，再…").
var planCues = []string{"现在", "接下来", "下面", "下一步", "马上", "即将"}

// LooksLikeAnnouncement reports whether a reply with no tool call reads as
// announcing the next step instead of answering: it stops mid-thought (ends
// with a colon, ellipsis, comma or semicolon), it opens a sentence with
// intent to act, or it lays out a plan after a colon ("现在…：先…，再…"). A
// long reply is taken as an answer: an announcement is short.
func LooksLikeAnnouncement(text string) bool {
	t := strings.TrimSpace(text)
	if t == "" || utf8.RuneCountInString(t) > 240 {
		return false
	}
	if (strings.HasSuffix(t, "...") && !strings.HasSuffix(t, "/...")) || strings.HasSuffix(t, "——") {
		return true
	}
	if r := []rune(t); strings.ContainsRune(":：…，,；;", r[len(r)-1]) {
		return true
	}
	lower := strings.ToLower(t)
	for _, c := range announcementClosings {
		lower = strings.ReplaceAll(lower, c, "")
	}
	for _, c := range announcementCues {
		if cueAtSentenceStart(lower, c) {
			return true
		}
	}
	colon := strings.IndexAny(lower, "：:")
	if colon < 0 {
		return false
	}
	head, steps := lower[:colon], lower[colon:]
	planned := false
	for _, c := range planCues {
		if strings.Contains(head, c) {
			planned = true
			break
		}
	}
	return planned && strings.Contains(steps, "先") &&
		(strings.Contains(steps, "再") || strings.Contains(steps, "然后") || strings.Contains(steps, "接着"))
}

// cueAtSentenceStart reports whether cue opens the reply or one of its
// sentences, so a finished answer that mentions the phrase mid-sentence
// ("有问题我来处理") is not taken for an announcement.
func cueAtSentenceStart(text, cue string) bool {
	for i := 0; i < len(text); {
		if strings.HasPrefix(text[i:], cue) {
			return true
		}
		j := strings.IndexAny(text[i:], "。！？.!?\n")
		if j < 0 {
			return false
		}
		i += j + 1
		for i < len(text) && (text[i] == ' ' || text[i] == '\t') {
			i++
		}
	}
	return false
}

// toolCall is one call the model made in a turn, kept until its result
// arrives so the fallback summary can name the files it wrote.
type toolCall struct {
	name, args string
}

// turnSummary collects what a turn did with its tools for the deterministic
// fallback summary of a turn that ended without answer text.
type turnSummary struct {
	root    string
	pending map[string]toolCall
	ok      int
	failed  int
	files   []string
	seen    map[string]bool
}

func newTurnSummary(root string) *turnSummary {
	return &turnSummary{root: root, pending: map[string]toolCall{}, seen: map[string]bool{}}
}

// call records a tool call the model made.
func (s *turnSummary) call(id, name, args string) {
	if id == "" {
		return
	}
	s.pending[id] = toolCall{name: name, args: args}
}

// result records a tool result: success or failure, and the relative path a
// successful write_file or edit_file changed.
func (s *turnSummary) result(id, text string) {
	call, known := s.pending[id]
	delete(s.pending, id)
	if isToolFailure(text) {
		s.failed++
		return
	}
	s.ok++
	if !known || (call.name != "write_file" && call.name != "edit_file") {
		return
	}
	var in struct {
		Path string `json:"path"`
	}
	if json.Unmarshal([]byte(call.args), &in) != nil || strings.TrimSpace(in.Path) == "" {
		return
	}
	rel := s.relPath(in.Path)
	if !s.seen[rel] {
		s.seen[rel] = true
		s.files = append(s.files, rel)
	}
}

// relPath turns a tool's path argument into the slash-separated path relative
// to the workspace when it lies inside it.
func (s *turnSummary) relPath(p string) string {
	p = filepath.FromSlash(strings.TrimSpace(p))
	if filepath.IsAbs(p) && s.root != "" {
		if rel, err := filepath.Rel(s.root, p); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			p = rel
		}
	}
	return filepath.ToSlash(filepath.Clean(p))
}

// isToolFailure reports whether a tool result text is an error, a stopped
// call or the truncation receipt.
func isToolFailure(text string) bool {
	t := strings.TrimSpace(text)
	return strings.HasPrefix(t, "Error:") || strings.HasPrefix(t, "Error ") ||
		strings.HasPrefix(t, "Stopped:") || strings.HasPrefix(t, "[truncated]")
}

// FinalAnswerSummary is the deterministic fallback summary of a turn that
// called tools but ended without answer text: the call count, how many
// succeeded and failed, and the files written or edited.
func FinalAnswerSummary(calls, ok, failed int, files []string) string {
	list := "无"
	if len(files) > 0 {
		list = strings.Join(files, "、")
	}
	return fmt.Sprintf("本轮调用了 %d 次工具（成功 %d，失败 %d），写入/编辑的文件：%s。模型没有给出文字结论，可以继续提问让它补充结论。", calls, ok, failed, list)
}

// turnDoneLog formats a finished turn's log line from the turn's own totals:
// elapsed time, model, input/cached/output tokens and the outcome. The chat's
// running totals stay in the transcript meta; the log line answers "what did
// this turn cost", so a long chat does not hide one expensive turn.
func turnDoneLog(turnNo int, elapsed time.Duration, model string, in, cached, out int64, outcome TurnOutcome) string {
	pct := 0.0
	if in > 0 {
		pct = float64(cached) * 100 / float64(in)
	}
	return fmt.Sprintf("turn %d done in %s (model %s, in %d cached %d (%.0f%%) out %d, outcome %s)",
		turnNo, elapsed.Round(time.Millisecond), model, in, cached, pct, out, outcome)
}

// FormatUsageCost formats a cost in micro-dollars as the meter shows it.
func FormatUsageCost(micros int64) string {
	usd := float64(micros) / 1e6
	if usd > 0 && usd < 0.01 {
		return fmt.Sprintf("$%.4f", usd)
	}
	return fmt.Sprintf("$%.2f", usd)
}
