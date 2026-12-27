package app

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/microsoft/agent-framework-go/agent"

	"yy/internal/applog"
	"yy/internal/mcp"
	"yy/internal/resilience"
)

// resilienceMiddleware retries read-only calls that fail transiently, breaks
// a tool off after repeated transient failures, and keeps side-effecting
// calls in the call-id ledger so a repeated call id never runs twice. It sits
// inside the approval middleware: an approved call is retried or replayed
// without asking again, and a refused call never reaches it.
func (a *app) resilienceMiddleware(br *resilience.Breaker) agent.Middleware {
	return agent.Hooks{Function: func(next func(context.Context) (any, error), ctx context.Context, inv *agent.FunctionInvocationContext) (any, error) {
		if inv == nil || inv.Function == nil {
			return next(ctx)
		}
		name := inv.Function.Name()
		pol := a.resilience.Normalize()
		if br != nil {
			if ok, wait := br.Allow(name, pol.Now()); !ok {
				applog.Printf("circuit open for %s: %s left of the cooldown", name, wait.Round(time.Second))
				return fmt.Sprintf("Error: %s is temporarily unavailable after %d consecutive transient failures; try again in %s.",
					name, pol.Threshold, wait.Round(time.Second)), nil
			}
		}
		if resilience.ReadOnly(name, inv.Arguments) {
			return a.callReadOnly(next, ctx, inv, name, pol, br)
		}
		return a.callSideEffect(next, ctx, inv, name, pol, br)
	}}
}

// callReadOnly runs a read-only call, retrying it with the policy's backoff
// while it fails transiently. When the retries are used up the result gets a
// harness note and a dead letter is kept.
func (a *app) callReadOnly(next func(context.Context) (any, error), ctx context.Context, inv *agent.FunctionInvocationContext, name string, pol resilience.Policy, br *resilience.Breaker) (any, error) {
	attempts := 0
	var res any
	var err error
	text := ""
	for attempt := 0; ; attempt++ {
		res, err = next(ctx)
		text = toolResultText(res, err)
		attempts++
		if !transientFailure(text) {
			if br != nil {
				br.Succeed(name)
			}
			return res, err
		}
		if br != nil {
			if opened := br.Fail(name, pol.Now()); opened {
				applog.Printf("circuit opened for %s after %d consecutive transient failures", name, pol.Threshold)
			}
		}
		if attempt >= len(pol.Backoff) {
			break
		}
		wait := pol.Wait(pol.Backoff[attempt])
		applog.Printf("transient failure of %s (attempt %d): retrying in %s", name, attempts, wait)
		if sleepErr := pol.Sleep(ctx, wait); sleepErr != nil {
			// The turn ended while waiting: hand back the last failure.
			return text, nil
		}
	}
	note := fmt.Sprintf("\n[harness] %s failed with a transient error %d times in a row and was not retried further; tell the user it is unavailable right now and continue with what you can.", name, attempts)
	a.deadLetter(resilience.LedgerFrom(ctx), pol.Now(), inv.CallID, name, resilience.Digest(inv.Arguments), "read-only call failed transiently after retries: "+brief(text))
	return text + note, nil
}

// replayableSideEffect reports whether a side-effecting tool whose identical
// call already succeeded may be answered from the ledger without running
// again: overwriting a file with the same bytes leaves the same file either
// way.
func replayableSideEffect(name string) bool {
	switch name {
	case "write_file", "edit_file":
		return true
	}
	return false
}

