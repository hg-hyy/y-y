//go:build windows

package procjob

import (
	"os/exec"
	"path/filepath"
	"testing"
)

func TestJobEdgeBranchesDeterministic(t *testing.T) {
	if _, err := StartWith(nil, Options{}); err == nil {
		t.Fatal("StartWith(nil) accepted a nil command")
	}
	missing := exec.Command(filepath.Join(t.TempDir(), "no-such-binary.exe"))
	if _, err := StartWith(missing, Options{}); err == nil {
		t.Fatal("StartWith started a nonexistent executable")
	}

	var nilJob *Job
	if nilJob.wasBlocked() {
		t.Fatal("nil job reported wasBlocked")
	}
	j := &Job{}
	if j.wasBlocked() {
		t.Fatal("fresh job reported wasBlocked")
	}
	j.blocked = true
	if !j.wasBlocked() {
		t.Fatal("job with blocked=true reported false")
	}

	// Use a nonexistent root pid (never children of System Idle pid 0, whose
	// real system children may be inspectable by an elevated runner).
	if got := nilJob.descendants(0xFFFFFFFE); len(got) != 0 {
		t.Fatalf("nil job descendants(dead pid) = %v, want empty", got)
	}
	j.desc = map[uint32]bool{0: true, 0xFFFFFFFE: true}
	got := j.descendants(0xFFFFFFFE)
	if len(got) != 0 {
		t.Fatalf("dead descendant pids returned as running: %v", got)
	}

	if prog, ok := j.check(1234); !ok || prog != "" {
		t.Fatalf("check with nil block = (%q,%v), want (\"\",true)", prog, ok)
	}
	j.block = func(exePath string) string { return exePath }
	if _, ok := j.check(0xFFFFFFFE); ok {
		t.Fatal("check on nonexistent pid reported ok=true")
	}

	if pidRunning(0) || pidRunning(0xFFFFFFFE) {
		t.Fatal("pidRunning reported nonexistent pid as running")
	}
	terminatePID(0xFFFFFFFE) // must be a safe no-op on missing pid
}
