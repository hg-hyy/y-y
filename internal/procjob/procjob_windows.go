//go:build windows

package procjob

import (
	"errors"
	"os/exec"
	"strconv"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	createNoWindow  = 0x08000000
	createSuspended = 0x00000004
)

const (
	// jobObjectMsgNewProcess is JOB_OBJECT_MSG_NEW_PROCESS: the completion
	// port receives it when a process joins the job, with the process id in
	// the overlapped value.
	jobObjectMsgNewProcess = 6
	// jobObjectMsgStop wakes the monitor when the job is closed.
	jobObjectMsgStop = 0xFFFF
)

// pollInterval is how often the process tree is scanned as a fallback for
// processes the completion port cannot see. A packaged app (the Microsoft
// Store PowerShell 7, for one) starts its children outside yy's job, so
// their creation is never reported; scanning the tree of the root process
// catches them within one interval.
const pollInterval = 250 * time.Millisecond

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

// stillActive is STILL_ACTIVE: the exit code a running process reports.
const stillActive = 259

// Job is a Windows Job Object holding one started process and its children.
// When a process check was given, port carries the job's creation messages,
// poll scans the root's process tree as a fallback, done and pollDone are
// closed when the monitor and the poller have stopped. desc remembers the
// descendants the poller saw, so Kill can end a process whose parent already
// exited and left it outside the job.
type Job struct {
	job       windows.Handle
	port      windows.Handle
	done      chan struct{}
	pollStop  chan struct{}
	pollDone  chan struct{}
	root      uint32
	block     func(exePath string) string
	onBlocked func(program string)
	mu        sync.Mutex
	blocked   bool
	reported  map[string]bool
	descMu    sync.Mutex
	desc      map[uint32]bool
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
	// A restricted token (the OS sandbox) cannot start a child with
	// CREATE_NO_WINDOW: the child dies in DLL init with 0xc0000142. The
	// hidden window is still enough to keep the console off screen.
	if cmd.SysProcAttr.Token == 0 {
		cmd.SysProcAttr.CreationFlags |= createNoWindow
	}
}

// Start starts cmd suspended, joins it to a fresh Job Object with
// kill-on-close, and only then resumes its main thread, so a child cannot
// start another process before it is in the job. When the job cannot be made
// the process is still resumed and the returned Job's Kill falls back to
// taskkill.
func Start(cmd *exec.Cmd) (*Job, error) {
	return StartWith(cmd, Options{})
}

// StartWith is Start with a runtime process check: every process the job
// holds is reported to opt.Block by its executable path and stopped when the
// check names it. When the completion port cannot be attached the command
// still runs under the job's limits, without the runtime check.
func StartWith(cmd *exec.Cmd, opt Options) (*Job, error) {
	if cmd == nil {
		return nil, errors.New("no process to start")
	}
	Prepare(cmd)
	cmd.SysProcAttr.CreationFlags |= createSuspended
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	pid := uint32(cmd.Process.Pid)
	job, jobErr := newJob(pid, opt)
	if err := resumeProcess(pid); err != nil {
		if job != nil && job.wasBlocked() {
			// The runtime check stopped the process before it could run:
			// the caller still gets the job so it can report the block.
			_ = cmd.Process.Kill()
			return job, nil
		}
		if job != nil {
			job.Close()
		}
		_ = cmd.Process.Kill()
		return nil, err
	}
	if jobErr != nil {
		return &Job{}, nil
	}
	return job, nil
}

// newJob makes a job that kills its processes when the handle closes,
// watches process creation when a check was given, and assigns pid to it.
func newJob(pid uint32, opt Options) (*Job, error) {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return nil, err
	}
	var info windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	info.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE |
		windows.JOB_OBJECT_LIMIT_JOB_MEMORY | windows.JOB_OBJECT_LIMIT_ACTIVE_PROCESS
	info.BasicLimitInformation.ActiveProcessLimit = JobActiveProcessLimit
	info.JobMemoryLimit = JobMemoryLimit
	if _, err := windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info))); err != nil {
		_ = windows.CloseHandle(job)
		return nil, err
	}
	j := &Job{job: job, root: pid, block: opt.Block, onBlocked: opt.Blocked}
	if opt.Block != nil {
		// A failed watch leaves the job without the runtime check: the
		// command still runs under its limits.
		_ = j.watch()
	}
	h, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, pid)
	if err != nil {
		j.Close()
		return nil, err
	}
	err = windows.AssignProcessToJobObject(job, h)
	_ = windows.CloseHandle(h)
	if err != nil {
		j.Close()
		return nil, err
	}
	// The poller always runs: it records the descendants of the root so Kill
	// can end one that outlived its parent, even without a process check.
	j.startPoll(pid)
	return j, nil
}

