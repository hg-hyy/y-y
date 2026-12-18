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
