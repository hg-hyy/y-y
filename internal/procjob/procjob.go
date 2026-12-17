// Package procjob starts yy's child processes inside a Windows Job Object.
// The process is created suspended, joined to a fresh job that kills every
// process in it when the job handle closes, and only then resumed, so not
// even its first instruction runs outside the job. The job also caps memory
// (JobMemoryLimit) and process count (JobActiveProcessLimit) for the whole
// tree. Outside Windows a child simply runs in its own process group.
package procjob