// watch attaches a completion port to the job, before any process is in it,
// so the monitor hears about every process that joins.
func (j *Job) watch() error {
	port, err := windows.CreateIoCompletionPort(windows.InvalidHandle, 0, 0, 1)
	if err != nil {
		return err
	}
	assoc := struct {
		key  uintptr
		port windows.Handle
	}{port: port}
	if _, err := windows.SetInformationJobObject(j.job, windows.JobObjectAssociateCompletionPortInformation,
		uintptr(unsafe.Pointer(&assoc)), uint32(unsafe.Sizeof(assoc))); err != nil {
		_ = windows.CloseHandle(port)
		return err
	}
	j.port = port
	j.done = make(chan struct{})
	go j.monitor(port)
	return nil
}

// monitor reads the job's completion messages until the job is closed.
func (j *Job) monitor(port windows.Handle) {
	defer close(j.done)
	for {
		var qty uint32
		var key uintptr
		var ov *windows.Overlapped
		if err := windows.GetQueuedCompletionStatus(port, &qty, &key, &ov, windows.INFINITE); err != nil {
			return
		}
		if qty == jobObjectMsgStop {
			return
		}
		if qty != jobObjectMsgNewProcess {
			continue
		}
		pid := uintptr(unsafe.Pointer(ov))
		if pid == 0 {
			continue
		}
		if program, ok := j.check(uint32(pid)); ok && program != "" {
			j.notify(program)
		}
	}
}

// notify reports a blocked program once per job.
func (j *Job) notify(program string) {
	j.mu.Lock()
	if j.reported[program] {
		j.mu.Unlock()
		return
	}
	if j.reported == nil {
		j.reported = map[string]bool{}
	}
	j.reported[program] = true
	cb := j.onBlocked
	j.mu.Unlock()
	if cb != nil {
		cb(program)
	}
}

// startPoll scans the process tree of root as a fallback for processes the
// completion port cannot see: a packaged app starts its children outside
// the job, so no creation message arrives for them.
func (j *Job) startPoll(root uint32) {
	j.pollStop = make(chan struct{})
	j.pollDone = make(chan struct{})
	go j.poll(root)
}

// poll checks new descendants of root until the job is closed or root has
// exited. Descendants are remembered on every pass for Kill.
func (j *Job) poll(root uint32) {
	defer close(j.pollDone)
	known := map[uint32]bool{}
	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()
	for {
		select {
		case <-j.pollStop:
			return
		case <-ticker.C:
		}
		if !j.scanTree(root, known) {
			return
		}
	}
}

// scanTree checks every process in root's tree that was not checked before
// and returns false once root has exited: its pid may be reused, so the
// scan stops after this last pass. The running descendants found are
// remembered for Kill.
func (j *Job) scanTree(root uint32, known map[uint32]bool) bool {
	children, alive, err := processTable()
	if err != nil {
		return true
	}
	rootAlive := alive[root]
	for pid := range known {
		if !alive[pid] {
			delete(known, pid)
		}
	}
	queue := []uint32{root}
	seen := map[uint32]bool{root: true}
	var descendants []uint32
	for len(queue) > 0 {
		pid := queue[0]
		queue = queue[1:]
		if !known[pid] {
			if program, ok := j.check(pid); ok {
				known[pid] = true
				if program != "" {
					j.notify(program)
				}
			}
		}
		for _, child := range children[pid] {
			if seen[child] {
				continue
			}
			seen[child] = true
			queue = append(queue, child)
			if alive[child] {
				descendants = append(descendants, child)
			}
		}
	}
	j.setDescendants(descendants)
	return rootAlive
}

// processTable reads one snapshot of every process: the children of each
// parent pid and which pids are alive.
func processTable() (children map[uint32][]uint32, alive map[uint32]bool, err error) {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil, nil, err
	}
	defer windows.CloseHandle(snap)
	var entry windows.ProcessEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))
	if err := windows.Process32First(snap, &entry); err != nil {
		return nil, nil, err
	}
	children = make(map[uint32][]uint32)
	alive = make(map[uint32]bool)
	for {
		pid := entry.ProcessID
		alive[pid] = true
		children[entry.ParentProcessID] = append(children[entry.ParentProcessID], pid)
		if err := windows.Process32Next(snap, &entry); err != nil {
			break
		}
	}
	return children, alive, nil
}

// setDescendants replaces the remembered descendants with the latest pass.
func (j *Job) setDescendants(pids []uint32) {
	next := make(map[uint32]bool, len(pids))
	for _, pid := range pids {
		next[pid] = true
	}
	j.descMu.Lock()
	j.desc = next
	j.descMu.Unlock()
}

// pidRunning reports whether pid is a running process.
func pidRunning(pid uint32) bool {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return false
	}
	defer windows.CloseHandle(h)
	var code uint32
	if err := windows.GetExitCodeProcess(h, &code); err != nil {
		return false
	}
	return code == stillActive
}

