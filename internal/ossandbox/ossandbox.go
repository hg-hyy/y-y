// Package ossandbox runs a child process behind the operating system's own
// access checks, so a shell command yy starts cannot change files outside
// the folders it was given, whatever the command does (a script, a build
// tool, or a program that writes through the Windows API directly).
//
// On Windows the child gets a token made from yy's own with
// CreateRestrictedToken and then lowered to Low integrity:
//
//   - every privilege except SeChangeNotifyPrivilege is removed, so the
//     command cannot take ownership, back up files or load a driver;
//   - the Administrators group is disabled for allow checks (deny-only), so
//     an elevated yy still runs commands as an ordinary user;
//   - the integrity level is Low, and mandatory integrity control makes the
//     kernel refuse every write, rename and delete on objects labeled Medium
//     (the default for the person's files and folders), whatever API the
//     command calls. Reads keep the person's normal access, so programs
//     still load and files outside the writable folders stay readable.
//
// Prepare puts a Low mandatory label (inherited by new files and by the
// files and folders already there) on each folder in Spec.Writable, so the
// kernel lets the Low child write there. The label is inert for ordinary
// programs: it only stops processes below Medium, and Medium programs keep
// full access.
//
// Three limits are deliberate and documented rather than hidden: the token
// does not stop the child from reading files the person can read (yy's path
// rules cover the model's file tools, not what a shell script reads), it
// does not stop network access (that needs a firewall or filter driver),
// and objects that are already labeled Low (for example the LocalLow
// folder) stay writable, because the kernel cannot tell yy's Low child from
// any other Low process.
// Probe runs a real child before the first command and fails closed: when
// the token, the label or the shell cannot be made to work, commands are
// refused instead of quietly running without the sandbox.
package ossandbox

import (
	"errors"
	"path/filepath"
	"sort"
	"strings"
	"sync"
)

// Spec is what one sandboxed command may change.
type Spec struct {
	// Writable lists the folders the child may create, change and delete
	// files in. Everything else stays readable but read-only.
	Writable []string
}

// ErrNotSupported is returned by Probe and Prepare on platforms that have no
// OS-level sandbox yet.
var ErrNotSupported = errors.New("the OS sandbox is not available on this system")

// ErrNoWritable is returned when a spec names no writable folder.
var ErrNoWritable = errors.New("the sandbox has no writable folder")

// cleaned returns the absolute writable folders, sorted and without
// duplicates or empty entries.
func (s Spec) cleaned() []string {
	seen := map[string]bool{}
	var out []string
	for _, dir := range s.Writable {
		dir = strings.TrimSpace(dir)
		if dir == "" {
			continue
		}
		abs, err := filepath.Abs(dir)
		if err != nil {
			abs = filepath.Clean(dir)
		}
		abs = filepath.Clean(abs)
		key := abs
		if isWindowsPath(abs) {
			key = strings.ToLower(abs)
		}
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, abs)
	}
	sort.Strings(out)
	return out
}

// key identifies the writable set for the probe cache.
func (s Spec) key() string {
	dirs := s.cleaned()
	if len(dirs) == 0 {
		return ""
	}
	return strings.Join(dirs, "\x00")
}

// isWindowsPath reports whether path is a Windows path (a drive letter or a
// UNC path), so the same spelling in two cases is one folder.
func isWindowsPath(path string) bool {
	if len(path) >= 2 && path[1] == ':' && ((path[0] >= 'a' && path[0] <= 'z') || (path[0] >= 'A' && path[0] <= 'Z')) {
		return true
	}
	return strings.HasPrefix(path, `\\`)
}

var (
	checkMu      sync.Mutex
	checkResults = map[string]error{}
)

// Check runs Probe for spec and caches the answer per writable set. A probe
// that passed is remembered so each command does not pay for it again; a
// probe that failed is remembered too, so every later command fails closed
// instead of retrying a broken sandbox.
func Check(spec Spec) error {
	key := spec.key()
	if key == "" {
		return ErrNoWritable
	}
	checkMu.Lock()
	if err, ok := checkResults[key]; ok {
		checkMu.Unlock()
		return err
	}
	checkMu.Unlock()
	err := Probe(spec)
	checkMu.Lock()
	checkResults[key] = err
	checkMu.Unlock()
	return err
}

// ResetProbe forgets every cached probe result.
func ResetProbe() {
	checkMu.Lock()
	checkResults = map[string]error{}
	checkMu.Unlock()
}
