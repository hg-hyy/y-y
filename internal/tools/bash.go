// The shell tool: runs one command in the workspace folder with the user's
// shell (PowerShell on Windows, bash elsewhere) and returns its combined
// output with the exit code. Output is decoded as UTF-8 with a GB18030
// fallback, capped in the middle, and a command that runs too long is stopped
// together with its child processes.
package tools

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"golang.org/x/text/encoding/simplifiedchinese"

	"yy/internal/ossandbox"
	"yy/internal/procjob"
)

const (
	// DefaultTimeout is how long a command may run when timeout_s is not set.
	DefaultTimeout = 120 * time.Second
	// DefaultOutputMaxChars is how much output the model sees before the
	// middle is dropped.
	DefaultOutputMaxChars = 20000
	// MaxTimeout caps timeout_s so a typo cannot hold a turn forever.
	MaxTimeout = 30 * time.Minute
)

// TimeoutFromSeconds turns a call's timeout_s into a duration bounded by
// MaxTimeout. The upper bound is compared as an integer before the
// multiplication, so a huge value cannot overflow time.Duration into a
// negative or tiny timeout.
func TimeoutFromSeconds(seconds int) time.Duration {
	if seconds <= 0 {
		return DefaultTimeout
	}
	if int64(seconds) > int64(MaxTimeout/time.Second) {
		return MaxTimeout
	}
	return time.Duration(seconds) * time.Second
}

// psUTF8Prefix makes PowerShell 7 and Windows PowerShell 5.1 write UTF-8 for
// Write-Output, native commands and errors alike; without it the console
// code page (GBK on a Chinese Windows) is used.
const psUTF8Prefix = "$OutputEncoding = [Console]::OutputEncoding = [Text.UTF8Encoding]::new($false); "

type shellKind int

const (
	shellPowerShell shellKind = iota
	shellGitBash
	shellPosix
)

// Shell is the interpreter a bash tool call runs in.
type Shell struct {
	// Name is the interpreter as shown to the user: pwsh, powershell.exe, bash.
	Name string
	// Path is the resolved executable.
	Path string
	kind shellKind
}

// FindShell picks the shell. prefer may be "", "auto", "pwsh", "powershell",
// "bash" or "git-bash"; empty means pwsh, then Windows PowerShell, then bash.
func FindShell(prefer string) (Shell, error) {
	switch strings.ToLower(strings.TrimSpace(prefer)) {
	case "pwsh":
		return lookShell("pwsh")
	case "powershell", "powershell.exe":
		return lookShell("powershell.exe")
	case "bash", "git-bash", "gitbash":
		return lookShell("bash")
	}
	if runtime.GOOS == "windows" {
		for _, name := range []string{"pwsh", "powershell.exe", "bash"} {
			if s, err := lookShell(name); err == nil {
				return s, nil
			}
		}
		return Shell{}, errors.New("no shell found: install PowerShell 7 (pwsh), or use Windows PowerShell or Git Bash")
	}
	return lookShell("bash")
}

func lookShell(name string) (Shell, error) {
	switch name {
	case "pwsh":
		path, err := exec.LookPath("pwsh")
		if err != nil {
			path, err = lookPwshKnown()
		}
		if err != nil {
			return Shell{}, fmt.Errorf("pwsh is not installed or not on PATH: %w", err)
		}
		return Shell{Name: "pwsh", Path: path, kind: shellPowerShell}, nil
	case "powershell.exe":
		path, err := exec.LookPath("powershell.exe")
		if err != nil {
			path, err = exec.LookPath("powershell")
		}
		if err != nil {
			return Shell{}, fmt.Errorf("Windows PowerShell is not on PATH: %w", err)
		}
		return Shell{Name: "powershell.exe", Path: path, kind: shellPowerShell}, nil
	case "bash":
		path, err := exec.LookPath("bash")
		if err != nil {
			return Shell{}, fmt.Errorf("bash is not on PATH: %w", err)
		}
		kind := shellPosix
		if runtime.GOOS == "windows" {
			kind = shellGitBash
		}
		return Shell{Name: "bash", Path: path, kind: kind}, nil
	}
	return Shell{}, fmt.Errorf("unknown shell %q", name)
}

