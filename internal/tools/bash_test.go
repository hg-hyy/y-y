package tools

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"golang.org/x/text/encoding/simplifiedchinese"
)

func TestShellArgs(t *testing.T) {
	cases := []struct {
		name string
		kind shellKind
		want []string
	}{
		{"powershell", shellPowerShell, []string{"-NoProfile", "-NonInteractive", "-Command", psUTF8Prefix + "echo hi"}},
		{"git bash", shellGitBash, []string{"--noprofile", "--norc", "-c", "echo hi"}},
		{"posix bash", shellPosix, []string{"-lc", "echo hi"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := Shell{Name: tc.name, kind: tc.kind}.args("echo hi")
			if strings.Join(got, "|") != strings.Join(tc.want, "|") {
				t.Errorf("args = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestTruncateMiddle(t *testing.T) {
	cases := []struct {
		name string
		text string
		max  int
	}{
		{"short stays", "hello", 10},
		{"exact stays", "hello", 5},
		{"long is cut", strings.Repeat("a", 1000) + "END", 200},
		{"unicode is cut by runes", strings.Repeat("中", 300) + "尾", 120},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := TruncateMiddle(tc.text, tc.max)
			if utf8.RuneCountInString(tc.text) <= tc.max {
				if got != tc.text {
					t.Errorf("short text changed: %q", got)
				}
				return
			}
			if utf8.RuneCountInString(got) > tc.max {
				t.Errorf("result is %d runes, want at most %d", utf8.RuneCountInString(got), tc.max)
			}
			if !strings.Contains(got, "characters omitted") {
				t.Errorf("no omission marker in %q", got)
			}
			if !strings.HasPrefix(got, string([]rune(tc.text)[:20])) {
				t.Error("the start of the text was not kept")
			}
			if !strings.HasSuffix(got, string([]rune(tc.text)[utf8.RuneCountInString(tc.text)-3:])) {
				t.Error("the end of the text was not kept")
			}
			if !utf8.ValidString(got) {
				t.Error("truncation broke UTF-8")
			}
		})
	}
}

func TestDecodeOutput(t *testing.T) {
	utf8Text := "你好"
	g, err := simplifiedchinese.GB18030.NewEncoder().Bytes([]byte(utf8Text))
	if err != nil {
		t.Fatal(err)
	}
	if got := decodeOutput([]byte(utf8Text)); got != utf8Text {
		t.Errorf("UTF-8 decode = %q", got)
	}
	if got := decodeOutput(g); got != utf8Text {
		t.Errorf("GB18030 decode = %q", got)
	}
	if got := decodeOutput(nil); got != "" {
		t.Errorf("empty decode = %q", got)
	}
}

func TestShellRun(t *testing.T) {
	sh, err := FindShell("")
	if err != nil {
		t.Skipf("no shell available: %v", err)
	}
	ps := sh.kind == shellPowerShell
	dir := t.TempDir()

	run := func(t *testing.T, command string, timeout time.Duration, maxChars int) string {
		t.Helper()
		out, err := sh.Run(context.Background(), ShellRun{Command: command, Dir: dir, Timeout: timeout, MaxChars: maxChars})
		if err != nil {
			t.Fatalf("%s failed to run: %v", sh.Name, err)
		}
		return out
	}

	t.Run("chinese output is utf-8", func(t *testing.T) {
		cmd := `echo 你好，世界`
		if ps {
			cmd = `Write-Output "你好，世界"`
		}
		out := run(t, cmd, 20*time.Second, 0)
		if !strings.Contains(out, "你好，世界") || !strings.Contains(out, "[exit 0]") {
			t.Errorf("output = %q", out)
		}
	})

	t.Run("non-zero exit still returns output", func(t *testing.T) {
		cmd := "echo before; exit 3"
		if ps {
			cmd = `Write-Output "before"; exit 3`
		}
		out := run(t, cmd, 20*time.Second, 0)
		if !strings.Contains(out, "[exit 3]") || !strings.Contains(out, "before") {
			t.Errorf("output = %q", out)
		}
	})

	t.Run("stderr is marked", func(t *testing.T) {
		cmd := `echo bad thing 1>&2`
		if ps {
			cmd = `[Console]::Error.WriteLine("bad thing")`
		}
		out := run(t, cmd, 20*time.Second, 0)
		if !strings.Contains(out, "[stderr] bad thing") {
			t.Errorf("output = %q", out)
		}
	})

	t.Run("working directory is the workspace", func(t *testing.T) {
		cmd := "echo hi > marker.txt"
		if ps {
			cmd = `Set-Content -Path marker.txt -Value hi`
		}
		run(t, cmd, 20*time.Second, 0)
		if _, err := os.Stat(filepath.Join(dir, "marker.txt")); err != nil {
			t.Errorf("marker.txt was not written in %s: %v", dir, err)
		}
	})

	t.Run("quotes and multiple lines", func(t *testing.T) {
		cmd := "echo 'single quoted'\necho \"double quoted\""
		if ps {
			cmd = "Write-Output 'single quoted'\nWrite-Output \"double quoted\""
		}
		out := run(t, cmd, 20*time.Second, 0)
		if !strings.Contains(out, "single quoted") || !strings.Contains(out, "double quoted") {
			t.Errorf("output = %q", out)
		}
	})

	t.Run("timeout stops the command", func(t *testing.T) {
		cmd := "sleep 10"
		if ps {
			cmd = `Start-Sleep -Seconds 10`
		}
		start := time.Now()
		out := run(t, cmd, 600*time.Millisecond, 0)
		if elapsed := time.Since(start); elapsed > 6*time.Second {
			t.Errorf("the run took %s, the timeout did not stop it", elapsed)
		}
		if !strings.Contains(out, "[timeout]") || !strings.Contains(out, "did not finish within") {
			t.Errorf("output = %q, want a clear timeout message", out)
		}
	})

	t.Run("long output is cut in the middle", func(t *testing.T) {
		cmd := `printf 'x%.0s' {1..3000}; echo END`
		if ps {
			cmd = `Write-Output ("x" * 3000); Write-Output "END"`
		}
		out := run(t, cmd, 20*time.Second, 300)
		if !strings.Contains(out, "characters omitted") {
			t.Errorf("no omission marker: %q", out)
		}
		if !strings.Contains(out, "END") {
			t.Errorf("the end of the output was lost: %q", out)
		}
		if n := utf8.RuneCountInString(out); n > 300 {
			t.Errorf("output is %d runes, want at most 300", n)
		}
	})

	t.Run("empty command is an error", func(t *testing.T) {
		if _, err := sh.Run(context.Background(), ShellRun{Command: "   "}); err == nil {
			t.Error("an empty command was accepted")
		}
	})
}

// TestShellOutputBlockedLine checks the model-visible result names the
// programs the runtime blacklist check stopped.
func TestShellOutputBlockedLine(t *testing.T) {
	out := ShellOutput(ShellResult{Code: 1, Blocked: []string{"curl", "ping"}}, time.Second)
	if !strings.Contains(out, "[blocked]") || !strings.Contains(out, "curl, ping") {
		t.Fatalf("ShellOutput = %q, want the blocked programs listed", out)
	}
}
