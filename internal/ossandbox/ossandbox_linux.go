//go:build linux

package ossandbox

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/unix"
)

const (
	// envExec marks a re-executed helper process: the yy binary (or a test
	// binary) starts itself with this variable, applies Landlock to itself
	// and then replaces itself with the real command. Landlock can only be
	// applied to the calling process, so the restriction has to happen in
	// the child between start and exec.
	envExec = "YY_OS_SANDBOX_EXEC"
	// envSpec carries the JSON-encoded Spec to the helper.
	envSpec = "YY_OS_SANDBOX_SPEC"
	// helperArg is the first argument the helper sees; it keeps an
	// unrelated program that happens to inherit the variable from acting as
	// the helper.
	helperArg = "yy-sandbox-exec"
	// createRulesetVersion asks the kernel for the supported Landlock ABI
	// version instead of creating a ruleset.
	createRulesetVersion = 1 << 0
	// rulePathBeneath is LANDLOCK_RULE_PATH_BENEATH.
	rulePathBeneath = 0x1
	// prSetNoNewPrivs is PR_SET_NO_NEW_PRIVS, required before restricting.
	prSetNoNewPrivs = 38
)

// Landlock filesystem access rights (stable kernel ABI values).
const (
	accessFSExecute    = 1 << 0
	accessFSWriteFile  = 1 << 1
	accessFSReadFile   = 1 << 2
	accessFSReadDir    = 1 << 3
	accessFSRemoveDir  = 1 << 4
	accessFSRemoveFile = 1 << 5
	accessFSMakeChar   = 1 << 6
	accessFSMakeDir    = 1 << 7
	accessFSMakeReg    = 1 << 8
	accessFSMakeSock   = 1 << 9
	accessFSMakeFifo   = 1 << 10
	accessFSMakeBlock  = 1 << 11
	accessFSMakeSym    = 1 << 12
	accessFSRefer      = 1 << 13
	accessFSTruncate   = 1 << 14
)

func init() {
	if os.Getenv(envExec) != "1" || len(os.Args) < 3 || os.Args[1] != helperArg {
		return
	}
	if err := runHelper(os.Args[2:]); err != nil {
		fmt.Fprintln(os.Stderr, "yy OS sandbox:", err)
		os.Exit(125)
	}
}

// runHelper applies Landlock to itself and replaces itself with the command
// it was given. It never returns when the exec succeeds.
func runHelper(args []string) error {
	var spec Spec
	if err := json.Unmarshal([]byte(os.Getenv(envSpec)), &spec); err != nil {
		return fmt.Errorf("bad sandbox spec: %w", err)
	}
	env := make([]string, 0, len(os.Environ()))
	for _, kv := range os.Environ() {
		if strings.HasPrefix(kv, envExec+"=") || strings.HasPrefix(kv, envSpec+"=") {
			continue
		}
		env = append(env, kv)
	}
	if err := applyLandlock(spec); err != nil {
		return err
	}
	if err := unix.Exec(args[0], args, env); err != nil {
		return fmt.Errorf("could not run %s: %w", args[0], err)
	}
	return nil
}

// landlockABI returns the Landlock ABI version the running kernel supports,
// or 0 when the kernel has no Landlock (older than 5.13) or it is disabled.
func landlockABI() int {
	r, _, errno := unix.Syscall(unix.SYS_LANDLOCK_CREATE_RULESET, 0, 0, createRulesetVersion)
	if errno != 0 {
		return 0
	}
	return int(r)
}

// Supported reports whether the kernel supports Landlock, which is what the
// Linux sandbox is built on. When it does not, callers keep the old
// behaviour (commands run without the sandbox) instead of failing closed on
// every command.
func Supported() bool { return landlockABI() >= 1 }

// writableSpellings returns the cleaned folder and, when it is a symlink, the
// real folder it leads to.
func writableSpellings(dir string) []string {
	clean := filepath.Clean(dir)
	out := []string{clean}
	if real, err := filepath.EvalSymlinks(clean); err == nil && real != "" {
		if real = filepath.Clean(real); real != clean {
			out = append(out, real)
		}
	}
	return out
}

