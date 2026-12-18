package policy

import (
	"reflect"
	"strconv"
	"testing"
)

// TestCommandSegments checks the simple command lines of a shell call,
// including nested wrapper commands, and that other tools have none.
func TestCommandSegments(t *testing.T) {
	cases := []struct {
		name    string
		tool    string
		command string
		want    []string
	}{
		{"single", "bash", "git status -s", []string{"git status -s"}},
		{"chain", "bash", "echo hi && curl -s https://x | grep y", []string{
			"echo hi", "curl -s https://x", "grep y",
		}},
		{"wrapper", "bash", `powershell -Command "curl https://x"`, []string{
			`powershell -Command curl https://x`, "curl https://x",
		}},
		{"cmd wrapper", "bash", `cmd /c "python -m http.server"`, []string{
			"cmd /c python -m http.server", "python -m http.server",
		}},
		{"bash wrapper", "bash_async", `bash -lc 'nc -l 8080'`, []string{
			"bash -lc nc -l 8080", "nc -l 8080",
		}},
		{"empty", "bash", "   ", nil},
		{"not shell", "fetch_url", "curl https://x", nil},
	}
	for _, tc := range cases {
		args := `{"command":` + strconv.Quote(tc.command) + `}`
		got := CommandSegments(tc.tool, args)
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: CommandSegments = %q, want %q", tc.name, got, tc.want)
		}
	}
}
