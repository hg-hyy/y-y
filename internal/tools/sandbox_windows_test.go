//go:build windows

package tools

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// sandboxWriteCommand returns a shell command that writes "inside" to the
// given path and "outside" to the other, printing the outcome of the
// outside write.
func sandboxWriteCommand(sh Shell, inside, outside string) string {
	if sh.kind == shellGitBash {
		return "echo inside > '" + inside + "'; (echo outside > '" + outside + "' 2>/dev/null && echo OUTSIDE-ALLOWED) || echo outside-refused"
	}
	return "Set-Content -Path '" + inside + "' -Value 'inside'; try { Set-Content -Path '" + outside + "' -Value 'outside' -ErrorAction Stop; Write-Output 'OUTSIDE-ALLOWED' } catch { Write-Output 'outside-refused' }"
}

func TestShellSandboxWritesOnlyInWorkspaceAndTemp(t *testing.T) {
	for _, prefer := range []string{"", "bash"} {
		sh, err := FindShell(prefer)
		if err != nil {
			if prefer != "" {
				t.Logf("shell %q not available: %v", prefer, err)
				continue
			}
			t.Skipf("no shell: %v", err)
		}
		t.Run(sh.Name, func(t *testing.T) {
			dir := t.TempDir()
			home, err := os.UserHomeDir()
			if err != nil {
				t.Skipf("no home folder: %v", err)
			}
			inside := filepath.Join(dir, "inside.txt")
			outside := filepath.Join(home, "yy-tools-sandbox-"+filepath.Base(t.Name())+".txt")
			_ = os.Remove(outside)
			defer os.Remove(outside)
			res, err := sh.Exec(context.Background(), ShellRun{
				Command: sandboxWriteCommand(sh, inside, outside),
				Dir:     dir,
				Timeout: 60 * time.Second,
				Sandbox: true,
			})
			if err != nil {
				t.Fatalf("Exec: %v", err)
			}
			if !strings.Contains(res.Stdout, "outside-refused") || strings.Contains(res.Stdout, "OUTSIDE-ALLOWED") {
				t.Fatalf("outside write was not refused: stdout=%q stderr=%q", res.Stdout, res.Stderr)
			}
			if data, err := os.ReadFile(inside); err != nil || strings.TrimSpace(string(data)) != "inside" {
				t.Fatalf("inside write failed: %v (stdout=%q stderr=%q)", err, res.Stdout, res.Stderr)
			}
			if _, err := os.Stat(outside); err == nil {
				t.Fatalf("the sandboxed command wrote outside the workspace (%s)", outside)
			}
		})
	}
}

func TestShellSandboxHasWritableTempFolder(t *testing.T) {
	sh, err := FindShell("")
	if err != nil {
		t.Skipf("no shell: %v", err)
	}
	dir := t.TempDir()
	var cmd string
	if sh.kind == shellGitBash {
		cmd = `f="$TMP/sandbox-tmp.txt"; echo tmp > "$f" && cat "$f"`
	} else {
		cmd = `$f = Join-Path $env:TEMP 'sandbox-tmp.txt'; Set-Content -Path $f -Value 'tmp'; Get-Content -Path $f`
	}
	res, err := sh.Exec(context.Background(), ShellRun{
		Command: cmd,
		Dir:     dir,
		Timeout: 60 * time.Second,
		Sandbox: true,
	})
	if err != nil {
		t.Fatalf("Exec: %v", err)
	}
	if !strings.Contains(res.Stdout, "tmp") {
		t.Fatalf("the sandboxed command could not write its temp folder: stdout=%q stderr=%q", res.Stdout, res.Stderr)
	}
}

func TestShellSandboxBlockNetworkPointsProxyAtDeadPort(t *testing.T) {
	sh, err := FindShell("")
	if err != nil {
		t.Skipf("no shell: %v", err)
	}
	var cmd string
	if sh.kind == shellGitBash {
		cmd = `echo "$HTTP_PROXY|$HTTPS_PROXY|$ALL_PROXY"`
	} else {
		cmd = `Write-Output ($env:HTTP_PROXY + '|' + $env:HTTPS_PROXY + '|' + $env:ALL_PROXY)`
	}
	res, err := sh.Exec(context.Background(), ShellRun{
		Command:      cmd,
		Dir:          t.TempDir(),
		Timeout:      60 * time.Second,
		Sandbox:      true,
		BlockNetwork: true,
	})
	if err != nil {
		t.Fatalf("Exec: %v", err)
	}
	if !strings.Contains(res.Stdout, deadProxy) {
		t.Fatalf("the proxy variables were not pointed at the dead port: stdout=%q stderr=%q", res.Stdout, res.Stderr)
	}
	if strings.Count(res.Stdout, deadProxy) < 3 {
		t.Fatalf("want HTTP_PROXY, HTTPS_PROXY and ALL_PROXY set: stdout=%q", res.Stdout)
	}
}

