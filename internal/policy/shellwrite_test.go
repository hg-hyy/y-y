package policy

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDesktopInputCommand(t *testing.T) {
	yes := []string{
		`powershell -Command "[System.Windows.Forms.SendKeys]::SendWait('hello')"`,
		`Add-Type -TypeDefinition 'using System.Runtime.InteropServices; public class K { [DllImport("user32.dll")] public static extern void keybd_event(byte b, byte c, uint d, UIntPtr e); }'`,
		`pwsh -Command "[K]::SendInput(...)"`,
		`python -c "import ctypes; ctypes.windll.user32.SendInput(...)"`,
		`powershell -Command "[K]::PostMessage($h, 0x0102, [int][char]'a', 0)" # WM_CHAR`,
		`powershell -Command "[K]::mouse_event(2, 0, 0, 0, 0)"`,
	}
	for _, cmd := range yes {
		if !DesktopInputCommand("bash", bashArgs(cmd)) {
			t.Errorf("DesktopInputCommand(%q) = false, want true", cmd)
		}
		if !IsDangerousCommand("bash", bashArgs(cmd)) {
			t.Errorf("IsDangerousCommand(%q) = false, want true", cmd)
		}
	}
	no := []string{
		"ls -la",
		"go test ./...",
		"powershell -Command \"Get-Process | Select-Object -First 5\"",
		"echo Add",
	}
	for _, cmd := range no {
		if DesktopInputCommand("bash", bashArgs(cmd)) {
			t.Errorf("DesktopInputCommand(%q) = true, want false", cmd)
		}
	}
	if DesktopInputCommand("ssh", bashArgs("powershell -Command SendKeys")) {
		t.Error("DesktopInputCommand must only look at local bash calls")
	}
	if DesktopInputCommand("read_file", `{"path":"user32.txt"}`) {
		t.Error("DesktopInputCommand must ignore non-command tools")
	}
}

func TestShellWritesOutside(t *testing.T) {
	root := t.TempDir()
	outsideDir := t.TempDir()
	outside := filepath.Join(outsideDir, "x.txt")
	cases := []struct {
		cmd  string
		want bool
	}{
		{`echo hi > out.txt`, false},
		{`echo hi >> build/log.txt`, false},
		{`echo hi > ` + outside, true},
		{`echo hi >> "` + outside + `"`, true},
		{`echo hi > ../escape.txt`, true},
		{`echo hi 2> ` + outside, true},
		{`echo hi >&2`, false},
		{`echo hi 2>&1`, false},
		{`echo hi > nul`, false},
		{`echo hi > /dev/null`, false},
		{`echo hi > "$HOME/outside.txt"`, true},
		{`echo hi > "$env:USERPROFILE\\outside.txt"`, true},
		// A2: every spelling of the home variable and dd of= must be judged.
		{`echo x > "$USERPROFILE\\outside.txt"`, true},
		{`echo x > $USERPROFILE\\outside.txt`, true},
		{`echo x > ${env:USERPROFILE}\\outside.txt`, true},
		{`echo x > "${USERPROFILE}\\outside.txt"`, true},
		{`echo x > ${USERPROFILE}\\outside.txt`, true},
		{`echo x > %USERPROFILE%\\outside.txt`, true},
		{`echo x > ${HOME}\\outside.txt`, true},
		{`rm -rf ${env:USERPROFILE}\\..`, true},
		{`dd of=C:\\outside.txt if=/dev/zero bs=1 count=1`, true},
		{`dd if=/dev/zero of=out.txt bs=1 count=1`, false},
		{`echo x > $UNRESOLVED`, false},
		{`echo x > $UNRESOLVED/../outside.txt`, true},
		{`Set-Content -Path a.txt -Value hi`, false},
		{`Set-Content -Path ` + outside + ` -Value hi`, true},
		{`Remove-Item -Recurse ../other`, true},
		{`Remove-Item -Recurse ./build`, false},
		{`powershell -NoProfile -Command "Set-Content -Path ` + outside + ` -Value hi"`, true},
		{`powershell -NoProfile -Command "Set-Content -Path a.txt -Value hi"`, false},
		{`cmd /c "copy ` + outside + ` b.txt"`, true},
		{`bash -lc 'echo x > /tmp/yy-out.txt'`, true},
		{`cp a.txt b.txt`, false},
		{`cp ../outside.txt .`, true},
		{`rm -rf ./build`, false},
		{`rm -rf ../other`, true},
		{`cat ` + outside, false},
		{`git status`, false},
		{`echo "a > ` + outside + `"`, false},
		{`python script.py > log.txt`, false},
		{`cmd /c dir`, false},
		// Glued PowerShell path parameters, .NET static writes and
		// Start-Process argument lists (cross-check bypasses).
		{`Set-Content -Path:` + outside + ` -Value hi`, true},
		{`Set-Content -Path=` + outside + ` -Value hi`, true},
		{`Add-Content -Path:` + outside + ` -Value hi`, true},
		{`Out-File -FilePath:` + outside + ` -InputObject hi`, true},
		{`New-Item -Path:` + outside + ` -ItemType File`, true},
		{`Copy-Item -Path:a.txt -Destination:` + outside, true},
		{`Set-Content -Path:in.txt -Value hi`, false},
		{`[IO.File]::WriteAllText('` + outside + `','x')`, true},
		{`[System.IO.File]::WriteAllText('` + outside + `','x')`, true},
		{`[IO.File]::WriteAllBytes('` + outside + `', $bytes)`, true},
		{`[IO.Directory]::CreateDirectory('` + outside + `')`, true},
		{`[IO.File]::Copy('a.txt','` + outside + `')`, true},
		{`[IO.File]::WriteAllText('in.txt','x')`, false},
		{`Start-Process cmd -ArgumentList '/c','copy','` + outside + `','b.txt'`, true},
		{`Start-Process cmd -ArgumentList '/c','copy','a.txt','b.txt'`, false},
		{`Start-Process -FilePath cmd -ArgumentList "/c copy ` + outside + ` b.txt"`, true},
		// PowerShell built-in aliases write the same file as the full cmdlet.
		{`sc ` + outside + ` hi`, true},
		{`sc a.txt hi`, false},
		{`ac ` + outside + ` hi`, true},
		{`ri ` + outside, true},
		{`ri ./build`, false},
		{`ni ` + outside + ` -ItemType File`, true},
		{`cpi a.txt ` + outside, true},
		{`mi a.txt ` + outside, true},
		{`rni a.txt ` + outside, true},
		{`clc ` + outside, true},
		{`ri -Recurse ../other`, true},
	}
	for _, tc := range cases {
		if got := ShellWritesOutside("bash", bashArgs(tc.cmd), root); got != tc.want {
			t.Errorf("ShellWritesOutside(%q) = %v, want %v", tc.cmd, got, tc.want)
		}
	}
	if ShellWritesOutside("read_file", bashArgs(`echo hi > `+outside), root) {
		t.Error("ShellWritesOutside must ignore non-bash tools")
	}
	if ShellWritesOutside("bash", bashArgs(`echo hi > `+outside), "") {
		t.Error("ShellWritesOutside must not judge without a workspace root")
	}
}