// lookPwshKnown looks for PowerShell 7 in the folders it installs into by
// default when it is not on this process's PATH: the Store's per-user app
// alias folder (in the user PATH, which a program started without that
// environment does not see) and the per-machine MSI folder.
func lookPwshKnown() (string, error) {
	var dirs []string
	if d := os.Getenv("LOCALAPPDATA"); d != "" {
		dirs = append(dirs, filepath.Join(d, "Microsoft", "WindowsApps"))
	}
	if d := os.Getenv("ProgramFiles"); d != "" {
		dirs = append(dirs, filepath.Join(d, "PowerShell", "7"))
	}
	for _, d := range dirs {
		p := filepath.Join(d, "pwsh.exe")
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p, nil
		}
	}
	return "", errors.New("no default pwsh install folder holds pwsh.exe")
}

// args is the argument list that runs command in this shell.
func (s Shell) args(command string) []string {
	switch s.kind {
	case shellPowerShell:
		return []string{"-NoProfile", "-NonInteractive", "-Command", psUTF8Prefix + command}
	case shellGitBash:
		// No profile: Git Bash's /etc/profile prints an msystem warning that
		// would otherwise land in every result's stderr.
		return []string{"--noprofile", "--norc", "-c", command}
	default:
		return []string{"-lc", command}
	}
}

// Label is how the shell reads in the environment block of the context: the
// interpreter, and how a command reaches it.
func (s Shell) Label() string {
	switch s.kind {
	case shellPowerShell:
		return s.Name + " (commands run in " + s.Name + " -NoProfile -NonInteractive -Command)"
	case shellGitBash:
		return s.Name + " (commands run in " + s.Name + " --noprofile --norc -c)"
	default:
		return s.Name + " (commands run in " + s.Name + " -lc)"
	}
}

// ShellRun is one shell call.
type ShellRun struct {
	// Command is the script or command line to run.
	Command string
	// Dir is the working folder; empty means the current one.
	Dir string
	// Timeout bounds the run; zero means DefaultTimeout.
	Timeout time.Duration
	// MaxChars bounds the returned text; zero means DefaultOutputMaxChars.
	MaxChars int
	// Env adds "KEY=value" entries to the process's environment.
	Env []string
	// BlockProgram, when set, checks every process the command starts by
	// its executable path; a non-empty return value names a blocked program
	// and stops that process (the runtime program blacklist check).
	BlockProgram func(exePath string) string
	// Sandbox, when true, runs the command behind the OS-level sandbox (see
	// internal/ossandbox): Dir and a fresh per-command temp folder are the
	// only writable places, and the credential folders in the home directory
	// (~/.ssh, ~/.aws, ...) are hidden from the command. The sandbox is
	// probed first and the command is refused when it cannot be enforced
	// (fail closed).
	Sandbox bool
	// BlockNetwork, when set together with Sandbox, points the command's
	// proxy variables (HTTP_PROXY, HTTPS_PROXY, ALL_PROXY and the lowercase
	// spellings) at a dead loopback port so proxy-aware clients fail at
	// once. It is a soft block for the shell layer: the OS sandbox itself
	// does not stop sockets, so a program that ignores the proxy variables
	// can still reach the network.
	BlockNetwork bool
}

// ShellResult is one finished command's separate streams and status.
type ShellResult struct {
	Stdout   string
	Stderr   string
	Code     int
	TimedOut bool
	// Blocked names the programs the runtime check stopped while the
	// command ran, without repeats.
	Blocked []string
}

