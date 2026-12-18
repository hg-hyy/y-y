package policy

import (
	"slices"
	"strconv"
	"testing"
)

// TestCommandPrograms checks the program names read from a shell command,
// including nested wrapper commands and leading prefixes.
func TestCommandPrograms(t *testing.T) {
	cases := []struct {
		command string
		want    []string
	}{
		{"echo hi", []string{"echo"}},
		{`C:\Windows\System32\curl.exe https://example.com`, []string{"curl"}},
		{"echo hi && rm -rf ./build | grep x", []string{"echo", "rm", "grep"}},
		{`powershell -Command "Invoke-WebRequest https://x"`, []string{"powershell", "invoke-webrequest"}},
		{`cmd /c "python -m http.server"`, []string{"cmd", "python"}},
		{`bash -lc 'nc 1.2.3.4 80'`, []string{"bash", "nc"}},
		{"FOO=1 sudo -n curl https://x", []string{"curl"}},
		{"env A=b nohup python3 script.py", []string{"python3"}},
	}
	for _, c := range cases {
		got := CommandPrograms("bash", `{"command":`+strconv.Quote(c.command)+`}`)
		for _, want := range c.want {
			if !slices.Contains(got, want) {
				t.Errorf("CommandPrograms(%q) = %v, want %q", c.command, got, want)
			}
		}
	}
	if got := CommandPrograms("bash_async", `{"command":"curl https://x"}`); !slices.Contains(got, "curl") {
		t.Errorf("bash_async programs = %v, want curl", got)
	}
	if got := CommandPrograms("fetch_url", `{"url":"https://x"}`); len(got) != 0 {
		t.Errorf("fetch_url programs = %v, want none", got)
	}
}
