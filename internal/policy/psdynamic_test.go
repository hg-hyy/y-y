package policy

import "testing"

// TestPSDynamicCommandDeleteIsRefused pins the dynamic command-name bypass the
// cross-check found still open: the call operator & runs a command name built
// by string concatenation or held in a variable, so the literal red-line
// patterns never saw Remove-Item even though the same recursive delete runs.
func TestPSDynamicCommandDeleteIsRefused(t *testing.T) {
	red := []string{
		`& ('re'+'move-item') -Recurse C:/Users/Alice`,
		`& ("re" + "move-item") -Recurse C:\Users\Alice`,
		`$c = 'Rem' + 'ove-Item'; & $c -Recurse C:/Users/Alice`,
		`$c='Remove-Item'; & $c -Recurse C:/Users/Alice`,
		`$a='Remove'; $b='-Item'; & ($a + $b) -Recurse C:/Users/Alice`,
		`$c = 'Remove-Item'; & ${c} -Recurse $env:USERPROFILE`,
		`Get-ChildItem C:/Users/Alice -Recurse | & ('re'+'move-item') -Recurse`,
		`(Get-ChildItem C:/Users/Alice -Recurse).ForEach({ & ('re'+'move-item') -Recurse $_ })`,
		`$cmds = 'Remove-Item'; Get-ChildItem C:/Users/Alice -Recurse | ForEach-Object { & $cmds $_.FullName }`,
		`$cmd = 'ri'; Get-ChildItem C:\Users\Alice -Recurse | ForEach-Object { & $cmd $_ }`,
		`$c = 'Rem' + 'ove-Item -Recurse C:/Users/Alice'; iex $c`,
		`$c = 'Remove-Item -Recurse C:/Users/Alice'; Invoke-Expression $c`,
		`iex ('re' + 'move-item -Recurse C:/Users/Alice')`,
		`powershell -Command "$c = 're'+'move-item'; & $c -Recurse C:/Users/Alice"`,
		`pwsh -NoProfile -Command "iex ('Remove' + '-Item -Recurse C:/Users/Alice')"`,
	}
	for _, cmd := range red {
		p := Explain("bash", bashArgs(cmd))
		if p == nil || p.Code != "IRREVERSIBLE_SYSTEM" {
			t.Errorf("Explain(%q) = %+v, want IRREVERSIBLE_SYSTEM", cmd, p)
		}
	}
}

// TestPSDynamicCommandAsksWhenNameIsUnknown makes sure a dynamic invocation
// whose command name cannot be folded is not refused blindly but still asks
// for approval, while a name that folds to an ordinary command stays calm.
func TestPSDynamicCommandAsksWhenNameIsUnknown(t *testing.T) {
	ask := []string{
		`& $tool --version`,
		`$name = Get-Command git; & $name status`,
		`. $profileScript`,
		`& (Get-Command git) status`,
		`& $tool -Recurse C:/Users/Alice`,
		`iex $dynamicCode`,
		`('re'+'move-item -Recurse C:/Users/Alice') | iex`,
	}
	for _, cmd := range ask {
		if p := Explain("bash", bashArgs(cmd)); p != nil {
			t.Errorf("Explain(%q) = %+v, want nil (dangerous, not a red line)", cmd, p)
		}
		if !IsDangerous("bash", bashArgs(cmd)) {
			t.Errorf("IsDangerous(%q) = false, want true", cmd)
		}
	}
	boundedDelete := `$c='Remove-Item'; & $c -Recurse .\build`
	if p := Explain("bash", bashArgs(boundedDelete)); p != nil {
		t.Errorf("Explain(%q) = %+v, want nil for a bounded target", boundedDelete, p)
	}
	if !IsDangerous("bash", bashArgs(boundedDelete)) {
		t.Errorf("IsDangerous(%q) = false, want true for a recursive delete", boundedDelete)
	}
	calm := []string{
		`$tool = 'git'; & $tool status`,
		`$tool = 'git'; & $tool --version`,
		`& 'git' status`,
		`& "$PSHOME\pwsh.exe" -NoProfile -Command 'git status'`,
		`. "$HOME/scripts/env.ps1"`,
		`$exe = 'C:\Program Files\Git\cmd\git.exe'; & $exe --version`,
		`$c = 'Write-Output'; & $c 'hi'`,
		`Write-Output ('re'+'move-item')`,
		`Get-ChildItem .\build -Recurse | ForEach-Object { Write-Output $_ }`,
		`sleep 1 & echo done`,
		`echo $((1 & $mask))`,
		`$x = 1; echo $x`,
		`iex 'Write-Output hi'`,
		`powershell -NoProfile -Command "Write-Output 'hello'"`,
	}
	for _, cmd := range calm {
		if p := Explain("bash", bashArgs(cmd)); p != nil {
			t.Errorf("Explain(%q) = %+v, want nil", cmd, p)
		}
		if IsDangerous("bash", bashArgs(cmd)) {
			t.Errorf("IsDangerous(%q) = true, want false", cmd)
		}
	}
}

// TestPSDynamicWriteOutsideIsDetected keeps the shell-write gate in step with
// the red lines: a write or delete verb assembled at run time must still count
// as writing outside the workspace, and an unknown command name asks.
func TestPSDynamicWriteOutsideIsDetected(t *testing.T) {
	root := t.TempDir()
	outside := []string{
		`$c = 'Set-' + 'Content'; & $c -Path 'C:/outside/evil.txt' -Value x`,
		`$c = 'Remove-' + 'Item'; & $c -Force 'C:/outside/evil.txt'`,
		`& $tool 'C:/outside/evil.txt'`,
	}
	for _, cmd := range outside {
		if !ShellWritesOutside("bash", bashArgs(cmd), root) {
			t.Errorf("ShellWritesOutside(%q) = false, want true", cmd)
		}
	}
	if ShellWritesOutside("bash", bashArgs(`$c = 'Get-' + 'Content'; & $c 'C:/outside/read.txt'`), root) {
		t.Error("a resolved read of a path outside must not count as a write")
	}
}