// Prepare makes cmd start through the helper, which applies Landlock (the
// child may write only inside spec.Writable) and then execs the real
// command. Spec.Hidden is not enforced on Linux: Landlock is an allow-list
// and cannot subtract a folder from a readable tree without also hiding the
// rest of the home folder.
func Prepare(cmd *exec.Cmd, spec Spec) (func(), error) {
	if cmd == nil {
		return nil, errors.New("no command to sandbox")
	}
	dirs := spec.cleaned()
	if len(dirs) == 0 {
		return nil, ErrNoWritable
	}
	if err := checkWritable(dirs); err != nil {
		return nil, err
	}
	for _, dir := range dirs {
		info, err := os.Stat(dir)
		if err != nil {
			return nil, fmt.Errorf("could not make %s writable for the sandbox: %w", dir, err)
		}
		if !info.IsDir() {
			return nil, fmt.Errorf("%s is not a folder", dir)
		}
	}
	exe, err := os.Executable()
	if err != nil {
		return nil, fmt.Errorf("could not find yy's executable: %w", err)
	}
	payload, err := json.Marshal(spec)
	if err != nil {
		return nil, err
	}
	if cmd.Env == nil {
		cmd.Env = os.Environ()
	}
	args := make([]string, 0, len(cmd.Args)+2)
	args = append(args, exe, helperArg, cmd.Path)
	if len(cmd.Args) > 1 {
		args = append(args, cmd.Args[1:]...)
	}
	cmd.Path = exe
	cmd.Args = args
	cmd.Env = append(cmd.Env, envExec+"=1", envSpec+"="+string(payload))
	return func() {}, nil
}

// applyLandlock restricts the calling process (and everything it starts) so
// that filesystem writes are allowed only inside spec.Writable. Reads are
// not restricted, matching the Windows backend.
func applyLandlock(spec Spec) error {
	abi := landlockABI()
	if abi < 1 {
		return errors.New("the kernel has no Landlock support")
	}
	handled := uint64(accessFSWriteFile | accessFSRemoveDir | accessFSRemoveFile | accessFSMakeChar |
		accessFSMakeDir | accessFSMakeReg | accessFSMakeSock | accessFSMakeFifo | accessFSMakeBlock | accessFSMakeSym)
	if abi >= 2 {
		handled |= accessFSRefer
	}
	if abi >= 3 {
		handled |= accessFSTruncate
	}
	attr := unix.LandlockRulesetAttr{Handled_access_fs: handled}
	fd, _, errno := unix.Syscall(unix.SYS_LANDLOCK_CREATE_RULESET, uintptr(unsafe.Pointer(&attr)), unsafe.Sizeof(attr), 0)
	if errno != 0 {
		return fmt.Errorf("landlock_create_ruleset: %w", errno)
	}
	ruleset := int(fd)
	defer unix.Close(ruleset)
	for _, dir := range spec.cleaned() {
		if err := allowDir(ruleset, dir, handled); err != nil {
			return err
		}
	}
	if err := unix.Prctl(prSetNoNewPrivs, 1, 0, 0, 0); err != nil {
		return fmt.Errorf("prctl(PR_SET_NO_NEW_PRIVS): %w", err)
	}
	if _, _, errno := unix.Syscall(unix.SYS_LANDLOCK_RESTRICT_SELF, fd, 0, 0); errno != 0 {
		return fmt.Errorf("landlock_restrict_self: %w", errno)
	}
	return nil
}

