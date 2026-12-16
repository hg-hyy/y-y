// Running one program directly (not through a shell) with the same process
// tree cleanup a shell command gets: a skill script gets its own timeout and
// a bounded output so a runaway script cannot hang a turn or flood the
// context.
package tools

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"time"
)

const (
	// DefaultScriptTimeout bounds one skill script run.
	DefaultScriptTimeout = 60 * time.Second
	// DefaultScriptOutputChars is how much script output reaches the model;
	// the rest is cut in the middle with a marker.
	DefaultScriptOutputChars = 8000
)

// CommandResult is what one direct program run produced.
type CommandResult struct {
	// Output is the combined stdout and stderr, decoded and capped.
	Output string
	// Code is the exit status.
	Code int
	// TimedOut is true when the run was stopped at its timeout (or by the
	// caller's cancellation): the whole process tree was ended.
	TimedOut bool
	// Truncated is true when the output was longer than the cap.
	Truncated bool
}

// RunCommand runs name with args in dir, combines its output and bounds the
// run by timeout. On timeout or cancellation the process and every process it
// started are ended, so a script that leaves children behind does not leak
// them into the rest of the turn.
func RunCommand(ctx context.Context, name string, args []string, dir string, timeout time.Duration, maxChars int) (CommandResult, error) {
	if name == "" {
		return CommandResult{}, errors.New("no program to run")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if timeout <= 0 {
		timeout = DefaultScriptTimeout
	}
	if timeout > MaxTimeout {
		timeout = MaxTimeout
	}
	if maxChars <= 0 {
		maxChars = DefaultScriptOutputChars
	}
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	cmd.WaitDelay = 2 * time.Second
	prepareProcess(cmd)
	var buf bytes.Buffer
	cmd.Stdout = &buf
	cmd.Stderr = &buf
	if err := cmd.Start(); err != nil {
		return CommandResult{}, fmt.Errorf("could not start %s: %v", name, err)
	}
	job := startProcTree(cmd)
	defer job.close()
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()

	var waitErr error
	timedOut := false
	select {
	case waitErr = <-done:
	case <-runCtx.Done():
		// The context carries both the timeout and a caller's cancellation.
		// In either case the tree is stopped and reported as a stop, not a
		// script failure.
		timedOut = true
		job.kill(cmd)
		select {
		case waitErr = <-done:
		case <-time.After(5 * time.Second):
			_ = cmd.Process.Kill()
		}
	}
	res := CommandResult{TimedOut: timedOut}
	if waitErr != nil && !timedOut {
		var exitErr *exec.ExitError
		if errors.As(waitErr, &exitErr) {
			res.Code = exitErr.ExitCode()
		}
	}
	text := decodeOutput(buf.Bytes())
	if r := []rune(text); len(r) > maxChars {
		res.Truncated = true
		text = TruncateMiddle(text, maxChars)
	}
	res.Output = text
	return res, nil
}
