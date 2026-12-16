//go:build !windows

package tools

import "os/exec"

// procJob has nothing to do outside Windows: prepareProcess puts the command
// in its own process group and killTree signals the whole group.
type procJob struct{}

func startProcTree(cmd *exec.Cmd) *procJob { return nil }

func (j *procJob) kill(cmd *exec.Cmd) { killTree(cmd) }

func (j *procJob) close() {}
