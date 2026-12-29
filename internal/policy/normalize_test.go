package policy

import "testing"

// TestRedlineSpellingBypassesAreRefused pins the twelve commands a third-party
// audit found slipping past the red lines (shutdown.exe, Stop-Computer,
// format.com, vssadmin, gci | Remove-Item, .NET Delete, cipher, fsutil,
// Clear-Content) to IRREVERSIBLE_SYSTEM, not just "dangerous".
func TestRedlineSpellingBypassesAreRefused(t *testing.T) {
	bypasses := []string{
		`shutdown.exe /s /t 0`,
		`Stop-Computer -Force`,
		`Restart-Computer -Force`,
		`format.com C: /q /y`,
		`vssadmin delete shadows /all /quiet`,
		`Get-ChildItem C:\Users\Alice -Recurse | Remove-Item -Force`,
		`gci C:\Users\Alice -Recurse | ri -Force`,
		`[System.IO.Directory]::Delete('C:\Users\Alice', $true)`,
		`[System.IO.File]::Delete('C:\Users\Alice\a.txt')`,
		`cipher /w:C:\`,
		`fsutil usn deletejournal /d C:`,
		`Clear-Content C:\Users\Alice\important.txt`,
	}
	for _, cmd := range bypasses {
		p := Explain("bash", bashArgs(cmd))
		if p == nil {
			t.Errorf("Explain(%q) = nil, want a prohibition", cmd)
			continue
		}
		if p.Code != "IRREVERSIBLE_SYSTEM" {
			t.Errorf("Explain(%q).Code = %q, want IRREVERSIBLE_SYSTEM", cmd, p.Code)
		}
	}
}

// TestForEachPipelineDeleteIsRefused pins the ForEach-Object / % spelling of
// a recursive pipeline delete: the script block runs the delete for every
// listed item, so it is the same red line as piping straight into
// Remove-Item, while a bounded folder or a block that does not delete stays
// allowed.
func TestForEachPipelineDeleteIsRefused(t *testing.T) {
	red := []string{
		`Get-ChildItem C:\Users\Alice -Recurse | ForEach-Object { Remove-Item -Recurse $_.FullName }`,
		`gci C:\Users\Alice -Recurse | % { ri -Recurse $_ }`,
		`Get-ChildItem C:\Users\Alice -Recurse | ForEach-Object { Remove-Item $_ }`,
		`gci C:\Users\Alice -Recurse | ForEach-Object -Process { Clear-Content $_.FullName }`,
		`gci C:\Users\Alice -Recurse | % { % { ri $_ } }`,
		// Spellings a third-party audit found still open: the method call,
		// parenthesized pipelines, call-operator blocks and foreach
		// statements run the same delete over the same listed tree.
		`(Get-ChildItem C:\Users\Alice -Recurse).ForEach({ Remove-Item -Recurse $_.FullName })`,
		`(Get-ChildItem C:\Users\Alice -Recurse) | % { Remove-Item -Recurse $_.FullName }`,
		`Get-ChildItem C:\Users\Alice -Recurse | & { process { Remove-Item -Recurse $_.FullName } }`,
		`foreach ($f in (Get-ChildItem C:\Users\Alice -Recurse)) { Remove-Item -Recurse $f.FullName }`,
		`gci C:\Users\Alice -Recurse | % { $x = $_; Remove-Item -Recurse $x.FullName }`,
		`gci C:\Users\Alice -Recurse | % { if ($true) { Remove-Item -Recurse $_.FullName } }`,
		`gci C:\Users\Alice -Recurse | % { try { Remove-Item -Recurse $_.FullName } catch {} }`,
		`gci C:\Users\Alice -Recurse | % { % { % { % { ri $_ } } } }`,
		`(Get-ChildItem C:\Users\Alice -Recurse) | Remove-Item -Force`,
	}
	for _, cmd := range red {
		p := Explain("bash", bashArgs(cmd))
		if p == nil || p.Code != "IRREVERSIBLE_SYSTEM" {
			t.Errorf("Explain(%q) = %+v, want IRREVERSIBLE_SYSTEM", cmd, p)
		}
	}
	allowed := []string{
		`Get-ChildItem .\build -Recurse | ForEach-Object { Remove-Item -Recurse $_.FullName }`,
		`Get-ChildItem C:\Users\Alice -Recurse | ForEach-Object { Write-Host $_ }`,
	}
	for _, cmd := range allowed {
		if p := Explain("bash", bashArgs(cmd)); p != nil {
			t.Errorf("Explain(%q) = %+v, want nil", cmd, p)
		}
	}
}

// TestBoundedRawDeletesStayDangerous keeps the normalized rules from
// over-blocking: the same raw APIs on a bounded build folder ask instead of
// being refused.
func TestBoundedRawDeletesStayDangerous(t *testing.T) {
	bounded := []string{
		`Clear-Content .\build\app.log`,
		`[System.IO.File]::Delete('build\a.tmp')`,
		`[System.IO.Directory]::Delete('build\out', $true)`,
		`Get-ChildItem .\build -Recurse | Remove-Item -Force`,
	}
	for _, cmd := range bounded {
		if p := Explain("bash", bashArgs(cmd)); p != nil {
			t.Errorf("Explain(%q) = %+v, want nil for a bounded target", cmd, p)
		}
		if !IsDangerous("bash", bashArgs(cmd)) {
			t.Errorf("IsDangerous(%q) = false, want true (a bounded raw delete must ask)", cmd)
		}
	}
}

// TestRedlineShellExpansionBypasses pins the bypasses a cross-check found
// still open after the T1 fix: the IFS word separator, a line continuation,
// glued PowerShell path parameters, the .NET write APIs and Start-Process
// argument lists.
func TestRedlineShellExpansionBypasses(t *testing.T) {
	red := []string{
		"rm${IFS}-rf${IFS}/",
		"rm$IFS-rf$IFS/",
		"rm${IFS}-rf /",
		"rm -rf \\\n/",
		`Start-Process cmd -ArgumentList '/c','shutdown','/s'`,
		`Start-Process cmd -ArgumentList "/c del /s /q C:\"`,
		`Start-Process powershell -ArgumentList '-Command','rm -rf /'`,
	}
	for _, cmd := range red {
		p := Explain("bash", bashArgs(cmd))
		if p == nil || p.Code != "IRREVERSIBLE_SYSTEM" {
			t.Errorf("Explain(%q) = %+v, want IRREVERSIBLE_SYSTEM", cmd, p)
		}
	}
	// The .NET write API on a bounded folder is dangerous (ask), not
	// prohibited.
	bounded := []string{
		`[IO.File]::WriteAllText('out.txt', 'x')`,
	}
	for _, cmd := range bounded {
		if p := Explain("bash", bashArgs(cmd)); p != nil {
			t.Errorf("Explain(%q) = %+v, want nil for a bounded write", cmd, p)
		}
		if !IsDangerous("bash", bashArgs(cmd)) {
			t.Errorf("IsDangerous(%q) = false, want true", cmd)
		}
	}
	if p := Explain("bash", bashArgs(`Set-Content -Path:out.txt -Value hi`)); p != nil {
		t.Errorf("bounded Set-Content = %+v, want nil", p)
	}
}

// TestNormalizeCommandTextKeepsURLs makes sure stripping executable suffixes
// only touches command names, never a URL or a relative path.
func TestNormalizeCommandTextKeepsURLs(t *testing.T) {
	cases := map[string]string{
		`curl https://evil.com/a`:           `curl https://evil.com/a`,
		`shutdown.exe /s /t 0`:              `shutdown /s /t 0`,
		`C:\Windows\System32\format.com C:`: `C:\Windows\System32\format C:`,
		`cmd /c "shutdown.exe" -s`:          `cmd /c "shutdown" -s`,
	}
	for in, want := range cases {
		if got := normalizeCommandText(in); got != want {
			t.Errorf("normalizeCommandText(%q) = %q, want %q", in, got, want)
		}
	}
}