func TestShellSandboxHidesCredentialFolders(t *testing.T) {
	sh, err := FindShell("")
	if err != nil {
		t.Skipf("no shell: %v", err)
	}
	home := t.TempDir()
	t.Setenv("USERPROFILE", home)
	t.Setenv("HOME", home)
	sshDir := filepath.Join(home, ".ssh")
	if err := os.MkdirAll(sshDir, 0o700); err != nil {
		t.Fatal(err)
	}
	const secret = "PRIVATE-KEY-SENTINEL"
	keyPath := filepath.Join(sshDir, "id_ed25519")
	if err := os.WriteFile(keyPath, []byte(secret+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var cmd string
	if sh.kind == shellGitBash {
		cmd = "cat '" + keyPath + "' 2>/dev/null || echo read-refused"
	} else {
		cmd = "try { Get-Content -Path '" + keyPath + "' -ErrorAction Stop } catch { Write-Output 'read-refused' }"
	}
	res, err := sh.Exec(context.Background(), ShellRun{
		Command: cmd,
		Dir:     t.TempDir(),
		Timeout: 60 * time.Second,
		Sandbox: true,
	})
	if err != nil {
		t.Fatalf("Exec: %v", err)
	}
	if strings.Contains(res.Stdout, secret) {
		t.Fatalf("the sandboxed command read a credential file: stdout=%q", res.Stdout)
	}
	if data, err := os.ReadFile(keyPath); err != nil || !strings.Contains(string(data), secret) {
		t.Fatalf("the credential file is no longer readable outside the sandbox: %v", err)
	}
}

func TestGitBashSandboxConflict(t *testing.T) {
	cases := []struct {
		name string
		res  ShellResult
		want bool
	}{
		{"directory object denied", ShellResult{Code: 1, Stderr: `NtCreateDirectoryObject(\BaseNamedObjects\msys-2.0S5-1): 0xC0000022`}, true},
		{"pipe tracker denied", ShellResult{Code: 1, Stderr: "prefork: couldn't create pipe process tracker, Win32 error 5"}, true},
		{"default dacl denied", ShellResult{Code: 1, Stderr: "cygheap_user::init: NtSetInformationToken (TokenDefaultDacl), 0xC0000022"}, true},
		{"ordinary failure", ShellResult{Code: 1, Stderr: "ls: cannot access x"}, false},
		{"output produced", ShellResult{Code: 1, Stdout: "ok", Stderr: "prefork: couldn't create pipe process tracker"}, false},
		{"exit zero", ShellResult{Code: 0, Stderr: "NtCreateDirectoryObject("}, false},
	}
	for _, c := range cases {
		if got := gitBashSandboxConflict(c.res); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}

// TestShellSandboxRecoversWhenTempRootIsRemoved checks a long-running yy
// keeps running commands after something outside yy deletes the process-wide
// sandbox temp root (a temp sweeper does this to an app left open): the next
// command puts the same root back instead of failing every call from then on.
func TestShellSandboxRecoversWhenTempRootIsRemoved(t *testing.T) {
	sh, err := FindShell("")
	if err != nil {
		t.Skipf("no shell: %v", err)
	}
	root, err := sandboxTempRoot()
	if err != nil {
		t.Fatalf("sandbox temp root: %v", err)
	}
	if err := os.RemoveAll(root); err != nil {
		t.Fatalf("remove sandbox temp root: %v", err)
	}
	res, err := sh.Exec(context.Background(), ShellRun{
		Command: "echo recovered",
		Dir:     t.TempDir(),
		Timeout: 60 * time.Second,
		Sandbox: true,
	})
	if err != nil {
		t.Fatalf("Exec after the temp root was removed: %v", err)
	}
	if !strings.Contains(res.Stdout, "recovered") {
		t.Fatalf("stdout=%q stderr=%q, want the command's output", res.Stdout, res.Stderr)
	}
	if info, err := os.Stat(root); err != nil || !info.IsDir() {
		t.Fatalf("the sandbox temp root was not put back: %v", err)
	}
}
