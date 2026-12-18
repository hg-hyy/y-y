//go:build !windows

package procjob

import (
	"errors"
	"os/exec"
	"syscall"
)

// Job is an empty marker outside Windows: a child runs in its own process
// group and Kill signals the whole group.
type Job struct{}

// Prepare puts a child in its own process group.
func Prepare(cmd *exec.Cmd) {
	if cmd == nil {
		return
	}
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.Setpgid = true
}

// Start starts cmd in its own process group.
func Start(cmd *exec.Cmd) (*Job, error) {
	return StartWith(cmd, Options{})
}

// StartWith is Start; the runtime process check is Windows-only, so the
// options are ignored here.
func StartWith(cmd *exec.Cmd, _ Options) (*Job, error) {
	if cmd == nil {
		return nil, errors.New("no process to start")
	}
	Prepare(cmd)
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return &Job{}, nil
}

// Kill stops the whole process group.
func (j *Job) Kill(cmd *exec.Cmd) {
	if cmd != nil && cmd.Process != nil {
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		_ = cmd.Process.Kill()
	}
}

// Close does nothing outside Windows.
func (j *Job) Close() {}
