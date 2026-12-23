//go:build windows

package procjob

import (
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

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
