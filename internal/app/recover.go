// Recovery after an interrupted turn: a turn that starts while the chat's
// state index is still open (the previous turn began but never ended) gets a
// harness note naming the tool calls that already completed, reconciled with
// the side-effect ledger, so the model continues from where it stopped
// instead of starting the turn over.
package app

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"yy/internal/resilience"
	"yy/internal/session"
	"yy/internal/transcript"
)

// recoverNote builds the harness line put before the user's message when the
// previous turn was interrupted before it finished; it returns "" when there
// is nothing to recover. The state index lists the calls journaled as
// completed; the side-effect ledger adds calls whose outcome was recorded
// after the last journal line (a crash in between) and names calls that
// started without a recorded outcome so the model checks the workspace before
// repeating them.
func (a *app) recoverNote(_ context.Context, store *transcript.Store) string {
	if store == nil {
		return ""
	}
	dir := store.Dir()
	st, err := session.LoadState(dir)
	if err != nil || st == nil || !st.Open {
		return ""
	}
	cp, _ := session.LoadCheckpoint(dir)
	steps := append([]session.Step(nil), st.Completed...)
	seen := make(map[string]bool, len(steps))
	for _, s := range steps {
		if s.CallID != "" {
			seen[s.CallID] = true
		}
	}
	var uncertain []resilience.Record
	if led, lerr := resilience.OpenLedger(filepath.Join(dir, "sideeffects.jsonl")); lerr == nil {
		for _, r := range led.Records() {
			// The ledger spans every turn of the chat; only records written
			// since this interrupted turn started belong to its recovery.
			if !st.StartedAt.IsZero() && r.At.Before(st.StartedAt) {
				continue
			}
			if r.Phase == resilience.PhaseOutcome {
				if r.CallID != "" && !seen[r.CallID] {
					seen[r.CallID] = true
					steps = append(steps, session.Step{CallID: r.CallID, Tool: r.Tool, Digest: r.ArgsDigest, OK: !r.Failed, At: r.At})
				}
			} else if r.Phase == resilience.PhaseIntent && !seen[r.CallID] {
				uncertain = append(uncertain, r)
			}
		}
		_ = led.Close()
	}
	if len(steps) == 0 && len(uncertain) == 0 && (cp == nil || (strings.TrimSpace(cp.Prompt) == "" && strings.TrimSpace(cp.Text) == "")) {
		return ""
	}
	var b strings.Builder
	fmt.Fprintf(&b, "[harness] the previous turn (turn %d) was interrupted before it finished", st.Turn)
	if st.Goal != "" {
		fmt.Fprintf(&b, "; its goal was: %s", st.Goal)
	}
	b.WriteString(". Do not start it over.")
	if cp != nil && strings.TrimSpace(cp.Prompt) != "" {
		fmt.Fprintf(&b, "\nWhat the person asked:\n%s", clipText(cp.Prompt, 4000))
	}
	if cp != nil && strings.TrimSpace(cp.Text) != "" {
		fmt.Fprintf(&b, "\nThe answer written before the interruption (keep it, do not repeat it):\n%s", clipText(cp.Text, 4000))
	}
	if len(steps) > 0 {
		b.WriteString(" These tool calls already completed:")
		for _, s := range steps {
			status := "ok"
			if !s.OK {
				status = "failed"
			}
			fmt.Fprintf(&b, "\n- %s %s (%s)", s.Tool, stepCallID(s.CallID), status)
		}
	}
	if len(uncertain) > 0 {
		b.WriteString("\nCalls whose outcome is unknown (started but never recorded a result; check the workspace state before repeating them):")
		for _, r := range uncertain {
			fmt.Fprintf(&b, "\n- %s %s", r.Tool, stepCallID(r.CallID))
		}
	}
	b.WriteString("\nContinue the work from where it stopped.")
	return b.String()
}

// stepCallID names a call in the recovery note; a provider that gave no call
// id still gets a readable placeholder.
func stepCallID(callID string) string {
	if strings.TrimSpace(callID) == "" {
		return "(no call id)"
	}
	return callID
}

// interruptedNotice is the line a reopened chat shows when its last turn is
// still open in state.json: the process died mid-turn and nothing closed it.
// It names what was kept and asks whether to continue instead of pretending
// the turn ended.
func interruptedNotice(st *session.State) string {
	n := 0
	if st != nil {
		n = len(st.Completed)
	}
	return fmt.Sprintf(tr("The previous turn (turn %d) was interrupted before it finished (%d completed tool calls kept). Click Continue to resume from where it stopped.",
		"上一轮（第 %d 轮）在完成前被中断（已保留 %d 个已完成的工具调用）。点击“继续”从中断处接着做。"), st.Turn, n)
}

// clipText trims text to at most max runes, marking the cut, so a long
// checkpointed prompt or partial answer does not swamp the recovery note.
func clipText(text string, max int) string {
	text = strings.TrimSpace(text)
	r := []rune(text)
	if len(r) <= max {
		return text
	}
	return string(r[:max]) + "…"
}