// callSideEffect runs a side-effecting call at most once per call id: the
// intent is written to the ledger before it runs and its outcome after. A
// call id with an outcome is answered from the ledger; one with only an
// intent is not run again and is kept as a dead letter. A call issued under a
// new call id with the same tool and arguments as a recent outcome is caught
// by the digest index: write_file and edit_file replay that outcome, every
// other side-effecting tool is refused once and runs only when the model
// repeats the call, confirming the repeat is intentional.
func (a *app) callSideEffect(next func(context.Context) (any, error), ctx context.Context, inv *agent.FunctionInvocationContext, name string, pol resilience.Policy, br *resilience.Breaker) (any, error) {
	led := resilience.LedgerFrom(ctx)
	callID := inv.CallID
	digest := resilience.Digest(inv.Arguments)
	now := pol.Now()
	if led != nil {
		if callID != "" {
			if prior := led.Prior(callID); prior != nil {
				if prior.Phase == resilience.PhaseOutcome {
					applog.Printf("side-effect replay: %s call %s already ran; returning its recorded result", name, callID)
					return prior.Result, nil
				}
				reason := "an earlier run started this call and its outcome is unknown"
				a.deadLetter(led, now, callID, name, digest, reason)
				return "Error: " + reason + "; it was not run again automatically. Check the workspace state before trying again.", nil
			}
		}
		// A repeat after a successful file edit is a new action (the usual
		// edit-then-rerun-tests loop), not a duplicate side effect.
		if dup := led.Duplicate(name, digest, now, pol.DedupeWindow); dup != nil && !led.WrittenSince(dup) {
			if replayableSideEffect(name) {
				applog.Printf("side-effect digest replay: %s call %s repeats %s; returning its recorded result", name, callID, dup.CallID)
				return dup.Result, nil
			}
			if !led.ConfirmDuplicate(name, digest) {
				applog.Printf("suspected duplicate side effect: %s call %s repeats %s; asking for confirmation", name, callID, dup.CallID)
				return fmt.Sprintf("Error: suspected duplicate side effect: an identical %s call already ran at %s and %s. It was not run again. Check the workspace or external state first; if you are sure it must run again, issue the same call once more and it will run.",
					name, dup.At.Format("15:04:05"), outcomeSummary(dup)), nil
			}
			applog.Printf("confirmed repeat: %s call %s runs again despite %s", name, callID, dup.CallID)
		}
		if callID == "" {
			// Providers that give no call id still get ledger protection: the
			// synthetic id keeps the intent/outcome pair, while the digest
			// index is what catches a repeat.
			callID = "auto-" + digest + "-" + strconv.FormatInt(now.UnixNano(), 36)
		}
		prior, berr := led.Begin(callID, name, digest, now)
		if berr != nil {
			applog.Printf("side-effect ledger write failed (%s): %v", callID, berr)
		}
		if prior != nil {
			// Another concurrent goroutine won the check-then-begin race.
			if prior.Phase == resilience.PhaseOutcome {
				return prior.Result, nil
			}
			reason := "an earlier run started this call and its outcome is unknown"
			a.deadLetter(led, now, callID, name, digest, reason)
			return "Error: " + reason + "; it was not run again automatically. Check the workspace state before trying again.", nil
		}
	}
	if key := resilience.IdempotencyKey(callID); key != "" {
		// A retry of the same call id sends the same key to external systems
		// that accept one (MCP _meta, HTTP Idempotency-Key).
		ctx = mcp.WithIdempotencyKey(ctx, key)
	}
	res, err := next(ctx)
	text := toolResultText(res, err)
	failed := err != nil || isFailure(text)
	transient := transientFailure(text)
	if br != nil {
		if transient {
			if opened := br.Fail(name, pol.Now()); opened {
				applog.Printf("circuit opened for %s after %d consecutive transient failures", name, pol.Threshold)
			}
		} else {
			br.Succeed(name)
		}
	}
	if led != nil {
		if cerr := led.Complete(callID, text, failed, pol.Now()); cerr != nil {
			applog.Printf("side-effect ledger outcome failed (%s): %v", callID, cerr)
		}
		if transient {
			a.deadLetter(led, pol.Now(), callID, name, digest, "side-effecting call failed transiently and was not retried: "+brief(text))
		}
	}
	if failed {
		if note := a.runCompensations(ctx, name); note != "" && err == nil {
			res = text + note
		}
	} else {
		a.recordCompensation(ctx, name, callID, inv.Arguments)
	}
	return res, err
}

// outcomeSummary describes a recorded outcome in a few words: that it
// succeeded with the brief result, or that it ended in a transient error
// whose effect is uncertain.
func outcomeSummary(r *resilience.Record) string {
	if r.Failed {
		return "ended with an uncertain error (" + brief(r.Result) + ")"
	}
	return "succeeded (" + brief(r.Result) + ")"
}

// deadLetter logs a dead letter and appends it to the chat's dead-letter
// file when a ledger is open.
func (a *app) deadLetter(led *resilience.Ledger, at time.Time, callID, name, digest, reason string) {
	applog.Printf("dead letter: %s call %s: %s", name, callID, reason)
	if led == nil {
		return
	}
	entry := resilience.Entry{At: at, CallID: callID, Tool: name, ArgsDigest: digest, Reason: reason}
	if err := led.DeadLetter(entry); err != nil {
		applog.Printf("dead-letter write failed (%s): %v", callID, err)
		return
	}
	// The chat's unfinished-actions panel reads the dead letters; refresh it
	// on the window's thread.
	a.post(a.refreshDeadLetters)
}

// transientFailure reports whether a tool result is an error text describing
// a transient failure; a successful result that merely mentions "timeout" is
// not one.
func transientFailure(text string) bool {
	return isFailure(text) && resilience.Transient(text)
}

// brief shortens a result to its first line, at most 160 characters, for a
// log line or a dead letter.
func brief(text string) string {
	line := strings.TrimSpace(text)
	if i := strings.IndexByte(line, '\n'); i >= 0 {
		line = strings.TrimSpace(line[:i])
	}
	if r := []rune(line); len(r) > 160 {
		line = string(r[:160]) + "…"
	}
	return line
}
