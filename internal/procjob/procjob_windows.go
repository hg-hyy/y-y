//go:build windows

package procjob

import (
	"errors"
	"os/exec"
	"strconv"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	createNoWindow  = 0x08000000
	createSuspended = 0x00000004
)

const (
	// JobMemoryLimit is the most memory (in bytes) all processes in one job
	// may commit together: 2 GiB. A command that tries to allocate more is
	// refused by Windows instead of pushing the machine into swapping.
	JobMemoryLimit = 2 << 30
	// JobActiveProcessLimit is the most processes one job may hold at once:
	// 64. It caps fork-bomb style commands while leaving room for a build or
	// a test run's workers.
	JobActiveProcessLimit = 64
)

// Job is a Windows Job Object holding one started process and its children.
type Job struct {
	job windows.Handle
}

// Prepare sets the process attributes for a child that is not tracked by a
// Job: no console window flashes on the screen.
func Prepare(cmd *exec.Cmd) {
	if cmd == nil {
		return
	}
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.HideWindow = true
	cmd.SysProcAttr.CreationFlags |= createNoWindow
}

// Start starts cmd suspended, joins it to a fresh Job Object with
// kill-on-close, and only then resumes its main thread, so a child cannot
// start another process before it is in the job. When the job cannot be made
// the process is still resumed and the returned Job's Kill falls back to
// taskkill.
func Start(cmd *exec.Cmd) (*Job, error) {
	if cmd == nil {
		return nil, errors.New("no process to start")
	}
	Prepare(cmd)
	cmd.SysProcAttr.CreationFlags |= createSuspended
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	pid := uint32(cmd.Process.Pid)
	job, jobErr := newJob(pid)
	if err := resumeProcess(pid); err != nil {
		if job != 0 {
			_ = windows.CloseHandle(job)
		}
		_ = cmd.Process.Kill()
		return nil, err
	}
	if jobErr != nil {
		return &Job{}, nil
	}
	return &Job{job: job}, nil
}

// newJob makes a job that kills its processes when the handle closes and
// assigns pid to it.
func newJob(pid uint32) (windows.Handle, error) {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return 0, err
	}
	var info windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	info.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE |
		windows.JOB_OBJECT_LIMIT_JOB_MEMORY | windows.JOB_OBJECT_LIMIT_ACTIVE_PROCESS
	info.BasicLimitInformation.ActiveProcessLimit = JobActiveProcessLimit
	info.JobMemoryLimit = JobMemoryLimit
	if _, err := windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info))); err != nil {
		_ = windows.CloseHandle(job)
		return 0, err
	}
	h, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, pid)
	if err != nil {
		_ = windows.CloseHandle(job)
		return 0, err
	}
	err = windows.AssignProcessToJobObject(job, h)
	_ = windows.CloseHandle(h)
	if err != nil {
		_ = windows.CloseHandle(job)
		return 0, err
	}
	return job, nil
}

// resumeProcess resumes every thread of a process started suspended.
func resumeProcess(pid uint32) error {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPTHREAD, 0)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(snap)
	var entry windows.ThreadEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))
	if err := windows.Thread32First(snap, &entry); err != nil {
		return err
	}
	found := false
	for {
		if entry.OwnerProcessID == pid {
			h, err := windows.OpenThread(windows.THREAD_SUSPEND_RESUME, false, entry.ThreadID)
			if err != nil {
				return err
			}
			_, rerr := windows.ResumeThread(h)
			_ = windows.CloseHandle(h)
			if rerr != nil {
				return rerr
			}
			found = true
		}
		if err := windows.Thread32Next(snap, &entry); err != nil {
			break
		}
	}
	if !found {
		return errors.New("the started process has no thread to resume")
	}
	return nil
}

// Kill ends the job (the process and every process it started) and releases
// the handle. The taskkill fallback catches a process that could not join.
func (j *Job) Kill(cmd *exec.Cmd) {
	if j != nil && j.job != 0 {
		_ = windows.TerminateJobObject(j.job, 1)
		_ = windows.CloseHandle(j.job)
		j.job = 0
	}
	if cmd == nil || cmd.Process == nil {
		return
	}
	tk := exec.Command("taskkill", "/T", "/F", "/PID", strconv.Itoa(cmd.Process.Pid))
	tk.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
	_ = tk.Run()
	_ = cmd.Process.Kill()
}

// Close releases the job handle. With kill-on-close any process still in the
// job (a command's background children included) ends with the handle.
func (j *Job) Close() {
	if j != nil && j.job != 0 {
		_ = windows.CloseHandle(j.job)
		j.job = 0
	}
}
