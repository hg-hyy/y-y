package hooks

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"yy/internal/ossandbox"
	"yy/internal/tools"
)

// hookCmd picks the shell syntax for the shell this machine runs hooks in.
func hookCmd(t *testing.T, posix, powershell string) (tools.Shell, string) {
	t.Helper()
	sh, err := tools.FindShell("")
	if err != nil {
		t.Skipf("no shell: %v", err)
	}
	if sh.Name == "bash" {
		return sh, posix
	}
	return sh, powershell
}

func TestEmptyConfigIsNoOp(t *testing.T) {
	r := Runner{}
	if !r.Config.Empty() {
		t.Fatal("zero Config is not empty")
	}
	out := r.Run(context.Background(), EventPreBash, t.TempDir())
	if out.Ran {
		t.Fatalf("empty config ran a hook: %+v", out)
	}
	if refusal, blocked := r.PreBash(context.Background(), t.TempDir(), "echo hi"); blocked || refusal != "" {
		t.Fatalf("empty config blocked a command: %q", refusal)
	}
}

func TestPreBashAllowsZeroExit(t *testing.T) {
	sh, cmd := hookCmd(t, "exit 0", "exit 0")
	r := Runner{Shell: sh, Config: Config{PreBash: cmd}}
	if refusal, blocked := r.PreBash(context.Background(), t.TempDir(), "echo hi"); blocked {
		t.Fatalf("exit 0 blocked the command: %q", refusal)
	}
}

func TestPreBashNonZeroRefusesWithStderr(t *testing.T) {
	sh, cmd := hookCmd(t,
		`echo "blocked by policy" >&2; exit 1`,
		`[Console]::Error.WriteLine("blocked by policy"); exit 1`)
	r := Runner{Shell: sh, Config: Config{PreBash: cmd}}
	refusal, blocked := r.PreBash(context.Background(), t.TempDir(), "echo hi")
	if !blocked {
		t.Fatal("non-zero pre_bash did not block the command")
	}
	if !strings.Contains(refusal, "blocked by policy") {
		t.Fatalf("refusal = %q, want the hook's stderr", refusal)
	}
}

func TestPreBashSeesTheCommandInEnv(t *testing.T) {
	sh, cmd := hookCmd(t,
		`if [ "$YY_BASH_COMMAND" = "safe" ]; then exit 0; fi; echo "no: $YY_BASH_COMMAND" >&2; exit 1`,
		`if ($env:YY_BASH_COMMAND -eq "safe") { exit 0 }; [Console]::Error.WriteLine("no: $env:YY_BASH_COMMAND"); exit 1`)
	r := Runner{Shell: sh, Config: Config{PreBash: cmd}}
	dir := t.TempDir()
	if refusal, blocked := r.PreBash(context.Background(), dir, "safe"); blocked {
		t.Fatalf("safe command blocked: %q", refusal)
	}
	refusal, blocked := r.PreBash(context.Background(), dir, "rm -rf build")
	if !blocked {
		t.Fatal("unsafe command was not blocked")
	}
	if !strings.Contains(refusal, "rm -rf build") {
		t.Fatalf("refusal = %q, want the command name", refusal)
	}
}

