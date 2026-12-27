package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"
)

var (
	buildOnce sync.Once
	binPath   string
	binDir    string
	buildErr  error
)

// builtBinary compiles cmd/yy once per test process. Only headless CLI
// subcommands that return before window creation may be passed to it.
// YY_CMDYY_TEST_OVERLAY is a test-only hook for mutation probes.
func releaseVersion(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "mygo.json"))
	if err != nil {
		t.Fatalf("read mygo.json: %v", err)
	}
	var cfg struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal(raw, &cfg); err != nil || cfg.Version == "" {
		t.Fatalf("parse mygo.json version: %v", err)
	}
	return cfg.Version
}

func builtBinary(t *testing.T) string {
	t.Helper()
	ver := releaseVersion(t)
	buildOnce.Do(func() {
		dir, err := os.MkdirTemp("", "yy-cmd-blackbox-")
		if err != nil {
			buildErr = err
			return
		}
		binDir = dir
		binPath = filepath.Join(dir, "yy.exe")
		// -s -w keeps the link quick and the binary small: the black-box tests
		// only run headless subcommands, and an 80MB exe takes longer to link
		// and start on Windows.
		args := []string{"build", "-ldflags", "-s -w -X yy/internal/app.Version=" + ver, "-o", binPath}
		if ov := strings.TrimSpace(os.Getenv("YY_CMDYY_TEST_OVERLAY")); ov != "" {
			args = append(args, "-overlay="+ov)
		}
		args = append(args, ".")
		cmd := exec.Command("go", args...)
		cmd.Env = os.Environ()
		var out bytes.Buffer
		cmd.Stdout = &out
		cmd.Stderr = &out
		if err := cmd.Run(); err != nil {
			buildErr = err
			t.Logf("go build output: %s", out.String())
		}
	})
	if buildErr != nil {
		t.Fatalf("build yy binary: %v", buildErr)
	}
	return binPath
}

func TestMain(m *testing.M) {
	code := m.Run()
	if binDir != "" {
		_ = os.RemoveAll(binDir)
	}
	os.Exit(code)
}

func runYY(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	bin := builtBinary(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Dir = t.TempDir()
	home := t.TempDir()
	cmd.Env = []string{
		"PATH=" + os.Getenv("PATH"),
		"SYSTEMROOT=" + os.Getenv("SYSTEMROOT"),
		"TEMP=" + t.TempDir(),
		"TMP=" + os.Getenv("TEMP"),
		"HOME=" + home,
		"USERPROFILE=" + home,
		"APPDATA=" + filepath.Join(home, "appdata"),
		"LOCALAPPDATA=" + filepath.Join(home, "localappdata"),
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	if ctx.Err() != nil {
		t.Fatalf("yy %v timed out (possible GUI launch)", args)
	}
	code := 0
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else {
			t.Fatalf("run yy %v: %v", args, err)
		}
	}
	return code, stdout.String(), stderr.String()
}

func TestVersionFlagMatchesMygoVersion(t *testing.T) {
	ver := releaseVersion(t)
	if !regexp.MustCompile(`^\d+\.\d+\.\d+$`).MatchString(ver) {
		t.Fatalf("unexpected version format in mygo.json: %q", ver)
	}
	for _, flag := range []string{"--version", "-version", "version"} {
		code, out, stderr := runYY(t, flag)
		if code != 0 || strings.TrimSpace(out) != "yy "+ver || stderr != "" {
			t.Fatalf("yy %s = code %d, stdout %q, stderr %q; want exit 0 and %q", flag, code, out, stderr, "yy "+ver)
		}
	}
}

func TestHeadlessSubcommandsAndBadArguments(t *testing.T) {
	cases := []struct {
		name       string
		args       []string
		wantCode   int
		wantOut    string
		wantStderr string
	}{
		{"mcp help", []string{"mcp", "help"}, 0, "yy mcp", ""},
		{"mcp list empty isolated profile", []string{"mcp", "list"}, 0, "", ""},
		{"mcp unknown subcommand", []string{"mcp", "not-a-command"}, 2, "", "unknown command"},
		{"mcp list extra arg", []string{"mcp", "list", "extra"}, 2, "", "list takes no arguments"},
		{"skill help", []string{"skill", "help"}, 0, "", ""},
		{"skill list extra arg", []string{"skill", "list", "extra"}, 2, "", ""},
		{"skills alias bad subcommand", []string{"skills", "bogus"}, 2, "", "unknown command"},
		{"eval repeat below one", []string{"eval", "-repeat", "0"}, 2, "", "repeat must be at least 1"},
		{"eval extra positional", []string{"eval", "extra"}, 2, "", "unexpected arguments"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			code, out, stderr := runYY(t, tc.args...)
			if code != tc.wantCode {
				t.Fatalf("yy %v exit = %d, want %d (stdout=%q stderr=%q)", tc.args, code, tc.wantCode, out, stderr)
			}
			if tc.wantOut != "" && !strings.Contains(out, tc.wantOut) {
				t.Fatalf("yy %v stdout = %q, want substring %q", tc.args, out, tc.wantOut)
			}
			if tc.wantStderr != "" && !strings.Contains(stderr, tc.wantStderr) {
				t.Fatalf("yy %v stderr = %q, want substring %q", tc.args, stderr, tc.wantStderr)
			}
		})
	}
}