// TestInterpreterWrite checks the ten inline/in-place write shapes the shell
// path heuristic cannot resolve, and the read-only commands that must stay
// unflagged.
func TestInterpreterWrite(t *testing.T) {
	yes := []string{
		`python -c "open('out.txt','w').write('x')"`,
		`python3 -c "import os; os.remove('a.txt')"`,
		`py -c "from pathlib import Path; Path('a.txt').write_text('x')"`,
		`node -e "require('fs').writeFileSync('a.txt','x')"`,
		`node -e "require('fs').rmSync('a.txt')"`,
		`sed -i 's/a/b/' a.txt`,
		`sed -Ei 's/a/b/' a.txt`,
		`perl -pi -e 's/a/b/' a.txt`,
		`perl -i.bak -pe 's/a/b/' a.txt`,
		`powershell -Command "node -e 'require(1).writeFileSync(2)'"`,
	}
	for _, cmd := range yes {
		if !InterpreterWrite("bash", bashArgs(cmd)) {
			t.Errorf("InterpreterWrite(%q) = false, want true", cmd)
		}
	}
	no := []string{
		`python -c "print(1)"`,
		`python -c "print(open('a.txt').read())"`,
		`python -c "import sys; sys.stdout.write('hi')"`,
		`node -e "console.log(1)"`,
		`sed -n 's/a/b/p' a.txt`,
		`perl -e 'print 1'`,
		`perl -Ilib -e 'print 1'`,
		`python script.py`,
		`python - <<'EOF'
print(1)
EOF`,
		`go test ./...`,
	}
	for _, cmd := range no {
		if InterpreterWrite("bash", bashArgs(cmd)) {
			t.Errorf("InterpreterWrite(%q) = true, want false", cmd)
		}
	}
	// A2: code fed through a heredoc or stdin with a write marker is an
	// unverifiable write, even without an inline flag.
	heredoc := []string{
		"python - <<'EOF'\nopen(r'C:\\outside.txt','w').write('x')\nEOF",
		"python3 - <<EOF\nfrom pathlib import Path\nPath('a.txt').write_text('x')\nEOF",
		"node - <<'EOF'\nrequire('fs').writeFileSync('a.txt','x')\nEOF",
		"python - <<'EOF'\nimport shutil\nshutil.rmtree('build')\nEOF",
	}
	for _, cmd := range heredoc {
		if !InterpreterWrite("bash", bashArgs(cmd)) {
			t.Errorf("InterpreterWrite(%q) = false, want true", cmd)
		}
	}
	if InterpreterWrite("read_file", `{"path":"python -c open('a','w')"}`) {
		t.Error("InterpreterWrite must ignore non-bash tools")
	}
}

// TestShellWritesOutsideRealPaths checks the check against real absolute
// paths under the profile and under the workspace root.
func TestShellWritesOutsideRealPaths(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		t.Skip("no home folder")
	}
	root := t.TempDir()
	in := filepath.Join(root, "in.txt")
	out := filepath.Join(home, "yy-outside-test.txt")
	if got := ShellWritesOutside("bash", bashArgs(`echo hi > "`+in+`"`), root); got {
		t.Errorf("write inside the workspace flagged as outside: %s", in)
	}
	if got := ShellWritesOutside("bash", bashArgs(`echo hi > "`+out+`"`), root); !got {
		t.Errorf("write to %s not flagged as outside", out)
	}
}
