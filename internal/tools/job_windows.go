//go:build windows

package tools

import (
	"os/exec"

	"golang.org/x/sys/windows"
)

// procJob is a Windows Job Object holding a shell command and every process
// it starts, so a timeout or cancellation ends the whole tree, including
// children that detached from the console or a pipeline.
type procJob struct {
	job windows.Handle
}

// startProcTree puts cmd's process in a fresh Job Object and returns it, or
// nil when the job could not be made (killTree then falls back to taskkill).
func startProcTree(cmd *exec.Cmd) *procJob {
	if cmd == nil || cmd.Process == nil {
		return nil
	}
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return nil
	}
	h, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(cmd.Process.Pid))
	if err != nil {
		_ = windows.CloseHandle(job)
		return nil
	}
	err = windows.AssignProcessToJobObject(job, h)
	_ = windows.CloseHandle(h)
	if err != nil {
		_ = windows.CloseHandle(job)
		return nil
	}
	return &procJob{job: job}
}

// kill ends the job (the command and every process it started) and releases
// the handle. The taskkill fallback catches a process that could not join.
func (j *procJob) kill(cmd *exec.Cmd) {
	if j != nil && j.job != 0 {
		_ = windows.TerminateJobObject(j.job, 1)
		_ = windows.CloseHandle(j.job)
		j.job = 0
	}
	killTree(cmd)
}

// close releases the job handle without ending processes that are still
// running: a finished command's background children keep running as before.
func (j *procJob) close() {
	if j != nil && j.job != 0 {
		_ = windows.CloseHandle(j.job)
		j.job = 0
	}
}
