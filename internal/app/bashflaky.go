package app

import (
	"fmt"
	"strings"
	"sync"

	"yy/internal/shown"
	"yy/internal/tools"
)

// bashExitTracker remembers the last exit code of each command in one run, so
// a command that fails and then passes on the same words (or the other way
// round) can be called out as flaky. It lives on the run context: nothing
// outlives the run, nothing is stored, and the command itself is untouched.
type bashExitTracker struct {
	mu   sync.Mutex
	last map[string]int
}

// noteFlakyBash records the command's exit code for this run and returns out
// with a note appended when the same command in the same folder just gave a
// different code. It only annotates the result: the call already ran, and
// neither the approval, the ledger nor the snapshot sees any difference. A
// command that timed out is not compared, since the clock is not the command.
func noteFlakyBash(rc *runContext, dir, command string, res tools.ShellResult, out string) string {
	if rc == nil || res.TimedOut {
		return out
	}
	command = strings.TrimSpace(command)
	if command == "" {
		return out
	}
	key := dir + "\x00" + command
	t := &rc.bashExits
	t.mu.Lock()
	prev, seen := t.last[key]
	if t.last == nil {
		t.last = map[string]int{}
	}
	t.last[key] = res.Code
	t.mu.Unlock()
	if !seen || prev == res.Code {
		return out
	}
	note := shown.NotePrefix + fmt.Sprintf(tr(
		"this command exited %d now and %d earlier in this run: it looks flaky. Do not retry it hoping for a pass; report it.",
		"这条命令这次退出码 %d，本次运行早些时候是 %d：疑似 flaky。不要靠重跑碰一次通过，直接报告它。"),
		res.Code, prev)
	if strings.TrimSpace(out) == "" {
		return note
	}
	return strings.TrimRight(out, "\n") + "\n" + note
}
