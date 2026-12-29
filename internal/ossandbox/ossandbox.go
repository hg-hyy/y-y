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
// Spec.Hidden names files and folders the child must not read (the person's
// credential stores: ~/.ssh, ~/.aws and the like). On Windows they get a
// mandatory label one step above Low (S-1-16-4097) with NO_READ_UP and
// NO_WRITE_UP: the Low child is refused reads as well as writes, while the
// person's own Medium processes (ssh, git, an editor) keep full access. The
// label is inherited by new files inside those folders, so a key generated
// later is hidden too.
//
// Limits that are deliberate and documented rather than hidden: the token
// does not stop the child from reading files the person can read unless the
// file sits under a hidden folder, it does not stop network access (the
// shell layer offers only a proxy-based soft block, see tools.ShellRun), and
// objects that are already labeled Low (for example the LocalLow folder)
// stay writable, because the kernel cannot tell yy's Low child from any
// other Low process. On Linux the same package uses Landlock to restrict
// writes (Spec.Hidden is not enforced there).
// Probe runs a real child before the first command and fails closed: when
// the token, the label or the shell cannot be made to work, commands are
// refused instead of quietly running without the sandbox.
package ossandbox

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
)

// Spec is what one sandboxed command may change and what it must not read.
type Spec struct {
	// Writable lists the folders the child may create, change and delete
	// files in. Everything else stays readable but read-only.
	Writable []string
	// Hidden lists files and folders the child must not read (for example
	// the person's ~/.ssh and ~/.aws). They stay readable for the person's
	// own processes.
	Hidden []string
}

// hiddenPaths are the credential stores under the home folder that a
// sandboxed command has no reason to read. Only the ones that exist are
// passed to the sandbox.
var hiddenPaths = []string{
	".ssh",
	".aws",
	".gnupg",
	".kube",
	".azure",
	".docker",
	".netrc",
	".git-credentials",
	filepath.Join(".config", "gh"),
	filepath.Join(".config", "gcloud"),
	filepath.Join(".yy", "auth.json"),
}

// DefaultHidden returns the existing credential stores under the person's
// home folder. A folder that does not exist is skipped, so a machine without
// ~/.aws does not make the sandbox fail.
func DefaultHidden() []string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return nil
	}
	var out []string
	for _, rel := range hiddenPaths {
		path := filepath.Join(home, rel)
		if _, err := os.Lstat(path); err == nil {
			out = append(out, path)
		}
	}
	return out
}

// ErrNotSupported is returned by Probe and Prepare on platforms that have no
// OS-level sandbox yet.
var ErrNotSupported = errors.New("the OS sandbox is not available on this system")

// ErrNoWritable is returned when a spec names no writable folder.
var ErrNoWritable = errors.New("the sandbox has no writable folder")

// ErrProtectedWritable is returned when a writable folder is a volume root,
// contains the person's home folder or yy's own folders, or holds yy's own
// program. The Low label is inherited by everything inside a folder, so such
// a folder would turn the whole profile (yy's config, audit log, keys and
// rules included) into data any Low-integrity process may change, and would
// make the next launch of yy (a program whose file is labeled Low) run at low
// integrity; on Linux the same folder would be opened to writes by the
// Landlock allow-list. A project folder and the default workspace are
// descendants of those folders, not ancestors, so they are not refused.
var ErrProtectedWritable = errors.New("the sandbox writable folder is protected")

// protectedRoots lists folders that must never sit inside a writable folder:
// the person's home folder, yy's settings folder (~/.yy) and yy's state
// folder (%LOCALAPPDATA%\yy). Each is listed under every spelling the
// platform knows (its cleaned path and the real path a link or short 8.3
// name leads to), so a writable folder spelled the other way is still
// recognised as one of them.
func protectedRoots() []string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return nil
	}
	roots := []string{home, filepath.Join(home, ".yy")}
	if local := os.Getenv("LOCALAPPDATA"); local != "" {
		roots = append(roots, filepath.Join(local, "yy"))
	}
	out := make([]string, 0, len(roots)*2)
	for _, root := range roots {
		out = append(out, rootSpellings(root)...)
	}
	return out
}

// rootSpellings returns the spellings of path that the writable-folder check
// compares against: the cleaned path, the real path a link or short 8.3 name
// leads to, and those real paths reattached to each missing tail component.
// A project folder that does not exist yet still matches a home spelled the
// other way.
func rootSpellings(path string) []string {
	clean := filepath.Clean(path)
	out := append([]string{}, writableSpellings(path)...)
	tail := []string{}
	for cur := clean; ; {
		parent := filepath.Dir(cur)
		if parent == cur {
			break
		}
		tail = append(tail, filepath.Base(cur))
		cur = parent
		for _, real := range writableSpellings(cur)[1:] {
			p := real
			for i := len(tail) - 1; i >= 0; i-- {
				p = filepath.Join(p, tail[i])
			}
			dup := false
			for _, have := range out {
				if have == p {
					dup = true
					break
				}
			}
			if !dup {
				out = append(out, p)
			}
		}
	}
	return out
}

// checkWritable refuses a writable folder that is a volume root, holds yy's
// own program or contains a protected folder. Links are followed, so a
// junction or symlink pointing at the home folder is refused too.
func checkWritable(dirs []string) error {
	roots := protectedRoots()
	own := ownProgramDirs()
	for _, dir := range dirs {
		for _, c := range rootSpellings(dir) {
			if c == filepath.Dir(c) {
				return fmt.Errorf("%w: %s is a volume root; open a project folder instead", ErrProtectedWritable, c)
			}
			for _, exeDir := range own {
				if within(c, exeDir) {
					return fmt.Errorf("%w: %s holds yy's own program folder (%s): labeling it Low would make the next launch of yy run at low integrity and every build beside it Low. Run yy from a folder outside the project, or build to a separate output folder",
						ErrProtectedWritable, c, exeDir)
				}
			}
			for _, root := range roots {
				if within(c, root) {
					return fmt.Errorf("%w: %s contains %s; open a project folder instead", ErrProtectedWritable, c, root)
				}
			}
		}
	}
	return nil
}

// cleaned returns the absolute writable folders, sorted and without
// duplicates or empty entries.
func (s Spec) cleaned() []string {
	return cleanPaths(s.Writable)
}

// cleanedHidden returns the absolute hidden paths, sorted and without
// duplicates or empty entries.
func (s Spec) cleanedHidden() []string {
	return cleanPaths(s.Hidden)
}

// cleanPaths makes paths absolute, removes duplicates and sorts them.
func cleanPaths(list []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, dir := range list {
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

// key identifies the sandbox spec for the probe cache.
func (s Spec) key() string {
	dirs := s.cleaned()
	if len(dirs) == 0 {
		return ""
	}
	key := strings.Join(dirs, "\x00")
	if hidden := s.cleanedHidden(); len(hidden) > 0 {
		key += "\x01" + strings.Join(hidden, "\x00")
	}
	return key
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

// sharedOutsideDir picks a folder the parent can write in but the sandbox
// cannot: the person's home folder, which must not sit inside a writable
// folder.
func sharedOutsideDir(dirs []string) (string, error) {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return "", errors.New("no home folder to probe outside the writable folders")
	}
	home = filepath.Clean(home)
	for _, dir := range dirs {
		if within(dir, home) {
			return "", fmt.Errorf("the home folder %s is inside writable folder %s", home, dir)
		}
	}
	return home, nil
}

// within reports whether path is root or lies under it.
func within(root, path string) bool {
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return false
	}
	if rel == "." {
		return true
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}