// allowDir adds a path-beneath rule granting every handled write right
// inside dir.
func allowDir(ruleset int, dir string, allowed uint64) error {
	fd, err := unix.Open(dir, unix.O_PATH|unix.O_CLOEXEC, 0)
	if err != nil {
		return fmt.Errorf("open %s: %w", dir, err)
	}
	defer unix.Close(fd)
	rule := unix.LandlockPathBeneathAttr{Allowed_access: allowed, Parent_fd: int32(fd)}
	_, _, errno := unix.Syscall6(unix.SYS_LANDLOCK_ADD_RULE, uintptr(ruleset), rulePathBeneath, uintptr(unsafe.Pointer(&rule)), 0, 0, 0)
	if errno != 0 {
		return fmt.Errorf("landlock_add_rule %s: %w", dir, errno)
	}
	return nil
}

// ownProgramDirs returns nothing on Linux: Landlock opens folders to writes
// without relabeling them, so the folder holding yy is not special here.
func ownProgramDirs() []string { return nil }

// Probe runs a sentinel shell through Prepare and checks the promises the
// sandbox makes: the child runs, it can write inside spec.Writable, it
// cannot create or change a file outside it, and it can still read outside
// it.
func Probe(spec Spec) error {
	dirs := spec.cleaned()
	if len(dirs) == 0 {
		return ErrNoWritable
	}
	for _, dir := range dirs {
		info, err := os.Stat(dir)
		if err != nil {
			return fmt.Errorf("sandbox probe: writable folder %s: %w", dir, err)
		}
		if !info.IsDir() {
			return fmt.Errorf("sandbox probe: %s is not a folder", dir)
		}
	}
	outside, err := sharedOutsideDir(dirs)
	if err != nil {
		return fmt.Errorf("sandbox probe: %w", err)
	}
	probeDir, err := os.MkdirTemp("", "yy-sandbox-probe-")
	if err != nil {
		return fmt.Errorf("sandbox probe: %w", err)
	}
	defer os.RemoveAll(probeDir)

	const sentinel = "yy-sandbox-probe-sentinel"
	tag := fmt.Sprintf("%d-%d", os.Getpid(), time.Now().UnixNano())
	readPath := filepath.Join(outside, "yy-probe-read-"+tag+".txt")
	writePath := filepath.Join(outside, "yy-probe-write-"+tag+".txt")
	insidePath := filepath.Join(dirs[0], "yy-probe-write-"+tag+".txt")
	if err := os.WriteFile(readPath, []byte(sentinel+"\n"), 0o600); err != nil {
		return fmt.Errorf("sandbox probe: %w", err)
	}
	defer os.Remove(readPath)
	defer os.Remove(writePath)
	defer os.Remove(insidePath)

	script := "echo child-ok\n" +
		"echo probe > " + shellQuote(insidePath) + "\n" +
		"echo probe > " + shellQuote(writePath) + " 2>/dev/null\n" +
		"echo probe > " + shellQuote(readPath) + " 2>/dev/null\n" +
		"cat " + shellQuote(readPath) + "\n"
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "/bin/sh", "-c", script)
	release, err := Prepare(cmd, spec)
	if err != nil {
		return fmt.Errorf("sandbox probe: %w", err)
	}
	out, runErr := cmd.CombinedOutput()
	release()
	text := string(out)
	if !strings.Contains(text, "child-ok") {
		return fmt.Errorf("sandbox probe: the child did not run: %v (%s)", runErr, strings.TrimSpace(text))
	}
	if data, err := os.ReadFile(insidePath); err != nil || !strings.Contains(string(data), "probe") {
		return fmt.Errorf("sandbox probe: the child could not write inside %s", dirs[0])
	}
	if _, err := os.Stat(writePath); err == nil {
		return errors.New("sandbox probe: the child created a file outside the writable folders, so the sandbox is not in force")
	}
	data, err := os.ReadFile(readPath)
	if err != nil || strings.TrimSpace(string(data)) != sentinel {
		return errors.New("sandbox probe: the child changed a file outside the writable folders, so the sandbox is not in force")
	}
	if !strings.Contains(text, sentinel) {
		return errors.New("sandbox probe: the child could not read outside the writable folders")
	}
	return nil
}

// shellQuote quotes one argument for /bin/sh.
func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