// terminatePID ends pid and waits briefly for it to exit.
func terminatePID(pid uint32) {
	h, err := windows.OpenProcess(windows.PROCESS_TERMINATE|windows.SYNCHRONIZE, false, pid)
	if err != nil {
		return
	}
	defer windows.CloseHandle(h)
	_ = windows.TerminateProcess(h, 1)
	_, _ = windows.WaitForSingleObject(h, 500)
}

// descendants returns the running processes below root: those in the current
// snapshot's tree plus any the poller saw before their parent exited.
func (j *Job) descendants(root uint32) []uint32 {
	seen := map[uint32]bool{root: true}
	var out []uint32
	add := func(pid uint32) {
		if pid == 0 || seen[pid] {
			return
		}
		seen[pid] = true
		if pidRunning(pid) {
			out = append(out, pid)
		}
	}
	if children, _, err := processTable(); err == nil {
		queue := []uint32{root}
		for len(queue) > 0 {
			pid := queue[0]
			queue = queue[1:]
			for _, child := range children[pid] {
				if seen[child] {
					continue
				}
				queue = append(queue, child)
				add(child)
			}
		}
	}
	if j != nil {
		j.descMu.Lock()
		for pid := range j.desc {
			add(pid)
		}
		j.descMu.Unlock()
	}
	return out
}

// killDescendants terminates every running descendant of root, rescanning
// for a short while so a process started mid-kill is caught too.
func (j *Job) killDescendants(root uint32) {
	deadline := time.Now().Add(2 * time.Second)
	for {
		pids := j.descendants(root)
		if len(pids) == 0 {
			return
		}
		for _, pid := range pids {
			terminatePID(pid)
		}
		if time.Now().After(deadline) {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// check reads the executable path of a process and stops it when the check
// names it as blocked; it returns that name or "". ok is false when the
// process could not be inspected (it may have exited already), so a caller
// polling the tree can try again.
func (j *Job) check(pid uint32) (program string, ok bool) {
	if j.block == nil {
		return "", true
	}
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION|windows.PROCESS_TERMINATE, false, pid)
	if err != nil {
		return "", false
	}
	defer windows.CloseHandle(h)
	buf := make([]uint16, 1024)
	n := uint32(len(buf))
	if err := windows.QueryFullProcessImageName(h, 0, &buf[0], &n); err != nil {
		return "", false
	}
	program = j.block(windows.UTF16ToString(buf[:n]))
	if program == "" {
		return "", true
	}
	j.mu.Lock()
	j.blocked = true
	j.mu.Unlock()
	_ = windows.TerminateProcess(h, 1)
	return program, true
}

// wasBlocked reports whether the runtime check stopped a process of this job.
func (j *Job) wasBlocked() bool {
	if j == nil {
		return false
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.blocked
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
// the handle. Descendants are snapshotted and terminated before the job is
// closed: a packaged shell (the Microsoft Store PowerShell 7, for one)
// starts its children outside the job, and taskkill /T cannot follow a tree
// once its root is gone. taskkill and cmd.Process.Kill stay as fallbacks.
func (j *Job) Kill(cmd *exec.Cmd) {
	root := uint32(0)
	if cmd != nil && cmd.Process != nil {
		root = uint32(cmd.Process.Pid)
	} else if j != nil {
		root = j.root
	}
	if root != 0 {
		j.killDescendants(root)
	}
	if j != nil && j.job != 0 {
		_ = windows.TerminateJobObject(j.job, 1)
		_ = windows.CloseHandle(j.job)
		j.job = 0
	}
	if j != nil {
		j.stopWatch()
	}
	if cmd == nil || cmd.Process == nil {
		return
	}
	tk := exec.Command("taskkill", "/T", "/F", "/PID", strconv.Itoa(cmd.Process.Pid))
	tk.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
	_ = tk.Run()
	_ = cmd.Process.Kill()
	if root != 0 {
		// A process started while the tree was being killed is caught here.
		j.killDescendants(root)
	}
}

// Close stops the process monitor and releases the job handle. With
// kill-on-close any process still in the job (a command's background
// children included) ends with the handle.
func (j *Job) Close() {
	if j == nil {
		return
	}
	j.stopWatch()
	if j.job != 0 {
		_ = windows.CloseHandle(j.job)
		j.job = 0
	}
}

// stopWatch asks the monitor and the poller to end and releases the
// completion port. Calling it twice is harmless.
func (j *Job) stopWatch() {
	if j.port != 0 {
		_ = windows.PostQueuedCompletionStatus(j.port, jobObjectMsgStop, 0, nil)
		if j.done != nil {
			select {
			case <-j.done:
			case <-time.After(2 * time.Second):
			}
		}
		_ = windows.CloseHandle(j.port)
		j.port = 0
	}
	if j.pollStop != nil {
		close(j.pollStop)
		select {
		case <-j.pollDone:
		case <-time.After(2 * time.Second):
		}
		j.pollStop = nil
	}
}
