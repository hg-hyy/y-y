// Package procjob starts yy's child processes inside a Windows Job Object.
// The process is created suspended, joined to a fresh job that kills every
// process in it when the job handle closes, and only then resumed, so not
// even its first instruction runs outside the job. The job also caps memory
// (JobMemoryLimit) and process count (JobActiveProcessLimit) for the whole
// tree. Outside Windows a child simply runs in its own process group.
//
// StartWith adds a runtime check: on Windows the job's completion port
// reports every process that joins it, and Options.Block can stop one the
// command started indirectly (a script launching a blacklisted program).
// The root process's tree is also scanned periodically, because a packaged
// app (the Microsoft Store PowerShell 7, for one) starts its children
// outside yy's job where the port cannot see them.
package procjob

// Options configures the runtime process check for one started command.
type Options struct {
	// Block, when set, is called with the full executable path of every
	// process the command creates (the shell itself included). Returning a
	// non-empty program name stops that process at once.
	Block func(exePath string) string
	// Blocked, when set, is called after Block stopped a process, with the
	// name Block returned. It runs on the monitor goroutine.
	Blocked func(program string)
}