// Exec runs the command and returns its streams and exit code separately. A
// non-zero exit or a timeout is a normal result, not an error; the error is
// only for a shell that could not be started or a cancelled context.
func (s Shell) Exec(ctx context.Context, run ShellRun) (ShellResult, error) {
	if strings.TrimSpace(run.Command) == "" {
		return ShellResult{}, errors.New("the command is empty")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	timeout := run.Timeout
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	if timeout > MaxTimeout {
		timeout = MaxTimeout
	}
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	cmd := exec.Command(s.Path, s.args(run.Command)...)
	if run.Dir != "" {
		cmd.Dir = run.Dir
	}
	cmd.Env = append(ScrubEnv(os.Environ()), "PYTHONIOENCODING=utf-8", "PYTHONUTF8=1")
	cmd.Env = append(cmd.Env, run.Env...)
	var release func()
	if run.Sandbox {
		spec, tmp, err := sandboxSpec(run.Dir)
		if err != nil {
			return ShellResult{}, err
		}
		defer os.RemoveAll(tmp)
		if err := ossandbox.Check(spec); err != nil {
			return ShellResult{}, fmt.Errorf("the OS sandbox is not in force, so the command was refused: %v", err)
		}
		rel, err := ossandbox.Prepare(cmd, spec)
		if err != nil {
			return ShellResult{}, fmt.Errorf("could not run %s under the OS sandbox: %v", s.Name, err)
		}
		release = rel
		defer func() {
			if release != nil {
				release()
			}
		}()
		// Tools that use the temp folder (build caches, here-docs, editor
		// scratch files) get the one folder the sandbox made writable.
		cmd.Env = append(cmd.Env, "TMP="+tmp, "TEMP="+tmp, "TMPDIR="+tmp)
		if run.BlockNetwork {
			cmd.Env = append(cmd.Env, blockNetworkEnv()...)
		}
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	// A child that outlives the shell and holds its pipes must not hang Wait.
	cmd.WaitDelay = 2 * time.Second
	var blocked []string
	var blockedMu sync.Mutex
	opt := procjob.Options{Block: run.BlockProgram}
	if run.BlockProgram != nil {
		opt.Blocked = func(program string) {
			blockedMu.Lock()
			blocked = appendBlocked(blocked, program)
			blockedMu.Unlock()
		}
	}
	job, err := procjob.StartWith(cmd, opt)
	if err != nil {
		return ShellResult{}, fmt.Errorf("could not start %s: %v", s.Name, err)
	}
	defer job.Close()
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()

	var waitErr error
	timedOut := false
	select {
	case waitErr = <-done:
	case <-runCtx.Done():
		if ctx.Err() != nil {
			// The user cancelled the turn: stop the command quietly.
			job.Kill(cmd)
			select {
			case <-done:
			case <-time.After(5 * time.Second):
			}
			return ShellResult{}, ctx.Err()
		}
		timedOut = true
		job.Kill(cmd)
		select {
		case waitErr = <-done:
		case <-time.After(5 * time.Second):
			_ = cmd.Process.Kill()
		}
	}

	// Stop the job and its process monitor before reading the blocked list,
	// so no callback is still running.
	job.Close()
	blockedMu.Lock()
	stopped := blocked
	blockedMu.Unlock()

	code := 0
	if waitErr != nil {
		var exitErr *exec.ExitError
		if errors.As(waitErr, &exitErr) {
			code = exitErr.ExitCode()
		} else if !timedOut {
			return ShellResult{}, fmt.Errorf("could not run %s: %v", s.Name, waitErr)
		}
	}
	res := ShellResult{
		Stdout:   decodeOutput(stdout.Bytes()),
		Stderr:   decodeOutput(stderr.Bytes()),
		Code:     code,
		TimedOut: timedOut,
		Blocked:  stopped,
	}
	if run.Sandbox && s.kind == shellGitBash && gitBashSandboxConflict(res) {
		return ShellResult{}, errors.New("Git Bash could not start under the OS sandbox: another Git Bash or MSYS2 program is open in this Windows session, and its shared memory namespace blocks the sandboxed copy. Close those windows, use PowerShell, or turn the OS sandbox off")
	}
	return res, nil
}

// appendBlocked adds a program name to the blocked list once.
func appendBlocked(list []string, program string) []string {
	for _, p := range list {
		if p == program {
			return list
		}
	}
	return append(list, program)
}

// deadProxy is where the sandboxed command's proxy variables point when the
// shell network is blocked: nothing listens on 127.0.0.1:1, so an HTTP client
// that honours the variables fails at once instead of reaching the network.
const deadProxy = "http://127.0.0.1:1"

// blockNetworkEnv overrides every proxy variable (including an inherited
// NO_PROXY that would otherwise punch holes) with the dead loopback address.
func blockNetworkEnv() []string {
	return []string{
		"HTTP_PROXY=" + deadProxy,
		"HTTPS_PROXY=" + deadProxy,
		"ALL_PROXY=" + deadProxy,
		"http_proxy=" + deadProxy,
		"https_proxy=" + deadProxy,
		"all_proxy=" + deadProxy,
		"NO_PROXY=",
		"no_proxy=",
	}
}

// sandboxSpec builds the spec for one sandboxed command: the command's
// folder and the process-wide sandbox temp root (stable, so the probe result
// is cached), plus a fresh per-command temp folder that inherits the root's
// Low label and is removed when the command ends. The credential folders in
// the home directory are hidden from the command.
func sandboxSpec(dir string) (ossandbox.Spec, string, error) {
	if dir == "" {
		wd, err := os.Getwd()
		if err != nil {
			return ossandbox.Spec{}, "", fmt.Errorf("could not find the command's folder: %w", err)
		}
		dir = wd
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return ossandbox.Spec{}, "", fmt.Errorf("could not find the command's folder: %w", err)
	}
	root, err := sandboxTempRoot()
	if err != nil {
		return ossandbox.Spec{}, "", fmt.Errorf("could not make the sandbox temp folder: %w", err)
	}
	tmp, err := os.MkdirTemp(root, "cmd-")
	if err != nil {
		return ossandbox.Spec{}, "", fmt.Errorf("could not make the command's temp folder: %w", err)
	}
	return ossandbox.Spec{Writable: []string{abs, root}, Hidden: ossandbox.DefaultHidden()}, tmp, nil
}

var (
	sandboxTmpOnce sync.Once
	sandboxTmpDir  string
	sandboxTmpErr  error
)

// sandboxTempRoot is the one temp folder the sandbox makes writable for the
// life of the process; per-command folders are made inside it.
func sandboxTempRoot() (string, error) {
	sandboxTmpOnce.Do(func() {
		sandboxTmpDir, sandboxTmpErr = os.MkdirTemp("", "yy-sandbox-")
	})
	return sandboxTmpDir, sandboxTmpErr
}

// Run executes the command and returns the text the model sees: a status
// line, the combined output, and stderr marked. A non-zero exit is a normal
// result, not an error. A command that times out is stopped with its child
// processes and reported as a timeout; the error is only for a shell that
// could not be started.
func (s Shell) Run(ctx context.Context, run ShellRun) (string, error) {
	if strings.TrimSpace(run.Command) == "" {
		return "", errors.New("the command is empty")
	}
	res, err := s.Exec(ctx, run)
	if err != nil {
		return "", err
	}
	timeout := run.Timeout
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	if timeout > MaxTimeout {
		timeout = MaxTimeout
	}
	return FormatShellResult(res, timeout, run.MaxChars), nil
}

// ShellOutput is the full text the model would see for a finished shell
// call without the length cap: a status line, the output and stderr marked.
func ShellOutput(res ShellResult, timeout time.Duration) string {
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	var b strings.Builder
	if res.TimedOut {
		fmt.Fprintf(&b, "[timeout] the command did not finish within %s and was stopped together with its child processes\n", timeout)
	} else {
		fmt.Fprintf(&b, "[exit %d]\n", res.Code)
	}
	if len(res.Blocked) > 0 {
		fmt.Fprintf(&b, "[blocked] the program blacklist stopped: %s\n", strings.Join(res.Blocked, ", "))
	}
	body := strings.TrimRight(res.Stdout, "\r\n")
	if body != "" {
		b.WriteString(body)
	}
	if e := strings.TrimRight(res.Stderr, "\r\n"); e != "" {
		if b.Len() > 0 && !strings.HasSuffix(b.String(), "\n") {
			b.WriteString("\n")
		}
		b.WriteString("[stderr] " + e)
	}
	if body == "" && strings.TrimSpace(res.Stderr) == "" && !res.TimedOut {
		b.WriteString("(no output)")
	}
	return b.String()
}

// FormatShellResult is the text the model sees for a finished shell call: a
// status line, the output, stderr marked, and the text capped at maxChars
// keeping the end (test summaries and errors live at the end).
func FormatShellResult(res ShellResult, timeout time.Duration, maxChars int) string {
	if maxChars <= 0 {
		maxChars = DefaultOutputMaxChars
	}
	return TruncateTail(ShellOutput(res, timeout), maxChars)
}

// decodeOutput turns process output into text: UTF-8 when valid, otherwise
// GB18030 for a command that ignored the UTF-8 setting.
func decodeOutput(data []byte) string {
	if len(data) == 0 {
		return ""
	}
	if utf8.Valid(data) {
		return string(data)
	}
	if out, err := simplifiedchinese.GB18030.NewDecoder().Bytes(data); err == nil {
		return string(out)
	}
	return string(data)
}