func TestHooksRunInDirAndSeeEnv(t *testing.T) {
	sh, cmd := hookCmd(t,
		`printf "%s" "$YY_HOOK:$YY_MARK" > hook.txt`,
		`Set-Content -NoNewline -Path hook.txt -Value "${env:YY_HOOK}:${env:YY_MARK}"`)
	r := Runner{Shell: sh, Config: Config{PostTurn: cmd}}
	dir := t.TempDir()
	r.Fire(context.Background(), EventPostTurn, dir, "YY_MARK=hello")
	data, err := os.ReadFile(filepath.Join(dir, "hook.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(string(data)); got != "post_turn:hello" {
		t.Fatalf("hook wrote %q, want post_turn:hello", got)
	}
}

func TestFireIgnoresFailure(t *testing.T) {
	sh, cmd := hookCmd(t, `exit 3`, `exit 3`)
	r := Runner{Shell: sh, Config: Config{PostBash: cmd}}
	// Must not panic or report anything.
	r.Fire(context.Background(), EventPostBash, t.TempDir())
}

// TestPreToolSeesToolAndArgsInEnv checks pre_tool gets the tool name in
// YY_TOOL and its arguments JSON in YY_TOOL_ARGS, and a failing hook refuses
// the call with its stderr.
func TestPreToolSeesToolAndArgsInEnv(t *testing.T) {
	if (Config{PreTool: "exit 0"}).Empty() {
		t.Fatal("a pre_tool hook alone is reported as an empty config")
	}
	sh, cmd := hookCmd(t,
		`if [ "$YY_TOOL" = "read_file" ] && [ "$YY_TOOL_ARGS" = '{"path":"a.txt"}' ]; then exit 0; fi; echo "denied $YY_TOOL: $YY_TOOL_ARGS" >&2; exit 1`,
		`if ($env:YY_TOOL -eq "read_file" -and $env:YY_TOOL_ARGS -eq '{"path":"a.txt"}') { exit 0 }; [Console]::Error.WriteLine("denied $($env:YY_TOOL): $($env:YY_TOOL_ARGS)"); exit 1`)
	r := Runner{Shell: sh, Config: Config{PreTool: cmd}}
	dir := t.TempDir()
	if refusal, blocked := r.PreTool(context.Background(), dir, "read_file", `{"path":"a.txt"}`); blocked {
		t.Fatalf("allowed call blocked: %q", refusal)
	}
	refusal, blocked := r.PreTool(context.Background(), dir, "bash", `{"command":"rm -rf /"}`)
	if !blocked {
		t.Fatal("failing pre_tool did not block the call")
	}
	if !strings.Contains(refusal, "bash") || !strings.Contains(refusal, "rm -rf /") {
		t.Fatalf("refusal = %q, want the tool and its arguments", refusal)
	}
}

// TestOnRunSeesEveryHookRun checks the audit callback fires once per real
// hook run with the event, command and outcome, and not for a missing hook.
func TestOnRunSeesEveryHookRun(t *testing.T) {
	sh, cmd := hookCmd(t, `exit 0`, `exit 0`)
	var events, cmds []string
	var outs []Outcome
	r := Runner{Shell: sh, Config: Config{PreBash: cmd}, OnRun: func(event, command string, o Outcome) {
		events = append(events, event)
		cmds = append(cmds, command)
		outs = append(outs, o)
	}}
	if _, blocked := r.PreBash(context.Background(), t.TempDir(), "echo hi"); blocked {
		t.Fatal("exit 0 blocked the command")
	}
	if len(events) != 1 || events[0] != EventPreBash || cmds[0] != cmd || outs[0].Code != 0 || outs[0].Err != nil {
		t.Fatalf("OnRun saw events=%v cmds=%v outs=%+v, want one ok pre_bash run", events, cmds, outs)
	}
	if out := r.Run(context.Background(), EventPostBash, t.TempDir()); out.Ran || len(events) != 1 {
		t.Fatalf("a missing hook reported a run: %+v, events=%v", out, events)
	}
}

// TestHookProgramBlacklist checks a hook command's child processes go
// through the runtime program blacklist: the blocked program is stopped, the
// run reports it, and a pre_bash hook whose program was blocked refuses the
// command instead of approving it.
func TestHookProgramBlacklist(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("the runtime process check is Windows-only")
	}
	sh, cmd := hookCmd(t, "ping -n 30 127.0.0.1", "ping -n 30 127.0.0.1")
	block := func(exePath string) string {
		if strings.Contains(strings.ToLower(filepath.Base(exePath)), "ping") {
			return "ping"
		}
		return ""
	}
	r := Runner{Shell: sh, Config: Config{PreBash: cmd}, BlockProgram: block}
	out := r.Run(context.Background(), EventPreBash, t.TempDir())
	if !out.Ran || len(out.Blocked) == 0 || out.Blocked[0] != "ping" {
		t.Fatalf("hook run = %+v, want the blocked ping reported", out)
	}
	refusal, blocked := r.PreBash(context.Background(), t.TempDir(), "echo hi")
	if !blocked {
		t.Fatalf("a pre_bash hook running a blocked program did not refuse: %q", refusal)
	}
	if !strings.Contains(refusal, "ping") {
		t.Fatalf("refusal = %q, want the blocked program named", refusal)
	}
}

// TestSandboxedHookCannotWriteOutsideItsFolder checks that a hook run with
// Runner.Sandbox goes through the OS sandbox like bash does: a write outside
// the hook's folder is refused and the file never appears.
func TestSandboxedHookCannotWriteOutsideItsFolder(t *testing.T) {
	if !ossandbox.Supported() {
		t.Skip("no OS sandbox on this platform")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skipf("no home folder: %v", err)
	}
	dir := t.TempDir()
	outside := filepath.Join(home, "yy-hooks-sandbox-"+filepath.Base(t.Name())+".txt")
	_ = os.Remove(outside)
	defer os.Remove(outside)
	sh, cmd := hookCmd(t,
		"echo outside > '"+outside+"' 2>/dev/null || true; echo hook-ok",
		"try { Set-Content -Path '"+outside+"' -Value 'outside' -ErrorAction Stop } catch {}; Write-Output 'hook-ok'")
	r := Runner{Shell: sh, Config: Config{PostTurn: cmd}, Sandbox: true}
	out := r.Run(context.Background(), EventPostTurn, dir)
	if out.Err != nil {
		t.Fatalf("sandboxed hook failed: %v", out.Err)
	}
	if !strings.Contains(out.Stdout, "hook-ok") {
		t.Fatalf("sandboxed hook did not run: %+v", out)
	}
	if _, err := os.Stat(outside); err == nil {
		t.Fatalf("the sandboxed hook wrote outside its folder (%s)", outside)
	}
}
